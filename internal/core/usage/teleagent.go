package usage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"zhi-ai-assistant/internal/core/model"
	"zhi-ai-assistant/internal/i18n"
)

const (
	teleagentBaseURL       = "https://agent.teleai.com.cn/superCowork/sapi"
	teleagentUserInfoURL   = teleagentBaseURL + "/cowork/user_info"
	teleagentPointsURL     = teleagentBaseURL + "/user/portal/points/detail"
	teleagentWelfareURL    = teleagentBaseURL + "/user/portal/companyStore/homePage?scene=desktop"
	teleagentDayTaskURL    = teleagentBaseURL + "/user/portal/companyStore/v3/checkDayTask?theme=light"
	teleagentCheckTaskURL  = teleagentBaseURL + "/user/portal/companyStore/checkTask?type="
	teleagentDailyTaskCode = "daily_checkin"
	teleagentOrigin        = "https://agent.teleai.com.cn"
)

var teleagentJWTPattern = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)

type teleagentProvider struct {
	doer Doer
}

func newTeleagentProvider(doer Doer) *teleagentProvider {
	return &teleagentProvider{doer: doer}
}

func (p *teleagentProvider) ID() string { return "teleagent" }

// ReadLocal 读取 TeleAgent 客户端保存的登录凭据：
// 优先读取 app-auth 明文 token 文件，其次扫描客户端 Cookie 数据库中的 operationToken。
func (p *teleagentProvider) ReadLocal(env Env) (Auth, error) {
	tokenErr := ErrNoAuth
	if auth, err := parseTeleagentTokenFileAt(env); err == nil {
		return auth, nil
	} else if !errors.Is(err, ErrNoAuth) {
		tokenErr = err
	}
	auth, err := teleagentFromCookies(env)
	if err == nil {
		return auth, nil
	}
	if !errors.Is(err, ErrNoAuth) {
		return Auth{}, err
	}
	return Auth{}, tokenErr
}

func parseTeleagentTokenFileAt(env Env) (Auth, error) {
	for _, root := range teleagentDataRoots(env) {
		candidates := []string{
			filepath.Join(root, "app-auth", "token.json"),
			filepath.Join(root, "token.json"),
		}
		for _, path := range candidates {
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			auth, err := parseTeleagentTokenFile(raw)
			if err != nil {
				return Auth{}, err
			}
			auth.Source = SourceLocal
			return auth, nil
		}
	}
	return Auth{}, ErrNoAuth
}

func teleagentDataRoots(env Env) []string {
	var roots []string
	if custom := strings.TrimSpace(os.Getenv("TELEAGENT_DATA_DIR")); custom != "" {
		roots = append(roots, custom)
	}
	if env.UserProfile != "" {
		roots = append(roots, filepath.Join(env.UserProfile, ".local", "share", "TeleAgent"))
	}
	if env.LocalAppData != "" {
		roots = append(roots, filepath.Join(env.LocalAppData, "TeleAgent"))
	}
	if env.AppData != "" {
		roots = append(roots, filepath.Join(env.AppData, "TeleAgent"))
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(roots))
	for _, root := range roots {
		if root == "" || seen[root] {
			continue
		}
		seen[root] = true
		out = append(out, root)
	}
	return out
}

func teleagentCookieFiles(root string) []string {
	var files []string
	owner := teleagentOwnerDir(root)
	partitions, _ := filepath.Glob(filepath.Join(root, "Partitions", "*", "Network", "Cookies"))
	sort.SliceStable(partitions, func(i, j int) bool {
		return owner != "" && strings.Contains(partitions[i], owner) && !strings.Contains(partitions[j], owner)
	})
	files = append(files, partitions...)
	files = append(files, filepath.Join(root, "Network", "Cookies"))
	var out []string
	seen := map[string]bool{}
	for _, file := range files {
		for _, candidate := range []string{file, file + "-wal"} {
			if seen[candidate] {
				continue
			}
			seen[candidate] = true
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				out = append(out, candidate)
			}
		}
	}
	return out
}

