package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
	"zhi-ai-assistant/internal/core/model"
	"zhi-ai-assistant/internal/i18n"
)

const (
	browserLoginTTL         = 5 * time.Minute
	browserLoginPollTimeout = 8 * time.Second
	browserCandidateTimeout = 9 * time.Second
	maxLoginCandidates      = 10
)

var (
	jwtTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}$`)
	loginURLs       = map[string]string{
		"qoder":     "https://qoder.cn/users/sign-in?oauth_callback=https%3A%2F%2Fqoder.cn%2Faccount%2Fusage",
		"workbuddy": "https://www.workbuddy.cn/login",
		"trae":      "https://www.trae.cn/login",
		"minimax":   "https://agent.minimax.cn/",
		"teleagent": "https://agent.teleai.com.cn/meter/teleagent-login/login?redirect_url=https%3A%2F%2Fagent.teleai.com.cn%2Fmeter%2Fteleagent%2Fuser%2Fportal%2Fstar-bill",
	}
	tokenHarvestJS = `(function(){
  var out = {};
  var jwt = /^[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}$/;
  var add = function(v){
    if (typeof v !== 'string') return;
    var s = v.trim();
    if (!s || s.length > 4096) return;
    var bare = s.replace(/^"|"$/g, '').replace(/^(Bearer|Cloud-IDE-JWT)\s+/i, '');
    if (jwt.test(bare) || /^[A-Za-z0-9_.:\-]{24,}$/.test(bare)) out[bare] = 1;
  };
  var scan = function(v){
    add(v);
    try {
      var o = JSON.parse(v);
      if (o && typeof o === 'object') { for (var k in o) { var c = o[k]; if (typeof c === 'string') add(c); else if (c && typeof c === 'object') scan(JSON.stringify(c)); } }
    } catch (e) {}
  };
  try { var keys = ['_token','token','access_token','accessToken','auth_token']; for (var k = 0; k < keys.length; k++) { var v0 = localStorage.getItem(keys[k]); if (v0) scan(v0); } } catch (e) {}
  try { for (var i = 0; i < localStorage.length; i++) scan(localStorage.getItem(localStorage.key(i)) || ''); } catch (e) {}
  try { for (var j = 0; j < sessionStorage.length; j++) scan(sessionStorage.getItem(sessionStorage.key(j)) || ''); } catch (e) {}
  try { document.cookie.split(';').forEach(function(p){ add(p.split('=').slice(1).join('=')); }); } catch (e) {}
  return Object.keys(out).slice(0, 24);
})()`
)

type BrowserLoginStart struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	ExpiresIn int    `json:"expiresIn"`
}

type BrowserLoginPoll struct {
	Done  bool   `json:"done"`
	Error string `json:"error,omitempty"`
}

// loginCandidate 是一次待验证的浏览器凭据：token 或 Cookie 串，domain 标记 Cookie 所属站点。
type loginCandidate struct {
	token  string
	cookie string
	domain string
}

type browserLoginSession struct {
	id       string
	platform string
	expires  time.Time
	proc     *exec.Cmd
	done     chan struct{}
	profile  string
	debug    string
	host     string
}

func (m *Manager) StartBrowserLogin(platform string) (BrowserLoginStart, error) {
	if !m.valid(platform) {
		return BrowserLoginStart{}, errors.New(i18n.T("未知平台"))
	}
	loginURL, ok := loginURLs[platform]
	if !ok {
		return BrowserLoginStart{}, errors.New(i18n.T("该平台暂不支持浏览器登录"))
	}
	exe, ok := findDefaultBrowser()
	if !ok {
		var err error
		exe, err = findBrowserExecutable()
		if err != nil {
			return BrowserLoginStart{}, err
		}
	}
	port, err := freePort()
	if err != nil {
		return BrowserLoginStart{}, err
	}
	profile, err := os.MkdirTemp("", "zhi-ai-login-")
	if err != nil {
		return BrowserLoginStart{}, err
	}
	args := []string{
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--window-size=980,760",
		loginURL,
	}
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(profile)
		return BrowserLoginStart{}, fmt.Errorf(i18n.T("无法启动浏览器：%w"), err)
	}
	session := &browserLoginSession{
		id:       randomLoginID(),
		platform: platform,
		expires:  time.Now().Add(browserLoginTTL),
		proc:     cmd,
		done:     make(chan struct{}),
		profile:  profile,
		debug:    fmt.Sprintf("http://127.0.0.1:%d", port),
		host:     loginHost(loginURL),
	}
	go func() {
		_ = cmd.Wait()
		close(session.done)
	}()
	m.loginMu.Lock()
	if m.logins == nil {
		m.logins = map[string]*browserLoginSession{}
	}
	m.logins[session.id] = session
	m.loginMu.Unlock()
	return BrowserLoginStart{ID: session.id, URL: loginURL, ExpiresIn: int(browserLoginTTL.Seconds())}, nil
}

func (m *Manager) PollBrowserLogin(platform, loginID string) (BrowserLoginPoll, error) {
	m.loginMu.Lock()
	session := m.logins[loginID]
	m.loginMu.Unlock()
	if session == nil || session.platform != platform {
		return BrowserLoginPoll{Done: true, Error: "登录会话不存在，请重新发起"}, nil
	}
	if time.Now().After(session.expires) {
		m.closeBrowserLogin(session)
		return BrowserLoginPoll{Done: true, Error: "登录已超时，请重新发起"}, nil
	}
	if session.exited() {
		m.closeBrowserLogin(session)
		return BrowserLoginPoll{Done: true, Error: "登录窗口已关闭，请重新发起"}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), browserLoginPollTimeout)
	var tokens []string
	if harvested, tokenErr := harvestTokens(ctx, session.debug, session.host); tokenErr == nil {
		tokens = harvested
	}
	// 部分平台的登录态只落在 Cookie 中（如 MiniMax Code / Qoder 网页版），这里一并采集：
	// Cookie 值可能本身就是凭据，完整的 Cookie 串则要随请求一起带上。
	var loginCandidates []loginCandidate
	var cookieHeader string
	if spec, ok := loginCookieSpecs[platform]; ok {
		if spec.cookieOnly {
			// 登录会在不同站点间跳转（如 Qoder 在 qoder.com.cn 完成 SSO、用量页在 qoder.cn），
			// 按站点分别整理 Cookie 串，逐个验证，避免跨域重复 Cookie 干扰。
			if jars, jarErr := harvestCookieJars(ctx, session.debug, spec.bases); jarErr == nil {
				for _, jar := range jars {
					loginCandidates = append(loginCandidates, loginCandidate{cookie: jar.header, domain: jar.base})
				}
			}
		} else if values, header, cookieErr := harvestLoginCookies(ctx, session.debug, spec); cookieErr == nil {
			cookieHeader = header
			if len(spec.names) > 0 {
				// 指定了 Cookie 名的平台（如 TeleAgent）命中更准，优先尝试。
				tokens = mergeTokens(values, tokens)
			} else {
				tokens = mergeTokens(tokens, values)
			}
			for _, token := range tokens {
				loginCandidates = append(loginCandidates, loginCandidate{token: token, cookie: cookieHeader})
			}
			// 纯 Cookie 会话允许没有 token，作为最后的兜底候选。
			if len(spec.names) == 0 && cookieHeader != "" {
				loginCandidates = append(loginCandidates, loginCandidate{cookie: cookieHeader})
			}
		}
	} else {
		for _, token := range tokens {
			loginCandidates = append(loginCandidates, loginCandidate{token: token})
		}
	}
	cancel()

	var cred model.UsageCredential
	var snapshot model.UsageSnapshot
	if len(loginCandidates) == 0 {
		return BrowserLoginPoll{Error: "等待浏览器完成登录"}, nil
	}
	if len(loginCandidates) > maxLoginCandidates {
		loginCandidates = loginCandidates[:maxLoginCandidates]
	}
	cred, snapshot, err := m.validateCandidates(platform, loginCandidates)
	if err != nil {
		detail := fmt.Sprintf("已尝试 %d 个凭据：%s", len(loginCandidates), err.Error())
		if cookieHeader != "" {
			detail += "；已带 Cookie"
		}
		return BrowserLoginPoll{Error: "未能读取到可用的登录信息（" + detail + "），请确认已完成登录"}, nil
	}
	if err := m.creds.Set(platform, cred); err != nil {
		m.closeBrowserLogin(session)
		return BrowserLoginPoll{Done: true, Error: err.Error()}, err
	}
	now := m.now()
	snapshot.Account = maskAccount(snapshot.Account)
	snapshot.UpdatedAt = now
	if snapshot.Unit == "" {
		snapshot.Unit = "credits"
	}
	m.update(platform, func(st *model.UsagePlatformState) {
		st.Snapshot = snapshot
		st.Source = SourceBrowser
		st.AuthState = AuthOK
		st.LastError = ""
		st.LastFetchAt = now
		st.Attempts = 0
		st.AttemptDate = ""
		st.RetryAt = time.Time{}
		st.SignedOut = false
		st.Preferred = SourceBrowser
	})
	m.closeBrowserLogin(session)
	return BrowserLoginPoll{Done: true}, nil
}

func (m *Manager) CancelBrowserLogin(loginID string) {
	m.loginMu.Lock()
	session := m.logins[loginID]
	m.loginMu.Unlock()
	if session != nil {
		m.closeBrowserLogin(session)
	}
}

func (m *Manager) cleanupBrowserLogins() {
	m.loginMu.Lock()
	var stale []*browserLoginSession
	for _, session := range m.logins {
		if time.Now().After(session.expires) || session.exited() {
			stale = append(stale, session)
		}
	}
	m.loginMu.Unlock()
	for _, session := range stale {
		m.closeBrowserLogin(session)
	}
}

func (m *Manager) closeBrowserLogin(session *browserLoginSession) {
	m.loginMu.Lock()
	delete(m.logins, session.id)
	m.loginMu.Unlock()
	if session.proc != nil && session.proc.Process != nil {
		_ = session.proc.Process.Kill()
	}
	if session.profile != "" {
		_ = os.RemoveAll(session.profile)
	}
}

func (s *browserLoginSession) exited() bool {
	if s == nil || s.done == nil {
		return true
	}
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

func (m *Manager) validateCandidates(platform string, candidates []loginCandidate) (model.UsageCredential, model.UsageSnapshot, error) {
	provider := m.providers[platform]
	if provider == nil {
		return model.UsageCredential{}, model.UsageSnapshot{}, errors.New(i18n.T("未知平台"))
	}
	var lastErr error
	var errDetails []string
	var fallback *model.UsageSnapshot
	var fallbackCred model.UsageCredential
	for index, candidate := range candidates {
		ctx, cancel := context.WithTimeout(context.Background(), browserCandidateTimeout)
		auth := Auth{Token: candidate.token, Cookie: candidate.cookie, Domain: candidate.domain, Source: SourceBrowser}
		if platform == "workbuddy" && auth.Domain == "" {
			auth.Domain = "workbuddy.cn"
		}
		snapshot, err := provider.Fetch(ctx, auth)
		cancel()
		cred := model.UsageCredential{Token: candidate.token, Cookie: candidate.cookie, Domain: candidate.domain}
		if err != nil {
			lastErr = err
			label := candidate.domain
			if label == "" {
				label = fmt.Sprintf("凭据%d", index+1)
			}
			errDetails = append(errDetails, fmt.Sprintf("%s: %s", label, err.Error()))
			continue
		}
		// 有些凭据能让接口返回 200 但数据为空，先记下继续找有数据的凭据。
		if snapshotHasData(snapshot) {
			return cred, snapshot, nil
		}
		if fallback == nil {
			copied := snapshot
			fallback = &copied
			fallbackCred = cred
		}
	}
	if fallback != nil {
		return fallbackCred, *fallback, nil
	}
	if lastErr != nil {
		if len(errDetails) > 1 {
			return model.UsageCredential{}, model.UsageSnapshot{}, errors.New(strings.Join(errDetails, "；"))
		}
		return model.UsageCredential{}, model.UsageSnapshot{}, lastErr
	}
	return model.UsageCredential{}, model.UsageSnapshot{}, errors.New(i18n.T("没有可用凭据"))
}

// snapshotHasData 判断抓取结果是否真的读到了账号或额度。
func snapshotHasData(snapshot model.UsageSnapshot) bool {
	if strings.TrimSpace(snapshot.AccountRaw) != "" || strings.TrimSpace(snapshot.Account) != "" {
		return true
	}
	return snapshot.Total > 0 || snapshot.Remaining > 0 || len(snapshot.Packs) > 0
}

// harvestTokens 在所有登录相关页面上执行采集脚本：登录跳转会切换页面，
// 凭据可能只写在其中一个页面的存储里，因此逐个页面采集并合并。
func harvestTokens(ctx context.Context, debugBase, host string) ([]string, error) {
	targets, err := listTargets(ctx, debugBase)
	if err != nil {
		return nil, err
	}
	var out []string
	var lastErr error
	for _, target := range orderTargets(targets, host) {
		value, err := evaluateTarget(ctx, target.ws, tokenHarvestJS)
		if err != nil {
			lastErr = err
			continue
		}
		var tokens []string
		if err := json.Unmarshal(value, &tokens); err != nil {
			lastErr = err
			continue
		}
		out = mergeTokens(out, tokens)
	}
	if len(out) > 0 {
		return out, nil
	}
	return nil, lastErr
}

// loginCookieSpec 描述某平台的登录 Cookie 特征：按域名片段过滤，
// names 为空时改为按取值形态挑选形似凭据的 Cookie。
type loginCookieSpec struct {
	domain string
	names  []string
	// cookieOnly 表示平台不使用可提取的 token，而是直接带完整 Cookie 调用网页接口。
	cookieOnly bool
	// bases 为 cookieOnly 平台需要分别整理 Cookie 串的站点域名。
	bases []string
}

var loginCookieSpecs = map[string]loginCookieSpec{
	"qoder":     {domain: "qoder.cn", cookieOnly: true, bases: []string{"qoder.cn", "qoder.com.cn"}},
	"teleagent": {domain: "teleai", names: []string{"operationToken", "operToken", "user_token", "sso_token", "console_token"}},
	"minimax":   {domain: "minimax"},
}

// cookieTokenPattern 匹配不透明凭据（如 "tenant:JWT"）。
var cookieTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_.:\-]{24,}$`)

