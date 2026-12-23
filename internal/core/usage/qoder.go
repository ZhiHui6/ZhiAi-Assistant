package usage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zhi-ai-assistant/internal/core/model"
	"zhi-ai-assistant/internal/i18n"
	"zhi-ai-assistant/internal/platform"
)

const (
	qoderOpenAPI     = "https://openapi.qoder.com.cn"
	qoderUsageURL    = qoderOpenAPI + "/sash/api/v2/me/usage"
	qoderUsageAltURL = qoderOpenAPI + "/api/v2/quota/usage"
	qoderCampaignURL = qoderOpenAPI + "/sash/api/v1/me/campaigns"

	qoderWebBase      = "https://qoder.cn"
	qoderWebCSRFEcho  = "_echo_csrf_using_sec_fetch_site_"
	qoderWebUsagePath = "/api/v2/me/usages/big_model_credits"
	qoderWebPlanPath  = "/api/v1/me/userplan"
	qoderWebMePath    = "/api/v1/me"
	qoderWebUsageURL  = qoderWebBase + qoderWebUsagePath
	qoderWebPlanURL   = qoderWebBase + qoderWebPlanPath
	qoderWebMeURL     = qoderWebBase + qoderWebMePath
)

type qoderProvider struct {
	doer Doer
	now  func() time.Time
}

func newQoderProvider(doer Doer) *qoderProvider {
	return &qoderProvider{doer: doer, now: time.Now}
}

func (p *qoderProvider) ID() string { return "qoder" }

func (p *qoderProvider) ReadLocal(env Env) (Auth, error) {
	dirs := []string{"com.qodercn.app.stable", "QoderCN", "Qoder CN", "QoderWork CN"}
	var lastErr error
	for _, name := range dirs {
		path := filepath.Join(env.AppData, name, "auth.v1.dat")
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		auth, err := parseQoderAuth(raw)
		if err == nil {
			auth.Source = SourceLocal
			return auth, nil
		}
		if key, keyErr := qoderOSCryptKey(filepath.Dir(path)); keyErr == nil {
			if plain, decryptErr := qoderDecryptOSCrypt(raw, key); decryptErr == nil {
				if decoded, parseErr := parseQoderAuth(plain); parseErr == nil {
					decoded.Source = SourceLocal
					return decoded, nil
				}
			}
		}
		lastErr = err
	}
	if lastErr != nil {
		return Auth{}, lastErr
	}
	return Auth{}, ErrNoAuth
}

func parseQoderAuth(raw []byte) (Auth, error) {
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	raw = bytes.Trim(raw, "\x00")
	var root map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		var encoded string
		if json.Unmarshal(raw, &encoded) == nil {
			encoded = strings.TrimSpace(encoded)
			if strings.HasPrefix(encoded, "{") {
				dec = json.NewDecoder(strings.NewReader(encoded))
				dec.UseNumber()
				if dec.Decode(&root) == nil {
					return parseQoderAuthMap(root)
				}
			}
		}
		if plain, derr := platform.UnprotectSecret(raw); derr == nil {
			dec = json.NewDecoder(bytes.NewReader(plain))
			dec.UseNumber()
			if dec.Decode(&root) == nil {
				return parseQoderAuthMap(root)
			}
		}
		return Auth{}, fmt.Errorf(i18n.T("%w：登录文件格式暂不支持，请填写 Token"), ErrEncrypted)
	}
	return parseQoderAuthMap(root)
}

func parseQoderAuthMap(root map[string]any) (Auth, error) {
	authRoot := root
	if nested := unwrapMap(root, "auth", "data", "credential", "credentials", "payload"); nested != nil {
		authRoot = nested
	}
	token := text(authRoot, "token", "accessToken", "access_token")
	if token == "" {
		if _, ok := lookup(authRoot, "token", "accessToken", "access_token"); ok {
			return Auth{}, fmt.Errorf(i18n.T("%w：请在 Qoder 中重新登录"), ErrEncrypted)
		}
		return Auth{}, ErrNoAuth
	}
	user := unwrapMap(authRoot, "user", "userInfo", "account")
	auth := Auth{
		Token:        token,
		RefreshToken: text(authRoot, "refreshToken", "refresh_token"),
		UserID:       firstText(user, authRoot, "id", "uid", "userId", "user_id"),
		Name:         firstText(user, authRoot, "name", "nickname", "displayName"),
		Email:        firstText(user, authRoot, "email"),
		DeviceID:     text(authRoot, "machineId", "machine_id", "machineid"),
	}
	if expires, ok := lookup(authRoot, "expiresAt", "expires_at", "expireAt", "expire_at"); ok {
		auth.ExpiresAt = timeValue(expires)
	}
	if !auth.ExpiresAt.IsZero() && auth.ExpiresAt.Before(pNow()) {
		return Auth{}, fmt.Errorf(i18n.T("%w：请在 Qoder 中重新登录"), ErrExpired)
	}
	return auth, nil
}