// teleagentOwnerDir 读取当前账号目录名，用于优先选择对应分区的 Cookie。
func teleagentOwnerDir(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, "current-owner.json"))
	if err != nil {
		return ""
	}
	var data struct {
		OwnerDir string `json:"ownerDir"`
	}
	if json.Unmarshal(raw, &data) != nil {
		return ""
	}
	return strings.TrimSpace(data.OwnerDir)
}

func teleagentDeviceID(env Env) string {
	for _, root := range teleagentDataRoots(env) {
		if raw, err := os.ReadFile(filepath.Join(root, "desktop-device-id.json")); err == nil {
			var data struct {
				DeviceID string `json:"deviceId"`
			}
			if json.Unmarshal(raw, &data) == nil && strings.TrimSpace(data.DeviceID) != "" {
				return strings.TrimSpace(data.DeviceID)
			}
		}
		if raw, err := os.ReadFile(filepath.Join(root, "app-auth", "device-meta.json")); err == nil {
			var data struct {
				DeviceID string `json:"deviceId"`
			}
			if json.Unmarshal(raw, &data) == nil && strings.TrimSpace(data.DeviceID) != "" {
				return strings.TrimSpace(data.DeviceID)
			}
		}
	}
	return ""
}

// teleagentFromCookies 从客户端 Cookie 库中提取登录 token。
// Cookie 值为明文 "tenant:JWT"（SQLite TEXT），因此直接扫描数据库字节即可。
func teleagentFromCookies(env Env) (Auth, error) {
	deviceID := teleagentDeviceID(env)
	var expired bool
	for _, root := range teleagentDataRoots(env) {
		for _, file := range teleagentCookieFiles(root) {
			raw, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			for _, auth := range teleagentTokensFromCookieDB(raw) {
				if !auth.ExpiresAt.IsZero() && time.Now().After(auth.ExpiresAt) {
					expired = true
					continue
				}
				auth.DeviceID = deviceID
				auth.Source = SourceLocal
				return auth, nil
			}
		}
	}
	if expired {
		return Auth{}, fmt.Errorf(i18n.T("%w：请在 TeleAgent 客户端重新登录"), ErrExpired)
	}
	return Auth{}, ErrNoAuth
}

type teleagentScoredAuth struct {
	auth  Auth
	score int
}

func teleagentTokensFromCookieDB(raw []byte) []Auth {
	var list []teleagentScoredAuth
	seen := map[string]bool{}
	add := func(token string, score int) {
		if token == "" || seen[token] {
			return
		}
		seen[token] = true
		auth, ok := teleagentParseJWT(token)
		if !ok {
			return
		}
		list = append(list, teleagentScoredAuth{auth: auth, score: score})
	}
	// Cookie 名后紧跟其值，优先取 operationToken 附近出现的 JWT。
	for _, marker := range []string{"operationToken", "operToken"} {
		start := 0
		for {
			index := bytes.Index(raw[start:], []byte(marker))
			if index < 0 {
				break
			}
			position := start + index
			windowEnd := position + 3072
			if windowEnd > len(raw) {
				windowEnd = len(raw)
			}
			if match := teleagentJWTPattern.Find(raw[position:windowEnd]); match != nil {
				add(string(match), 10)
			}
			start = position + len(marker)
		}
	}
	for _, match := range teleagentJWTPattern.FindAll(raw, 12) {
		add(string(match), 0)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
	out := make([]Auth, 0, len(list))
	for _, item := range list {
		out = append(out, item.auth)
	}
	return out
}

func teleagentParseJWT(token string) (Auth, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Auth{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Auth{}, false
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Auth{}, false
	}
	name := firstNonEmpty(teleagentClaim(claims, "userName"), teleagentClaim(claims, "accountName"))
	userID := firstNonEmpty(teleagentClaim(claims, "userId"), teleagentClaim(claims, "accountId"), teleagentClaim(claims, "x-aicloud-user-id"))
	if name == "" && userID == "" && teleagentClaim(claims, "tokenType") == "" {
		return Auth{}, false
	}
	auth := Auth{
		Token:  token,
		Domain: "teleai.com.cn",
		UserID: userID,
		Name:   name,
	}
	if v, ok := claims["exp"].(float64); ok && v > 0 {
		auth.ExpiresAt = time.Unix(int64(v), 0)
	}
	return auth, true
}

func teleagentClaim(claims map[string]any, key string) string {
	if v, ok := claims[key]; ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func parseTeleagentTokenFile(raw []byte) (Auth, error) {
	var root any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return Auth{}, fmt.Errorf(i18n.T("%w：TeleAgent 登录文件无法解析"), ErrNoAuth)
	}
	var token string
	walkMaps(root, func(m map[string]any) {
		if token != "" {
			return
		}
		for _, key := range []string{"token", "accessToken", "operationToken"} {
			if v, ok := lookup(m, key); ok {
				if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
					token = strings.TrimSpace(s)
					return
				}
			}
		}
	})
	if token == "" {
		return Auth{}, ErrEncrypted
	}
	if !jwtTokenPattern.MatchString(token) {
		return Auth{}, ErrEncrypted
	}
	return Auth{Token: token, Domain: "teleai.com.cn"}, nil
}