func tokenLikeCookie(value string) bool {
	return jwtTokenPattern.MatchString(value) || cookieTokenPattern.MatchString(value)
}

func mergeTokens(base, extra []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(base)+len(extra))
	for _, list := range [][]string{base, extra} {
		for _, token := range list {
			token = strings.TrimSpace(token)
			if token == "" || seen[token] {
				continue
			}
			seen[token] = true
			out = append(out, token)
		}
	}
	return out
}

type cdpCookie struct {
	Name    string  `json:"name"`
	Value   string  `json:"value"`
	Domain  string  `json:"domain"`
	Path    string  `json:"path"`
	Expires float64 `json:"expires"`
}

// fetchAllCookies 通过 CDP 读取浏览器中的全部 Cookie，兼容 HttpOnly 场景。
func fetchAllCookies(ctx context.Context, debugBase string) ([]cdpCookie, error) {
	wsURL, err := pageWebSocketURL(ctx, debugBase, "")
	if err != nil {
		return nil, err
	}
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	if err := conn.WriteJSON(map[string]any{"id": 1, "method": "Network.getAllCookies"}); err != nil {
		return nil, err
	}
	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return nil, err
		}
		var message struct {
			ID     int `json:"id"`
			Result struct {
				Cookies []cdpCookie `json:"cookies"`
			} `json:"result"`
		}
		if err := json.Unmarshal(raw, &message); err != nil || message.ID != 1 {
			continue
		}
		return message.Result.Cookies, nil
	}
}

