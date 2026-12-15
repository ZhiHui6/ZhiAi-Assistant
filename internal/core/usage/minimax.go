package usage

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"zhi-ai-assistant/internal/buildinfo"
	"zhi-ai-assistant/internal/core/model"
	"zhi-ai-assistant/internal/i18n"
)

const (
	minimaxSigninStatus = "https://agent.minimax.cn/minimax-cloud/api/v1/signin/status?device_platform=web&biz_id=3&app_id=3001&version_code=22201&timezone_offset=28800&is_desktop=1&desktop_version=3.1.26&sys_language=zh&lang=zh&client=desktop"
	minimaxSigninClaim  = "https://agent.minimax.cn/minimax-cloud/api/v1/signin/claim?device_platform=web&biz_id=3&app_id=3001&version_code=22201&timezone_offset=28800&is_desktop=1&desktop_version=3.1.26&sys_language=zh&lang=zh&client=desktop"
	minimaxUserInfoURL  = "https://agent.minimax.cn/v1/api/user/info"
	minimaxCreditDetail = "https://agent.minimax.cn/minimax-cloud/api/v1/credit/details?page_number=1&page_size=20&include_expired=true"
)

type minimaxProvider struct {
	doer Doer
}

func newMinimaxProvider(doer Doer) *minimaxProvider {
	return &minimaxProvider{doer: doer}
}

func (p *minimaxProvider) ID() string { return "minimax" }

func (p *minimaxProvider) ReadLocal(env Env) (Auth, error) {
	authPath := filepath.Join(env.UserProfile, ".minimax", "auth", "prod", "cn", "mcode-public", "auth.json")
	raw, err := os.ReadFile(authPath)
	if err != nil {
		return Auth{}, ErrNoAuth
	}
	auth, err := parseMinimaxAuth(raw)
	if err != nil {
		return Auth{}, err
	}

	cfgPath := filepath.Join(env.AppData, "MiniMax", "minimax-agent-cn-config.json")
	if cfgRaw, cfgErr := os.ReadFile(cfgPath); cfgErr == nil {
		if user := parseMinimaxUser(cfgRaw); user.Name != "" || user.UserID != "" {
			if auth.Name == "" {
				auth.Name = user.Name
			}
			if auth.UserID == "" {
				auth.UserID = user.UserID
			}
			if auth.Email == "" {
				auth.Email = user.Email
			}
		}
	}

	auth.Source = SourceLocal
	return auth, nil
}

func parseMinimaxAuth(raw []byte) (Auth, error) {
	var root struct {
		Records map[string]struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
			TokenType    string `json:"tokenType"`
			ExpiresAtMs  int64  `json:"expiresAtMs"`
			LoginEpoch   string `json:"loginEpoch"`
		} `json:"records"`
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return Auth{}, fmt.Errorf(i18n.T("%w：MiniMax 登录文件无法解析"), ErrNoAuth)
	}
	for _, record := range root.Records {
		if record.AccessToken == "" {
			continue
		}
		auth := Auth{
			Token:        record.AccessToken,
			RefreshToken: record.RefreshToken,
			Domain:       "minimax.cn",
		}
		if record.ExpiresAtMs > 0 {
			auth.ExpiresAt = time.UnixMilli(record.ExpiresAtMs)
		}
		if auth.ExpiresAt.Before(time.Now()) {
			return Auth{}, fmt.Errorf(i18n.T("%w：请在 MiniMax Code 中重新登录"), ErrExpired)
		}
		return auth, nil
	}
	return Auth{}, ErrNoAuth
}