func teleagentHeaders(auth Auth) map[string]string {
	headers := map[string]string{
		"X-Token":     auth.Token,
		"X-Timestamp": strconv.FormatInt(time.Now().Unix(), 10),
		"X-Nonce":     randomLoginID(),
		"Origin":      teleagentOrigin,
		"Referer":     teleagentOrigin + "/teleagent",
	}
	if auth.DeviceID != "" {
		headers["X-SuperAgent-Device-Id"] = auth.DeviceID
	}
	return headers
}

func (p *teleagentProvider) Fetch(ctx context.Context, auth Auth) (model.UsageSnapshot, error) {
	if strings.TrimSpace(auth.Token) == "" {
		return model.UsageSnapshot{}, ErrNoAuth
	}
	headers := teleagentHeaders(auth)
	points, err := p.fetchPoints(ctx, headers)
	if err != nil {
		return model.UsageSnapshot{}, err
	}

	snapshot := model.UsageSnapshot{
		Unit:      "积分",
		Total:     points.total,
		Used:      points.used,
		Remaining: points.remaining,
		Percent:   points.percent,
		ResetAt:   points.reset,
		Packs:     points.packs,
		UpdatedAt: pNow(),
	}

	name, userID := p.fetchUser(ctx, headers)
	if name == "" {
		name = userID
	}
	if name != "" {
		snapshot.Account = maskAccount(name)
		snapshot.AccountRaw = name
	}
	if auth.UserID == "" {
		auth.UserID = userID
	}

	checked, available, amount, message := p.checkinState(ctx, headers)
	snapshot.CheckedIn = checked
	snapshot.CheckinAvailable = available
	snapshot.DailyCredit = amount
	snapshot.Message = message
	return snapshot, nil
}

type teleagentPoints struct {
	total     float64
	used      float64
	remaining float64
	percent   float64
	reset     string
	packs     []model.UsagePack
}

func (p *teleagentProvider) fetchPoints(ctx context.Context, headers map[string]string) (teleagentPoints, error) {
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, teleagentPointsURL, headers, nil)
	debugLog("teleagent", teleagentPointsURL, raw, err)
	if err != nil {
		return teleagentPoints{}, teleagentHTTPError(err)
	}
	root, err := decodeMap(raw)
	if err != nil {
		return teleagentPoints{}, err
	}
	if code := teleagentCode(root); !teleagentCodeOK(code) {
		return teleagentPoints{}, teleagentBusinessError(code, root)
	}
	data := unwrapMap(root, "data")
	if data == nil {
		data = root
	}
	points, ok := parseTeleagentPoints(data)
	if !ok {
		return teleagentPoints{}, errors.New(i18n.T("TeleAgent 积分数据为空"))
	}
	return points, nil
}