func pNow() time.Time { return time.Now() }

func firstText(primary, fallback map[string]any, names ...string) string {
	if value := text(primary, names...); value != "" {
		return value
	}
	return text(fallback, names...)
}

func qoderHeaders(auth Auth) map[string]string {
	return map[string]string{
		"Authorization":   "Bearer " + auth.Token,
		"Cosy-ClientType": "10",
		"User-Agent":      "Qoder",
	}
}

func (p *qoderProvider) Fetch(ctx context.Context, auth Auth) (model.UsageSnapshot, error) {
	// 浏览器登录拿到的是 qoder.cn 网页会话 Cookie，没有 openapi 令牌，改读网页用量接口。
	if strings.TrimSpace(auth.Token) == "" && strings.TrimSpace(auth.Cookie) != "" {
		return p.fetchWeb(ctx, auth)
	}
	headers := qoderHeaders(auth)
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, qoderUsageURL, headers, nil)
	debugLog("qoder", qoderUsageURL, raw, err)
	if err != nil {
		raw, err = requestJSON(ctx, p.doer, http.MethodGet, qoderUsageAltURL, headers, nil)
		debugLog("qoder", qoderUsageAltURL, raw, err)
	}
	if err != nil {
		if strings.TrimSpace(auth.Cookie) != "" {
			if snapshot, webErr := p.fetchWeb(ctx, auth); webErr == nil {
				return snapshot, nil
			}
		}
		return model.UsageSnapshot{}, qoderHTTPError(err)
	}
	root, err := decodeMap(raw)
	if err != nil {
		return model.UsageSnapshot{}, err
	}
	total, used, remaining, unit, plan, reset, packs, ok := qoderQuota(root)
	if !ok {
		return model.UsageSnapshot{}, errors.New(i18n.T("Qoder 用量数据格式变化，暂时无法解析"))
	}
	snapshot := model.UsageSnapshot{
		Account:    maskAccount(firstNonEmpty(auth.Name, auth.Email, auth.UserID)),
		AccountRaw: firstNonEmpty(auth.Name, auth.Email, auth.UserID),
		Plan:       plan,
		Unit:       unit,
		Total:      total,
		Used:       used,
		Remaining:  remaining,
		Percent:    normalizedPercent(used, total, 0),
		ResetAt:    reset,
		Packs:      packs,
		UpdatedAt:  p.now(),
	}
	if snapshot.Unit == "" {
		snapshot.Unit = "credits"
	}
	checked, available, daily, message := p.qoderCampaign(ctx, auth)
	snapshot.CheckedIn = checked
	snapshot.CheckinAvailable = available
	snapshot.DailyCredit = daily
	snapshot.Message = message
	return snapshot, nil
}

func (p *qoderProvider) Claim(ctx context.Context, auth Auth) (ClaimResult, error) {
	campaigns, err := p.qoderCampaigns(ctx, auth)
	if err != nil {
		return ClaimResult{}, err
	}
	var claimable *qoderCampaign
	already := false
	for i := range campaigns {
		if campaigns[i].claimed {
			already = true
		}
		if campaigns[i].claimable && claimable == nil {
			claimable = &campaigns[i]
		}
	}
	if claimable == nil {
		if already {
			return ClaimResult{Already: true, Message: "今日已领取"}, nil
		}
		return ClaimResult{}, errors.New(i18n.T("当前没有可领取的签到活动"))
	}
	url := qoderCampaignURL + "/" + claimable.id + "/claim"
	raw, err := requestJSON(ctx, p.doer, http.MethodPost, url, qoderHeaders(auth), map[string]any{})
	if err != nil {
		return ClaimResult{}, qoderHTTPError(err)
	}
	root, _ := decodeMap(raw)
	replayed, _ := boolean(root, "replayed")
	amount, _ := num(root, "amount", "credit", "credits", "reward")
	message := "签到成功"
	if replayed {
		message = "今日已领取"
	}
	return ClaimResult{Claimed: true, Already: replayed, Amount: amount, Message: message}, nil
}