// harvestCookieJars 按站点分别整理 Cookie 串（Qoder 登录在多个站点间跳转，不同域名各有自己的会话）。
type cookieJarSummary struct {
	base   string
	header string
}

func harvestCookieJars(ctx context.Context, debugBase string, bases []string) ([]cookieJarSummary, error) {
	cookies, err := fetchAllCookies(ctx, debugBase)
	if err != nil {
		return nil, err
	}
	now := float64(time.Now().Unix())
	var jars []cookieJarSummary
	for _, base := range bases {
		seenName := map[string]bool{}
		var pairs []string
		for _, cookie := range cookies {
			value := strings.TrimSpace(cookie.Value)
			if cookie.Name == "" || value == "" {
				continue
			}
			if cookie.Expires > 0 && cookie.Expires < now {
				continue
			}
			domain := strings.TrimPrefix(strings.ToLower(cookie.Domain), ".")
			if domain != base && !strings.HasSuffix(domain, "."+base) {
				continue
			}
			if seenName[cookie.Name] || !cookiePathRelevant(cookie.Path) {
				continue
			}
			seenName[cookie.Name] = true
			pairs = append(pairs, cookie.Name+"="+value)
		}
		if len(pairs) > 0 {
			jars = append(jars, cookieJarSummary{base: base, header: strings.Join(pairs, "; ")})
		}
	}
	return jars, nil
}