func parseTeleagentPoints(data map[string]any) (teleagentPoints, bool) {
	var out teleagentPoints
	balance, balanceOK := num(data, "pointsBalance", "points_balance", "balance")

	var used, total, remain float64
	var latest time.Time
	var packs []model.UsagePack
	for _, group := range findArray(data, "groups") {
		gm, ok := group.(map[string]any)
		if !ok {
			continue
		}
		list, ok := lookup(gm, "active")
		if !ok {
			continue
		}
		items, ok := list.([]any)
		if !ok {
			continue
		}
		for _, rawItem := range items {
			item, ok := rawItem.(map[string]any)
			if !ok {
				continue
			}
			status := strings.ToUpper(text(item, "status"))
			if status != "" && status != "ACTIVE" && status != "CONSUMING" {
				continue
			}
			usedQuota, _ := num(item, "usedQuota", "used_quota", "used")
			remaining, _ := num(item, "balance", "remaining", "remainingQuota")
			totalQuota, _ := num(item, "totalQuota", "total_quota", "total")
			if totalQuota <= 0 {
				totalQuota = usedQuota + remaining
			}
			if totalQuota <= 0 && remaining <= 0 {
				continue
			}
			used += usedQuota
			total += totalQuota
			remain += remaining
			pack := model.UsagePack{
				Name:      text(item, "name", "resourceName", "title"),
				Total:     totalQuota,
				Remaining: remaining,
				Unit:      "积分",
			}
			if raw, ok := lookup(item, "effectiveEnd", "effective_end", "expireAt", "expire_at"); ok {
				if at := teleagentTime(raw); !at.IsZero() {
					pack.ExpiresAt = at.Format("2006-01-02 15:04:05")
					if at.After(latest) {
						latest = at
					}
				}
			}
			packs = append(packs, pack)
		}
	}

	if !balanceOK && len(packs) == 0 {
		return teleagentPoints{}, false
	}
	if balanceOK {
		remain = balance
	}
	if total <= 0 {
		total = used + remain
	}
	if total < remain {
		total = remain
	}
	usedValue := total - remain
	if usedValue < 0 {
		usedValue = 0
	}
	percent := 0.0
	if total > 0 {
		percent = usedValue / total
	}
	if !latest.IsZero() {
		out.reset = latest.Format("2006-01-02 15:04:05")
	}
	out.total = total
	out.used = usedValue
	out.remaining = remain
	out.percent = percent
	out.packs = packs
	return out, true
}

func teleagentTime(v any) time.Time {
	if t := timeValue(v); !t.IsZero() {
		return t
	}
	s, ok := v.(string)
	if !ok {
		return time.Time{}
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (p *teleagentProvider) fetchUser(ctx context.Context, headers map[string]string) (string, string) {
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, teleagentUserInfoURL, headers, nil)
	debugLog("teleagent", teleagentUserInfoURL, raw, err)
	if err != nil {
		return "", ""
	}
	root, err := decodeMap(raw)
	if err != nil {
		return "", ""
	}
	data := unwrapMap(root, "data")
	if data == nil {
		data = root
	}
	name := text(data, "userName", "accountName", "name", "nickname")
	userID := text(data, "userId", "accountId", "id")
	return name, userID
}

// checkinState 读取福利社每日任务，返回打卡状态与奖励积分。
func (p *teleagentProvider) checkinState(ctx context.Context, headers map[string]string) (bool, bool, float64, string) {
	task, err := p.dailyTask(ctx, headers)
	if err != nil || task == nil {
		return false, false, 0, ""
	}
	claimable := task.claimable()
	return !claimable, claimable, task.Amount, task.Title
}

type teleagentDailyTask struct {
	URL          string
	ActionStatus string
	ActionType   string
	Title        string
	Amount       float64
}

// claimable 判断任务是否还能领取；completed/used 等状态视为今日已领取。
func (t *teleagentDailyTask) claimable() bool {
	if t == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(t.ActionStatus)) {
	case "incomplete", "not_joined", "fixed":
		return true
	default:
		return false
	}
}