type qoderCampaign struct {
	id        string
	claimable bool
	claimed   bool
	amount    float64
}

func (p *qoderProvider) qoderCampaigns(ctx context.Context, auth Auth) ([]qoderCampaign, error) {
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, qoderCampaignURL, qoderHeaders(auth), nil)
	if err != nil {
		return nil, qoderHTTPError(err)
	}
	root, err := decodeMap(raw)
	if err != nil {
		return nil, err
	}
	list := findArray(root, "campaigns")
	if list == nil {
		if data, ok := lookup(root, "data"); ok {
			if array, ok := data.([]any); ok {
				list = array
			}
		}
	}
	out := make([]qoderCampaign, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		action := strings.ToUpper(text(m, "actionType", "action_type", "type"))
		status := strings.ToUpper(text(m, "claimStatus", "claim_status", "status"))
		id := text(m, "id", "campaignId", "campaign_id")
		if action != "CLAIM_BENEFIT" || id == "" {
			continue
		}
		amount, _ := num(m, "amount", "credit", "credits", "reward", "dailyCredit")
		out = append(out, qoderCampaign{
			id:        id,
			claimable: status != "CLAIMED" && status != "EXPIRED" && status != "ENDED",
			claimed:   status == "CLAIMED",
			amount:    amount,
		})
	}
	return out, nil
}

func (p *qoderProvider) qoderCampaign(ctx context.Context, auth Auth) (bool, bool, float64, string) {
	campaigns, err := p.qoderCampaigns(ctx, auth)
	if err != nil {
		return false, false, 0, fmt.Sprintf("签到状态读取失败：%v", err)
	}
	checked := false
	available := false
	amount := 0.0
	for _, campaign := range campaigns {
		if campaign.claimed {
			checked = true
		}
		if campaign.claimable {
			available = true
			if amount == 0 {
				amount = campaign.amount
			}
		}
	}
	return checked, available, amount, ""
}

func qoderQuota(root map[string]any) (float64, float64, float64, string, string, string, []model.UsagePack, bool) {
	bestTotal := -1.0
	var best struct {
		total, used, remaining float64
		unit, plan, reset      string
	}
	walkMaps(root, func(m map[string]any) {
		total, ok := num(m, "total", "totalAmount", "total_amount", "limit", "limitNum", "quotaTotal", "amount")
		if !ok || total <= 0 {
			return
		}
		used, usedOK := num(m, "used", "usedAmount", "used_amount", "consumed", "consumedAmount", "credit", "usedCredit")
		remaining, remainOK := num(m, "remaining", "remain", "balance", "available", "remainCredit", "remainingCredit")
		if !usedOK && !remainOK {
			return
		}
		if !usedOK {
			used = total - remaining
		}
		if !remainOK {
			remaining = total - used
		}
		if used < 0 {
			used = 0
		}
		if remaining < 0 {
			remaining = 0
		}
		if total > bestTotal {
			bestTotal = total
			best.total = total
			best.used = used
			best.remaining = remaining
			best.unit = text(m, "unit", "creditUnit", "credit_unit")
			best.plan = text(m, "planName", "plan_name", "plan", "packageName", "name", "title")
			best.reset = text(m, "resetAt", "reset_at", "resetTime", "reset_time", "expireAt", "expiresAt", "periodEnd")
		}
	})
	if bestTotal < 0 {
		return 0, 0, 0, "", "", "", nil, false
	}
	if best.unit == "" {
		best.unit = text(root, "unit")
	}
	if best.plan == "" {
		best.plan = text(root, "planName", "plan_name", "plan", "packageName", "name", "title")
	}
	return best.total, best.used, best.remaining, best.unit, best.plan, best.reset, qoderPacks(root, best.unit), true
}