// harvestLoginCookies 通过 CDP 读取指定平台的 Cookie，兼容 HttpOnly 场景。
// 返回形似凭据的 Cookie 值，以及可直接用于请求头的完整 Cookie 串。
func harvestLoginCookies(ctx context.Context, debugBase string, spec loginCookieSpec) ([]string, string, error) {
	cookies, err := fetchAllCookies(ctx, debugBase)
	if err != nil {
		return nil, "", err
	}
	wanted := map[string]bool{}
	for _, name := range spec.names {
		wanted[name] = true
	}
	now := float64(time.Now().Unix())
	var tokens []string
	var pairs []string
	seenName := map[string]bool{}
	for _, cookie := range cookies {
		if spec.domain != "" && !strings.Contains(cookie.Domain, spec.domain) {
			continue
		}
		value := strings.TrimSpace(cookie.Value)
		if cookie.Name == "" || value == "" {
			continue
		}
		if cookie.Expires > 0 && cookie.Expires < now {
			continue
		}
		if len(wanted) > 0 {
			if wanted[cookie.Name] {
				tokens = append(tokens, value)
			}
		} else if !spec.cookieOnly && tokenLikeCookie(value) {
			tokens = append(tokens, value)
		}
		if seenName[cookie.Name] || !cookiePathRelevant(cookie.Path) {
			continue
		}
		seenName[cookie.Name] = true
		pairs = append(pairs, cookie.Name+"="+value)
	}
	return tokens, strings.Join(pairs, "; "), nil
}