func (p *teleagentProvider) dailyTask(ctx context.Context, headers map[string]string) (*teleagentDailyTask, error) {
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, teleagentDayTaskURL, headers, nil)
	debugLog("teleagent", teleagentDayTaskURL, raw, err)
	if err != nil {
		return nil, teleagentHTTPError(err)
	}
	root, err := decodeMap(raw)
	if err != nil {
		return nil, err
	}
	if code := teleagentCode(root); !teleagentCodeOK(code) {
		return nil, teleagentBusinessError(code, root)
	}
	data := unwrapMap(root, "data")
	if data == nil {
		data = root
	}
	var best *teleagentDailyTask
	for _, rawTask := range findArray(data, "activity_data", "activities") {
		task, ok := rawTask.(map[string]any)
		if !ok {
			continue
		}
		if visible, ok := boolean(task, "visible"); ok && !visible {
			continue
		}
		actionType := strings.ToLower(text(task, "action_type", "actionType"))
		taskURL := text(task, "jump_url", "jumpUrl")
		taskCode := strings.ToLower(text(task, "task_code", "taskCode"))
		if actionType != "api" && !strings.Contains(strings.ToLower(taskURL), "checktask") && taskCode != teleagentDailyTaskCode && taskCode != "daily_login" {
			continue
		}
		title := teleagentStripTags(firstNonEmpty(text(task, "activity_title", "activityTitle"), text(task, "title", "button_text", "buttonText")))
		item := &teleagentDailyTask{
			URL:          taskURL,
			ActionStatus: text(task, "action_status", "actionStatus"),
			ActionType:   actionType,
			Title:        title,
			Amount:       teleagentFirstNumber(title),
		}
		if amount, ok := num(task, "points_amount", "pointsAmount", "points"); ok {
			item.Amount = amount
		}
		if item.URL == "" {
			if taskCode != "" {
				item.URL = teleagentCheckTaskURL + url.QueryEscape(taskCode)
			} else {
				continue
			}
		}
		if best == nil {
			best = item
		}
		if strings.Contains(strings.ToLower(item.URL), "checktask") {
			return item, nil
		}
	}
	if best != nil {
		return best, nil
	}
	return p.homePageDailyTask(ctx, headers)
}

// homePageDailyTask 兼容旧版福利社首页返回的每日打卡任务。
func (p *teleagentProvider) homePageDailyTask(ctx context.Context, headers map[string]string) (*teleagentDailyTask, error) {
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, teleagentWelfareURL, headers, nil)
	debugLog("teleagent", teleagentWelfareURL, raw, err)
	if err != nil {
		return nil, nil
	}
	root, err := decodeMap(raw)
	if err != nil {
		return nil, nil
	}
	if code := teleagentCode(root); !teleagentCodeOK(code) {
		return nil, nil
	}
	data := unwrapMap(root, "data")
	if data == nil {
		data = root
	}
	for _, rawTask := range findArray(data, "activity_data", "activities") {
		task, ok := rawTask.(map[string]any)
		if !ok {
			continue
		}
		code := strings.ToLower(text(task, "task_code", "taskCode"))
		if code != teleagentDailyTaskCode && code != "daily_login" {
			continue
		}
		status := strings.ToLower(text(task, "status"))
		action := text(task, "action_status", "actionStatus")
		if status == "completed" || strings.EqualFold(action, "completed") {
			action = "completed"
		}
		title := teleagentStripTags(firstNonEmpty(text(task, "title"), text(task, "button_text", "buttonText")))
		item := &teleagentDailyTask{
			URL:          teleagentCheckTaskURL + url.QueryEscape(code),
			ActionStatus: action,
			Title:        title,
			Amount:       teleagentFirstNumber(title),
		}
		if amount, ok := num(task, "points_amount", "pointsAmount", "points"); ok {
			item.Amount = amount
		}
		return item, nil
	}
	return nil, nil
}

