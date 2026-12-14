package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zhi-ai-assistant/internal/buildinfo"
	"zhi-ai-assistant/internal/core/model"
	"zhi-ai-assistant/internal/i18n"
)

const (
	minimaxCreditURL    = "https://www.minimax.cn/backend/account/token_plan_credit?business=Agent&device_platform=desktop"
	minimaxSigninStatus = "https://agent.minimax.cn/minimax-cloud/api/v1/signin/status"
	minimaxSigninClaim  = "https://agent.minimax.cn/minimax-cloud/api/v1/signin/claim"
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

func minimaxHeaders(auth Auth, origin string) map[string]string {
	headers := map[string]string{
		"Authorization": "Bearer " + auth.Token,
		"Origin":        origin,
		"Referer":       origin + "/",
		"User-Agent":    buildinfo.AppSlug,
		"Accept":        "application/json, text/plain, */*",
	}
	return headers
}

func (p *minimaxProvider) Fetch(ctx context.Context, auth Auth) (model.UsageSnapshot, error) {
	total, used, plan, reset, packList, ok := p.fetchCreditDetails(ctx, auth)
	if !ok {
		creditHeaders := minimaxHeaders(auth, "https://www.minimax.cn")
		raw, err := requestJSON(ctx, p.doer, http.MethodGet, minimaxCreditURL, creditHeaders, nil)
		debugLog("minimax", minimaxCreditURL, raw, err)
		if err != nil {
			return model.UsageSnapshot{}, minimaxHTTPError(err)
		}
		root, err := decodeMap(raw)
		if err != nil {
			return model.UsageSnapshot{}, err
		}
		if code := minimaxCode(root); code != 0 {
			return model.UsageSnapshot{}, minimaxBusinessError(code, root)
		}
		total, used, plan, reset, packList, ok = minimaxUsage(root)
		if !ok {
			return model.UsageSnapshot{}, errors.New(i18n.T("MiniMax 用量数据格式变化，暂时无法解析"))
		}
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

func (p *minimaxProvider) fetchCreditDetails(ctx context.Context, auth Auth) (float64, float64, string, string, []model.UsagePack, bool) {
	headers := minimaxHeaders(auth, "https://agent.minimax.cn")
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, minimaxCreditDetail, headers, nil)
	if err != nil {
		return 0, 0, "", "", nil, false
	}
	root, err := decodeMap(raw)
	if err != nil {
		return 0, 0, "", "", nil, false
	}
	if code := minimaxCode(root); code != 0 {
		return 0, 0, "", "", nil, false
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
		return 0, 0, "", "", nil, false
	}

	reset := ""
	if !latestExpiry.IsZero() {
		reset = latestExpiry.Format("2006-01-02 15:04:05")
	}

	return total, used, "", reset, packList, true
}

func lookupOrZero(m map[string]any, names ...string) any {
	v, ok := lookup(m, names...)
	if !ok {
		return nil
	}
	return v
}

func (p *minimaxProvider) fetchUserInfo(ctx context.Context, auth Auth, snapshot *model.UsageSnapshot) {
	headers := minimaxHeaders(auth, "https://agent.minimax.cn")
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, minimaxUserInfoURL, headers, nil)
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
	if user := unwrapMap(root, "data", "user", "userInfo"); user != nil {
		name := firstNonEmpty(text(user, "nickname", "username", "name"), auth.Name)
		if name != "" {
			snapshot.Account = maskAccount(name)
			snapshot.AccountRaw = name
		}
	}
}

func (p *minimaxProvider) Claim(ctx context.Context, auth Auth) (ClaimResult, error) {
	headers := minimaxHeaders(auth, "https://agent.minimax.cn")
	raw, err := requestJSON(ctx, p.doer, http.MethodPost, minimaxSigninClaim, headers, nil)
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
	headers := minimaxHeaders(auth, "https://agent.minimax.cn")
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, minimaxSigninStatus, headers, nil)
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

func minimaxUsage(root map[string]any) (float64, float64, string, string, []model.UsagePack, bool) {
	total, totalOK := num(root, "total_credits", "totalCredits")
	used, usedOK := num(root, "used_credits", "usedCredits")
	if totalOK && usedOK {
		return total, used, "", "", nil, true
	}

	var fallbackTotal, fallbackUsed float64
	found := false
	walkMaps(root, func(m map[string]any) {
		t, ok := num(m, "total_amount", "totalAmount", "total", "total_credits", "totalCredits")
		if !ok || t <= 0 {
			return
		}
		u, uok := num(m, "used_amount", "usedAmount", "used", "consumed", "consumed_credits", "consumedCredits", "used_credits", "usedCredits")
		if !uok {
			return
		}
		if !found || t > fallbackTotal {
			fallbackTotal = t
			fallbackUsed = u
			found = true
		}
	})
	if !found {
		fallbackTotal, found = minimaxFallbackTotal(root)
		if !found {
			return 0, 0, "", "", nil, false
		}
	}
	if fallbackUsed > fallbackTotal {
		fallbackUsed = fallbackTotal
	}

	plan := ""
	reset := ""
	var packList []model.UsagePack

	for _, item := range findArray(root, "credit_details", "credits", "packs", "entitlementPacks", "token_packs", "buckets") {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		limit, limitOK := num(m, "total_amount", "totalAmount", "total", "limit", "credits_limit", "total_credits", "totalCredits")
		if !limitOK || limit <= 0 {
			continue
		}
		usedVal, _ := num(m, "used_amount", "usedAmount", "used", "consumed", "used_credits", "usedCredits")
		remaining := limit - usedVal
		if remaining <= 0 {
			continue
		}
		name := text(m, "name", "plan_name", "planName", "title", "productName")
		expires := ""
		if raw, ok := lookup(m, "expire_time", "expireTime", "end_time", "endTime"); ok {
			expires = timeValue(raw).Format("2006-01-02 15:04:05")
		}
		packList = append(packList, model.UsagePack{
			Name:      name,
			Total:     limit,
			Remaining: remaining,
			Unit:      "credits",
			ExpiresAt: expires,
		})
	}

	if plan == "" {
		plan = text(root, "plan_name", "planName", "plan", "name", "current_plan")
	}
	if reset == "" {
		reset = text(root, "reset_at", "resetAt", "reset_time", "next_reset_time", "cycle_reset_time")
		if reset == "" {
			for _, item := range findArray(root, "credit_details", "credits", "packs", "buckets") {
				if m, ok := item.(map[string]any); ok {
					if raw, ok := lookup(m, "expire_time", "expireTime", "end_time", "endTime"); ok {
						if t := timeValue(raw); !t.IsZero() {
							reset = t.Format("2006-01-02 15:04:05")
							break
						}
					}
				}
			}
		}
	}
	return fallbackTotal, fallbackUsed, plan, reset, packList, true
}

func minimaxFallbackTotal(root map[string]any) (float64, bool) {
	var result float64
	var found bool
	walkMaps(root, func(m map[string]any) {
		if found {
			return
		}
		for _, key := range []string{"total", "total_amount", "totalAmount", "total_credits", "totalCredits", "total_balance"} {
			if v, ok := lookup(m, key); ok {
				if n, ok := numberValue(v); ok && n > 0 {
					result = n
					found = true
					return
				}
			}
		}
	})
	return result, found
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