func qoderPacks(root map[string]any, unit string) []model.UsagePack {
	container := root
	if qu, ok := root["qoderUsage"].(map[string]any); ok {
		container = qu
	}
	names := map[string]string{"userQuota": "订阅额度", "addOnQuota": "加量包"}
	var packs []model.UsagePack
	for _, section := range []string{"userQuota", "addOnQuota"} {
		m, ok := container[section].(map[string]any)
		if !ok {
			continue
		}
		total, ok := num(m, "total")
		if !ok || total <= 0 {
			continue
		}
		remaining, _ := num(m, "remaining")
		if remaining < 0 {
			remaining = 0
		}
		sectionUnit := text(m, "unit")
		if sectionUnit == "" {
			sectionUnit = unit
		}
		packs = append(packs, model.UsagePack{
			Name:      names[section],
			Total:     total,
			Remaining: remaining,
			Unit:      sectionUnit,
			URL:       text(m, "detailUrl"),
		})
	}
	return packs
}

func qoderHTTPError(err error) error {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.Status {
		case http.StatusUnauthorized:
			return fmt.Errorf(i18n.T("%w：请在 Qoder 中重新登录"), ErrExpired)
		case http.StatusForbidden:
			return fmt.Errorf(i18n.T("%w：Qoder 拒绝了该请求"), ErrBlocked)
		case http.StatusTooManyRequests:
			return fmt.Errorf(i18n.T("%w：请求过于频繁，请稍后再试"), ErrBlocked)
		}
		return errors.New(i18n.TF("Qoder 请求失败（HTTP %d）", httpErr.Status))
	}
	return err
}

// fetchWeb 用浏览器登录得到的站点会话 Cookie 读取用量、套餐与账号信息。
func (p *qoderProvider) fetchWeb(ctx context.Context, auth Auth) (model.UsageSnapshot, error) {
	base := qoderWebBaseFor(auth)
	usageURL := base + qoderWebUsagePath
	planURL := base + qoderWebPlanPath
	meURL := base + qoderWebMePath
	headers := qoderWebHeaders(base, auth.Cookie)
	raw, err := requestJSON(ctx, p.doer, http.MethodGet, usageURL, headers, nil)
	debugLog("qoder-web", usageURL, raw, err)
	if err != nil {
		return model.UsageSnapshot{}, qoderHTTPError(err)
	}
	usageRoot, err := decodeMap(raw)
	if err != nil {
		return model.UsageSnapshot{}, err
	}
	total, used, remaining, unit, _, _, packs, ok := qoderWebQuota(usageRoot)
	if !ok {
		return model.UsageSnapshot{}, errors.New(i18n.T("Qoder 用量数据格式变化，暂时无法解析"))
	}
	plan, reset := "", ""
	if planRaw, planErr := requestJSON(ctx, p.doer, http.MethodGet, planURL, headers, nil); planErr == nil {
		debugLog("qoder-web", planURL, planRaw, planErr)
		if planRoot, decodeErr := decodeMap(planRaw); decodeErr == nil {
			plan = qoderWebPlanName(planRoot)
			reset = qoderWebReset(planRoot)
		}
	}
	account := ""
	if meRaw, meErr := requestJSON(ctx, p.doer, http.MethodGet, meURL, headers, nil); meErr == nil {
		debugLog("qoder-web", meURL, meRaw, meErr)
		if meRoot, decodeErr := decodeMap(meRaw); decodeErr == nil {
			account = qoderWebAccount(meRoot)
		}
	}
	snapshot := model.UsageSnapshot{
		Account:    maskAccount(account),
		AccountRaw: account,
		Plan:       plan,
		Unit:       unit,
		Total:      total,
		Used:       used,
		Remaining:  remaining,
		Percent:    normalizedPercent(used, total, 0),
		ResetAt:    reset,
		Packs:      packs,
		UpdatedAt:  p.now(),
	}
	if snapshot.Unit == "" {
		snapshot.Unit = "credits"
	}
	return snapshot, nil
}

// qoderWebBaseFor 根据浏览器登录命中的站点选择用量接口域名（qoder.cn 或 qoder.com.cn）。
func qoderWebBaseFor(auth Auth) string {
	domain := strings.ToLower(strings.TrimSpace(auth.Domain))
	domain = strings.TrimPrefix(strings.TrimPrefix(domain, "https://"), "http://")
	domain = strings.TrimSuffix(domain, "/")
	if strings.HasPrefix(domain, "qoder.") {
		return "https://" + domain
	}
	return qoderWebBase
}