func parseMinimaxUser(raw []byte) Auth {
	var root struct {
		SharedUser struct {
			UserID   string `json:"userID"`
			UserName string `json:"userName"`
			DeviceID string `json:"deviceID"`
		} `json:"sharedUser"`
		User struct {
			UserID string `json:"userID"`
			Name   string `json:"name"`
			Email  string `json:"email"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return Auth{}
	}
	auth := Auth{}
	if root.SharedUser.UserID != "" {
		auth.UserID = root.SharedUser.UserID
	}
	if root.User.UserID != "" && auth.UserID == "" {
		auth.UserID = root.User.UserID
	}
	if root.SharedUser.UserName != "" {
		auth.Name = root.SharedUser.UserName
	}
	if root.User.Name != "" && auth.Name == "" {
		auth.Name = root.User.Name
	}
	if root.User.Email != "" {
		auth.Email = root.User.Email
	}
	return auth
}

// minimaxBrowserUA 用于网页登录来源的请求，网页接口对浏览器 UA 更友好。
const minimaxBrowserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// minimaxSignSecret 是网页端请求签名里拼接的固定密钥。
const minimaxSignSecret = "I*7Cf%WZ#S&%1RlZJ&C2"

// minimaxSign 按网页端规则生成 x-timestamp 与 x-signature：
// md5(时间戳 + 固定密钥 + 请求体)。
func minimaxSign(headers map[string]string, body string) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sum := md5.Sum([]byte(ts + minimaxSignSecret + body))
	headers["x-timestamp"] = ts
	headers["x-signature"] = hex.EncodeToString(sum[:])
}

func minimaxHeaders(auth Auth, origin string) map[string]string {
	headers := map[string]string{
		"Origin":     origin,
		"Referer":    origin + "/",
		"User-Agent": buildinfo.AppSlug,
		"Accept":     "application/json, text/plain, */*",
	}
	if auth.Source == SourceBrowser {
		// 网页版靠 Cookie 维持会话，凭据放在 token 头里；请求形态尽量贴近浏览器。
		headers["User-Agent"] = minimaxBrowserUA
		if auth.Cookie != "" {
			headers["Cookie"] = auth.Cookie
		}
		if auth.Token != "" {
			headers["token"] = auth.Token
			headers["Authorization"] = "Bearer " + auth.Token
		}
		minimaxSign(headers, "")
		return headers
	}
	headers["Authorization"] = "Bearer " + auth.Token
	minimaxSign(headers, "")
	return headers
}

// minimaxWebParams 生成网页版请求的公共查询参数：网页端把 token、user_id、
// 设备与时间信息都放在查询参数里，并据此计算 yy 签名。
func minimaxWebParams(auth Auth, now int64) url.Values {
	values := url.Values{}
	values.Set("device_platform", "web")
	values.Set("biz_id", "3")
	values.Set("app_id", "3001")
	values.Set("version_code", "22201")
	values.Set("unix", strconv.FormatInt(now, 10))
	values.Set("timezone_offset", strconv.Itoa(minimaxTimezoneOffset()))
	values.Set("timezone_id", "Asia/Shanghai")
	values.Set("sys_language", "zh")
	values.Set("lang", "zh")
	values.Set("os_name", "Windows")
	values.Set("browser_name", "Chrome")
	values.Set("client", "web")
	if auth.Token != "" {
		values.Set("token", auth.Token)
	}
	if userID := minimaxUserID(auth); userID != "" {
		values.Set("user_id", userID)
	}
	return values
}

func minimaxTimezoneOffset() int {
	_, seconds := time.Now().Zone()
	return seconds / 60
}

// minimaxUserID 取网页登录 token 里的用户 ID（JWT 的 user.id）。
func minimaxUserID(auth Auth) string {
	if strings.TrimSpace(auth.UserID) != "" {
		return strings.TrimSpace(auth.UserID)
	}
	parts := strings.Split(auth.Token, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	return strings.TrimSpace(claims.User.ID)
}

// minimaxWebURL 把网页版公共参数并入请求地址。
func minimaxWebURL(rawURL string, auth Auth) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	query := parsed.Query()
	// 网页版不带客户端标记，否则服务端会按客户端身份校验。
	query.Del("is_desktop")
	query.Del("desktop_version")
	for key, list := range minimaxWebParams(auth, time.Now().Unix()) {
		if len(list) == 0 {
			continue
		}
		query.Set(key, list[0])
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// minimaxEncodeURIComponent 对齐 JS 的 encodeURIComponent。
func minimaxEncodeURIComponent(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteString("%")
		b.WriteString(strings.ToUpper(hex.EncodeToString([]byte{c})))
	}
	return b.String()
}

// minimaxYY 按网页端规则生成 yy 头：
// md5(encodeURIComponent(路径与参数) + "_" + 请求体 + md5(unix) + "ooui")。
func minimaxYY(rawURL, method, body string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	target := parsed.Path
	if parsed.RawQuery != "" {
		target += "?" + parsed.RawQuery
	}
	bodyText := "{}"
	if strings.EqualFold(method, http.MethodPost) && strings.TrimSpace(body) != "" {
		bodyText = body
	}
	unix := parsed.Query().Get("unix")
	timeSum := md5.Sum([]byte(unix))
	sum := md5.Sum([]byte(minimaxEncodeURIComponent(target) + "_" + bodyText + hex.EncodeToString(timeSum[:]) + "ooui"))
	return hex.EncodeToString(sum[:])
}

// minimaxRequest 统一发起 MiniMax 请求：网页来源补参数与 yy 头。
func minimaxRequest(ctx context.Context, doer Doer, method, rawURL string, auth Auth, payload any) ([]byte, error) {
	headers := minimaxHeaders(auth, minimaxOrigin(rawURL))
	body := ""
	if payload != nil {
		if raw, err := json.Marshal(payload); err == nil {
			body = string(raw)
		}
	}
	if auth.Source == SourceBrowser {
		rawURL = minimaxWebURL(rawURL, auth)
		headers["yy"] = minimaxYY(rawURL, method, body)
	}
	return requestJSON(ctx, doer, method, rawURL, headers, payload)
}

func minimaxOrigin(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "https://agent.minimax.cn"
	}
	return parsed.Scheme + "://" + parsed.Host
}

func (p *minimaxProvider) Fetch(ctx context.Context, auth Auth) (model.UsageSnapshot, error) {
	total, used, plan, reset, packList, err := p.fetchCreditDetails(ctx, auth)
	if err != nil {
		return model.UsageSnapshot{}, err
	}
	remaining := total - used
	if remaining < 0 {
		remaining = 0
	}
	percent := 0.0
	if total > 0 {
		percent = used / total
	}

	snapshot := model.UsageSnapshot{
		Account:    maskAccount(firstNonEmpty(auth.Name, auth.UserID)),
		AccountRaw: firstNonEmpty(auth.Name, auth.UserID),
		Plan:       plan,
		Unit:       "credits",
		Total:      total,
		Used:       used,
		Remaining:  remaining,
		Percent:    percent,
		ResetAt:    reset,
		Packs:      packList,
		UpdatedAt:  pNow(),
	}

	checked, available, daily, message := p.minimaxCheckin(ctx, auth)
	snapshot.CheckedIn = checked
	snapshot.CheckinAvailable = available
	snapshot.DailyCredit = daily
	snapshot.Message = message

	if snapshot.Account == "" || snapshot.AccountRaw == "" {
		p.fetchUserInfo(ctx, auth, &snapshot)
	}

	return snapshot, nil
}

func (p *minimaxProvider) fetchCreditDetails(ctx context.Context, auth Auth) (float64, float64, string, string, []model.UsagePack, error) {
	raw, err := minimaxRequest(ctx, p.doer, http.MethodGet, minimaxCreditDetail, auth, nil)
	debugLog("minimax", minimaxCreditDetail, raw, err)
	if err != nil {
		return 0, 0, "", "", nil, minimaxHTTPError(err)
	}
	root, err := decodeMap(raw)
	if err != nil {
		return 0, 0, "", "", nil, err
	}
	if code := minimaxCode(root); code != 0 {
		return 0, 0, "", "", nil, minimaxBusinessError(code, root)
	}

	var total, used float64
	var latestExpiry time.Time
	var packList []model.UsagePack

	details := findArray(root, "details", "credit_details", "credits")
	for _, item := range details {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		granted, ok := num(m, "granted_amount", "grantedAmount", "total", "total_amount", "limit")
		if !ok || granted <= 0 {
			continue
		}
		consumed, _ := num(m, "consumed_amount", "consumedAmount", "used", "used_amount")
		remaining, _ := num(m, "remaining_amount", "remainingAmount")
		if remaining <= 0 {
			remaining = granted - consumed
		}
		if remaining <= 0 {
			continue
		}
		name := text(m, "name", "plan_name", "planName", "title", "credit_type", "creditType")
		expires := ""
		if raw, ok := lookup(m, "expire_at_ms", "expireAtMs", "expire_at", "expireTime", "expire_at_ms"); ok {
			expires = timeValue(raw).Format("2006-01-02 15:04:05")
		}
		packList = append(packList, model.UsagePack{
			Name:      name,
			Total:     granted,
			Remaining: remaining,
			Unit:      "credits",
			ExpiresAt: expires,
		})
		total += granted
		used += consumed
		if t := timeValue(lookupOrZero(m, "expire_at_ms", "expireAtMs")); t.After(latestExpiry) {
			latestExpiry = t
		}
	}

	if total <= 0 {
		return 0, 0, "", "", nil, nil
	}

	reset := ""
	if !latestExpiry.IsZero() {
		reset = latestExpiry.Format("2006-01-02 15:04:05")
	}

	return total, used, "", reset, packList, nil
}

func lookupOrZero(m map[string]any, names ...string) any {
	v, ok := lookup(m, names...)
	if !ok {
		return nil
	}
	return v
}

func (p *minimaxProvider) fetchUserInfo(ctx context.Context, auth Auth, snapshot *model.UsageSnapshot) {
	raw, err := minimaxRequest(ctx, p.doer, http.MethodGet, minimaxUserInfoURL, auth, nil)
	if err != nil {
		return
	}
	root, err := decodeMap(raw)
	if err != nil {
		return
	}
	if code := minimaxCode(root); code != 0 {
		return
	}
	if user := minimaxUserInfo(root); user != nil {
		name := firstNonEmpty(text(user, "name", "nickname", "username"), auth.Name)
		if name != "" {
			snapshot.Account = maskAccount(name)
			snapshot.AccountRaw = name
		}
	}
}

// minimaxUserInfo 兼容 {data:{userInfo:{...}}} 与 {data:{user:{...}}} 两种结构。
func minimaxUserInfo(root map[string]any) map[string]any {
	if user := unwrapMap(root, "userInfo"); user != nil {
		return user
	}
	if data := unwrapMap(root, "data"); data != nil {
		if user := unwrapMap(data, "userInfo", "user"); user != nil {
			return user
		}
	}
	return unwrapMap(root, "user")
}

func (p *minimaxProvider) Claim(ctx context.Context, auth Auth) (ClaimResult, error) {
	raw, err := minimaxRequest(ctx, p.doer, http.MethodPost, minimaxSigninClaim, auth, nil)
	if err != nil {
		return ClaimResult{}, minimaxHTTPError(err)
	}
	root, _ := decodeMap(raw)
	if code := minimaxCode(root); code != 0 {
		if code == 9095 {
			return ClaimResult{Already: true, Message: "今日已领取"}, nil
		}
		return ClaimResult{}, minimaxBusinessError(code, root)
	}
	amount, _ := num(root, "credits", "credit", "amount", "reward", "daily_credits", "points")
	if data := unwrapMap(root, "data"); data != nil {
		if v, ok := num(data, "credits", "credit", "amount", "reward", "daily_credits", "points"); ok {
			amount = v
		}
		if claimResult, ok := num(data, "claim_result", "claimResult"); ok && claimResult == 2 {
			return ClaimResult{Already: true, Message: "今日已领取"}, nil
		}
	}
	return ClaimResult{Claimed: true, Amount: amount, Message: "签到成功"}, nil
}

func (p *minimaxProvider) minimaxCheckin(ctx context.Context, auth Auth) (bool, bool, float64, string) {
	raw, err := minimaxRequest(ctx, p.doer, http.MethodGet, minimaxSigninStatus, auth, nil)
	if err != nil {
		return false, false, 0, "签到状态读取失败：" + minimaxHTTPError(err).Error()
	}
	root, err := decodeMap(raw)
	if err != nil {
		return false, false, 0, "签到状态读取失败"
	}
	if code := minimaxCode(root); code != 0 && code != 9095 {
		return false, false, 0, minimaxBusinessError(code, root).Error()
	}
	data := unwrapMap(root, "data")
	if data == nil {
		data = root
	}

	days := findArray(data, "days")
	if len(days) > 0 {
		var todayPoints float64
		var todayStatus float64
		var todayFound bool
		for _, item := range days {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			isToday, _ := boolean(m, "is_today", "isToday")
			if !isToday {
				continue
			}
			todayPoints, _ = num(m, "points", "credits", "amount")
			todayStatus, _ = num(m, "status")
			todayFound = true
		}
		checked := todayFound && todayStatus >= 3
		available := !checked
		return checked, available, todayPoints, ""
	}

	checked, _ := boolean(data, "checked_in", "checkedIn", "has_checked_in", "hasCheckedIn")
	available := !checked
	daily, _ := num(data, "credits", "daily_credits", "dailyCredit", "reward", "amount")
	return checked, available, daily, ""
}

func minimaxCode(root map[string]any) int {
	if root == nil {
		return 0
	}
	if value, ok := num(root, "code", "statusCode", "status_code", "status"); ok {
		return int(value)
	}
	if base := unwrapMap(root, "base_resp", "baseResp"); base != nil {
		if value, ok := num(base, "status_code", "statusCode", "status_code", "status"); ok {
			return int(value)
		}
	}
	return 0
}

func minimaxBusinessError(code int, root map[string]any) error {
	message := firstMinimaxError(root)
	if message == "" {
		message = fmt.Sprintf("MiniMax 返回错误码 %d", code)
	}
	switch code {
	case 9095:
		return ErrAlreadyClaim
	case 401:
		return fmt.Errorf(i18n.T("%w：请在 MiniMax Code 中重新登录"), ErrExpired)
	case 403:
		return fmt.Errorf(i18n.T("%w：MiniMax 拒绝了该请求"), ErrBlocked)
	}
	return errors.New(message)
}

func firstMinimaxError(root map[string]any) string {
	for _, key := range []string{"message", "msg", "error", "errmsg", "err_msg"} {
		if v, ok := lookup(root, key); ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	if base := unwrapMap(root, "base_resp", "baseResp"); base != nil {
		for _, key := range []string{"status_msg", "statusMessage", "message", "msg"} {
			if v, ok := lookup(base, key); ok {
				if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s)
				}
			}
		}
	}
	if data := unwrapMap(root, "data"); data != nil {
		return firstMinimaxError(data)
	}
	return ""
}

func minimaxHTTPError(err error) error {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.Status {
		case http.StatusUnauthorized:
			return fmt.Errorf(i18n.T("%w：请在 MiniMax Code 中重新登录"), ErrExpired)
		case http.StatusForbidden:
			return fmt.Errorf(i18n.T("%w：MiniMax 拒绝了该请求"), ErrBlocked)
		}
		return errors.New(i18n.TF("MiniMax 请求失败（HTTP %d）", httpErr.Status))
	}
	return err
}