// cookiePathRelevant 判断 Cookie 的 Path 是否会随用量接口请求一起发送。
func cookiePathRelevant(path string) bool {
	switch {
	case path == "" || path == "/":
		return true
	case strings.HasPrefix("/minimax-cloud", path):
		return true
	case strings.HasPrefix("/v1", path):
		return true
	case strings.HasPrefix("/backend", path):
		return true
	case strings.HasPrefix("/api", path):
		return true
	}
	return false
}

// cdpTarget 描述一个可调试的页面目标。
type cdpTarget struct {
	url string
	ws  string
}

func listTargets(ctx context.Context, debugBase string) ([]cdpTarget, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, debugBase+"/json/list", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var targets []struct {
		Type                 string `json:"type"`
		URL                  string `json:"url"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&targets); err != nil {
		return nil, err
	}
	var out []cdpTarget
	for _, target := range targets {
		if target.Type != "page" || target.WebSocketDebuggerURL == "" {
			continue
		}
		if !strings.HasPrefix(target.URL, "http://") && !strings.HasPrefix(target.URL, "https://") {
			continue
		}
		out = append(out, cdpTarget{url: target.URL, ws: target.WebSocketDebuggerURL})
	}
	if len(out) == 0 {
		return nil, errors.New(i18n.T("未找到可调试的登录页面"))
	}
	return out, nil
}

// orderTargets 把命中登录域名的页面排在前面。
func orderTargets(targets []cdpTarget, host string) []cdpTarget {
	if host == "" {
		return targets
	}
	ordered := make([]cdpTarget, 0, len(targets))
	var rest []cdpTarget
	for _, target := range targets {
		if strings.Contains(target.url, host) {
			ordered = append(ordered, target)
		} else {
			rest = append(rest, target)
		}
	}
	return append(ordered, rest...)
}

func pageWebSocketURL(ctx context.Context, debugBase, host string) (string, error) {
	targets, err := listTargets(ctx, debugBase)
	if err != nil {
		return "", err
	}
	return orderTargets(targets, host)[0].ws, nil
}

// evaluateTarget 在指定页面上执行 JS，返回求值结果（returnByValue）。
func evaluateTarget(ctx context.Context, wsURL, expression string) (json.RawMessage, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))

	request := map[string]any{
		"id":     1,
		"method": "Runtime.evaluate",
		"params": map[string]any{
			"expression":    expression,
			"returnByValue": true,
		},
	}
	if err := conn.WriteJSON(request); err != nil {
		return nil, err
	}
	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return nil, err
		}
		var message struct {
			ID     int `json:"id"`
			Result struct {
				Result struct {
					Value json.RawMessage `json:"value"`
				} `json:"result"`
			} `json:"result"`
		}
		if err := json.Unmarshal(raw, &message); err != nil {
			continue
		}
		if message.ID != 1 {
			continue
		}
		return message.Result.Result.Value, nil
	}
}

func loginHost(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return parsed.Host
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

// findDefaultBrowser 返回系统默认浏览器的可执行文件路径。
// 通过注册表 http UserChoice 的 ProgId 解析 shell\open\command 得到。
func findDefaultBrowser() (string, bool) {
	key, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\Shell\Associations\UrlAssociations\http\UserChoice`,
		registry.READ)
	if err != nil {
		return "", false
	}
	progID, _, err := key.GetStringValue("ProgId")
	key.Close()
	if err != nil || progID == "" {
		return "", false
	}
	// HKCR 为合并视图，部分机器读取不可靠；分别尝试 HKLM 与 HKCU 的 Classes。
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		openKey, err := registry.OpenKey(root, `SOFTWARE\Classes\`+progID+`\shell\open\command`, registry.READ)
		if err != nil {
			continue
		}
		command, _, err := openKey.GetStringValue("")
		openKey.Close()
		if err != nil || command == "" {
			continue
		}
		path := parseCommandPath(command)
		if path == "" {
			continue
		}
		if info, statErr := os.Stat(path); statErr == nil && !info.IsDir() {
			return path, true
		}
	}
	return "", false
}

// parseCommandPath 从 `"C:\...\browser.exe" "%1"` 这类命令串中提取可执行文件路径。
func parseCommandPath(command string) string {
	command = strings.TrimSpace(command)
	if strings.HasPrefix(command, `"`) {
		if end := strings.Index(command[1:], `"`); end > 0 {
			return command[1 : 1+end]
		}
	}
	if idx := strings.IndexAny(command, " "); idx > 0 {
		return command[:idx]
	}
	return command
}

func findBrowserExecutable() (string, error) {
	// 固定候选：兼容 ProgramFiles(x86) 环境变量取值与实际安装目录不一致的情况
	// （部分机器该变量缺少空格，导致拼出的路径不存在）。
	fixed := []string{
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	}
	browsers := []string{}
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
		if root == "" {
			continue
		}
		browsers = append(browsers,
			filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"),
		)
	}
	candidates := append(fixed, browsers...)

	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	// 兜底：Application 目录下存在版本子目录（如 154.0.4258.53），
	// 版本号随更新变化，直接扫描其内部的 msedge.exe / chrome.exe。
	for _, dir := range candidates {
		appDir := filepath.Dir(dir)
		entries, err := os.ReadDir(appDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			child := filepath.Join(appDir, entry.Name(), filepath.Base(dir))
			if info, err := os.Stat(child); err == nil && !info.IsDir() {
				return child, nil
			}
		}
	}
	return "", errors.New(i18n.T("未找到可用的浏览器，请先安装 Edge 或 Chrome"))
}