func qoderWebHeaders(base, cookie string) map[string]string {
	headers := map[string]string{
		"Cookie":           cookie,
		"X-Requested-With": "XMLHttpRequest",
		"X-Timezone":       "Asia/Shanghai",
		"Referer":          base + "/account/usage",
		"Origin":           base,
		"Accept-Language":  "zh-CN,zh;q=0.9",
		"User-Agent":       "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Edg/120.0.0.0",
		// 站点对页面导航不下发 qoder_csrf_token Cookie，而是用 Sec-Fetch-Site 回显占位符做 CSRF 校验。
		"Sec-Fetch-Site": "same-origin",
		"Sec-Fetch-Mode": "cors",
		"Sec-Fetch-Dest": "empty",
	}
	csrf := cookieValue(cookie, "qoder_csrf_token")
	if csrf == "" {
		csrf = qoderWebCSRFEcho
	}
	headers["X-CSRF-TOKEN"] = csrf
	return headers
}

// cookieValue 从 Cookie 请求头中取出指定名称的值。
func cookieValue(header, name string) string {
	for _, part := range strings.Split(header, ";") {
		pair := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(pair) == 2 && strings.TrimSpace(pair[0]) == name {
			return strings.TrimSpace(pair[1])
		}
	}
	return ""
}

// qoderQuotaSummary 解析网页用量里的 quota_summary（limit_value / used_value / remaining_value / unit）。
// 体验版 / 免费版账号的额度常为 0，不能把 0 当作格式异常。
func qoderQuotaSummary(section any) (total, used, remaining float64, unit string, ok bool) {
	m, _ := section.(map[string]any)
	if m == nil {
		return 0, 0, 0, "", false
	}
	summary := unwrapMap(m, "quota_summary", "quotaSummary")
	if summary == nil {
		return 0, 0, 0, "", false
	}
	totalValue, hasTotal := lookup(summary, "limit_value", "limitValue", "total")
	if !hasTotal {
		return 0, 0, 0, "", false
	}
	total = 0
	if totalValue != nil {
		if parsed, okTotal := numberValue(totalValue); okTotal {
			total = parsed
		} else {
			return 0, 0, 0, "", false
		}
	}
	if total < 0 {
		total = 0
	}
	used, usedOK := num(summary, "used_value", "usedValue", "used")
	remaining, remainOK := num(summary, "remaining_value", "remainingValue", "remaining")
	if !usedOK && !remainOK {
		used = 0
		remaining = total
	}
	if !usedOK {
		used = total - remaining
	}
	if !remainOK {
		remaining = total - used
	}
	if used < 0 {
		used = 0
	}
	if remaining < 0 {
		remaining = 0
	}
	return total, used, remaining, text(summary, "unit"), true
}

func qoderWebQuota(root map[string]any) (float64, float64, float64, string, string, string, []model.UsagePack, bool) {
	containers := []map[string]any{root}
	for _, key := range []string{"data", "result", "quota"} {
		if child := unwrapMap(root, key); child != nil {
			containers = append(containers, child)
		}
	}
	for _, container := range containers {
		if total, used, remaining, unit, ok := qoderWebQuotaFrom(container); ok {
			return total, used, remaining, unit, "", "", qoderWebPacks(container, unit), true
		}
	}
	for _, container := range containers {
		if text(container, "errorCode", "error") != "" {
			return 0, 0, 0, "", "", "", nil, false
		}
	}
	// 响应 200 但没有给出额度区块：按当前额度为 0 处理（例如体验版页面显示 0/0）。
	return 0, 0, 0, "", "", "", nil, true
}

func qoderWebQuotaFrom(container map[string]any) (total, used, remaining float64, unit string, ok bool) {
	// 主额度取订阅计划额度，其次取总额度；加量包单列，与桌面端接口口径一致。
	foundSection := false
	for _, key := range []string{"plan_quota", "planQuota", "total_quota", "totalQuota", "resource_package_quota", "resourcePackageQuota"} {
		section, found := lookup(container, key)
		if !found {
			continue
		}
		foundSection = true
		if t, u, r, un, valid := qoderQuotaSummary(section); valid {
			total, used, remaining, unit, ok = t, u, r, un, true
			break
		}
	}
	if !ok && !foundSection {
		return 0, 0, 0, "", false
	}
	if unit == "" {
		unit = text(container, "unit")
	}
	return total, used, remaining, unit, true
}