func (p *teleagentProvider) Claim(ctx context.Context, auth Auth) (ClaimResult, error) {
	if strings.TrimSpace(auth.Token) == "" {
		return ClaimResult{}, ErrNoAuth
	}
	headers := teleagentHeaders(auth)
	task, err := p.dailyTask(ctx, headers)
	if err != nil {
		return ClaimResult{}, err
	}
	if task == nil {
		return ClaimResult{}, errors.New(i18n.T("当前没有可领取的签到活动"))
	}
	if !task.claimable() {
		return ClaimResult{Already: true, Message: i18n.T("今日已领取")}, nil
	}
	target := task.URL
	if strings.HasPrefix(target, "/") {
		target = teleagentOrigin + target
	}
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, target, headers, nil)
	debugLog("teleagent", target, raw, err)
	if err != nil {
		return ClaimResult{}, teleagentHTTPError(err)
	}
	root, err := decodeMap(raw)
	if err != nil {
		return ClaimResult{Claimed: true, Amount: task.Amount, Message: "签到成功"}, nil
	}
	if code := teleagentCode(root); !teleagentCodeOK(code) {
		if teleagentAlreadyClaimed(root) {
			return ClaimResult{Already: true, Message: i18n.T("今日已领取")}, nil
		}
		return ClaimResult{}, teleagentBusinessError(code, root)
	}
	amount := task.Amount
	if data := unwrapMap(root, "data"); data != nil {
		if v, ok := num(data, "points", "points_amount", "reward", "amount", "credits"); ok {
			amount = v
		}
	}
	return ClaimResult{Claimed: true, Amount: amount, Message: "签到成功"}, nil
}

var teleagentTagPattern = regexp.MustCompile(`<[^>]*>`)

func teleagentStripTags(value string) string {
	return strings.TrimSpace(teleagentTagPattern.ReplaceAllString(value, ""))
}

var teleagentNumberPattern = regexp.MustCompile(`\d+(?:\.\d+)?`)

func teleagentFirstNumber(value string) float64 {
	match := teleagentNumberPattern.FindString(value)
	if match == "" {
		return 0
	}
	number, _ := strconv.ParseFloat(match, 64)
	return number
}

func teleagentAlreadyClaimed(root map[string]any) bool {
	message := teleagentMessage(root)
	for _, hint := range []string{"已完成", "已领取", "已打卡", "重复", "already"} {
		if strings.Contains(strings.ToLower(message), strings.ToLower(hint)) {
			return true
		}
	}
	return false
}

func teleagentCode(root map[string]any) int {
	if v, ok := num(root, "code", "statusCode", "status_code"); ok {
		return int(v)
	}
	return 0
}

func teleagentCodeOK(code int) bool {
	return code == 0 || code == 200
}

func teleagentMessage(root map[string]any) string {
	for _, key := range []string{"message", "msg", "resultMsg", "error"} {
		if v, ok := lookup(root, key); ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	if data := unwrapMap(root, "data"); data != nil {
		return teleagentMessage(data)
	}
	return ""
}

func teleagentBusinessError(code int, root map[string]any) error {
	message := teleagentMessage(root)
	if message == "" {
		message = i18n.TF("TeleAgent 返回错误码 %d", code)
	}
	switch code {
	case http.StatusUnauthorized:
		return fmt.Errorf(i18n.T("%w：请重新登录 TeleAgent"), ErrExpired)
	case http.StatusForbidden:
		return fmt.Errorf(i18n.T("%w：TeleAgent 拒绝了该请求"), ErrBlocked)
	}
	return errors.New(message)
}

func teleagentHTTPError(err error) error {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.Status {
		case http.StatusUnauthorized:
			return fmt.Errorf(i18n.T("%w：请重新登录 TeleAgent"), ErrExpired)
		case http.StatusForbidden:
			return fmt.Errorf(i18n.T("%w：TeleAgent 拒绝了该请求"), ErrBlocked)
		}
		return errors.New(i18n.TF("TeleAgent 请求失败（HTTP %d）", httpErr.Status))
	}
	return err
}