func qoderWebPacks(root map[string]any, unit string) []model.UsagePack {
	names := map[string]string{"plan_quota": "订阅额度", "planQuota": "订阅额度", "resource_package_quota": "加量包", "resourcePackageQuota": "加量包"}
	var packs []model.UsagePack
	seen := map[string]bool{}
	for _, key := range []string{"plan_quota", "planQuota", "resource_package_quota", "resourcePackageQuota"} {
		section, found := lookup(root, key)
		if !found {
			continue
		}
		total, _, remaining, secUnit, ok := qoderQuotaSummary(section)
		if !ok {
			continue
		}
		name := names[key]
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if secUnit == "" {
			secUnit = unit
		}
		packs = append(packs, model.UsagePack{Name: name, Total: total, Remaining: remaining, Unit: secUnit})
	}
	return packs
}

func qoderWebPlanName(root map[string]any) string {
	maps := []map[string]any{root}
	for _, key := range []string{"data", "plan", "subscription", "userplan", "user_plan"} {
		if child := unwrapMap(root, key); child != nil {
			maps = append(maps, child)
		}
	}
	for index, m := range maps {
		if value := text(m, "plan_name", "planName", "display_name", "displayName"); value != "" {
			return qoderPlanDisplay(value)
		}
		if value := text(m, "plan_tier", "planTier"); value != "" {
			return qoderPlanDisplay(value)
		}
		if index > 0 {
			if value := text(m, "name", "title"); value != "" {
				return qoderPlanDisplay(value)
			}
		}
	}
	var out string
	walkMaps(root, func(m map[string]any) {
		if out != "" {
			return
		}
		if value := text(m, "plan_tier", "planTier"); value != "" {
			out = qoderPlanDisplay(value)
		}
	})
	return out
}

func qoderPlanDisplay(raw string) string {
	value := strings.ToUpper(strings.TrimSpace(raw))
	switch value {
	case "PLAN_TIER_FREE":
		return "Free"
	case "PLAN_TIER_LITE":
		return "Lite"
	case "PLAN_TIER_PRO":
		return "Pro"
	case "PLAN_TIER_PRO_TRIAL":
		return "Pro Trial"
	case "PLAN_TIER_PRO_PLUS":
		return "Pro+"
	case "PLAN_TIER_ULTRA":
		return "Ultra"
	case "PLAN_TIER_TEAM", "ORGANIZATION_PLAN_TIER_TEAM":
		return "Team"
	case "PLAN_TIER_ENTERPRISE", "ORGANIZATION_PLAN_TIER_ENTERPRISE":
		return "Enterprise"
	case "PLAN_TIER_UNSPECIFIED":
		return ""
	}
	return raw
}

func qoderWebReset(root map[string]any) string {
	var at time.Time
	walkMaps(root, func(m map[string]any) {
		if !at.IsZero() {
			return
		}
		if value, ok := lookup(m, "next_refresh_date", "nextRefreshDate", "next_refresh_time", "nextRefreshTime"); ok {
			at = timeValue(value)
		}
	})
	if at.IsZero() || at.Year() < 2000 || at.Year() > 2100 {
		// 体验版 / 免费版会返回 9999 年之类的占位时间，忽略。
		return ""
	}
	return at.Format("2006-01-02 15:04:05")
}

func qoderWebAccount(root map[string]any) string {
	base := root
	for _, key := range []string{"data", "user", "userInfo", "account"} {
		if child := unwrapMap(root, key); child != nil {
			base = child
			break
		}
	}
	// 网页端账号区域展示的是邮箱（昵称 / name 可能是内部随机标识），优先取邮箱。
	return firstNonEmpty(
		text(base, "email", "mail", "userEmail", "account"),
		text(root, "email", "mail", "userEmail", "account"),
		text(base, "name", "nickname", "displayName", "username"),
		text(root, "name", "nickname", "displayName", "username"),
	)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
