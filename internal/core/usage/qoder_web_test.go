package usage

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type qoderFakeDoer func(*http.Request) (*http.Response, error)

func (f qoderFakeDoer) Do(req *http.Request) (*http.Response, error) { return f(req) }

func qoderTestResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
}

func TestQoderBrowserLoginURL(t *testing.T) {
	url := loginURLs["qoder"]
	if !strings.HasPrefix(url, "https://qoder.cn/users/sign-in") {
		t.Fatalf("qoder login URL = %q, want qoder.cn/users/sign-in", url)
	}
	spec, ok := loginCookieSpecs["qoder"]
	if !ok || !spec.cookieOnly {
		t.Fatalf("qoder cookie spec = %+v, want cookieOnly", spec)
	}
}

func TestQoderWebQuotaParsing(t *testing.T) {
	var root map[string]any
	raw := `{
		"total_quota": {"quota_summary": {"limit_value": 3000, "used_value": 1200, "remaining_value": 1800, "usage_percentage": 40, "unit": "credits"}},
		"plan_quota": {"quota_summary": {"limit_value": 2000, "used_value": 800, "remaining_value": 1200, "usage_percentage": 40, "unit": "credits"}},
		"resource_package_quota": {"quota_summary": {"limit_value": 1000, "used_value": 0, "remaining_value": 1000, "usage_percentage": 0, "unit": "credits"}}
	}`
	if err := json.Unmarshal([]byte(raw), &root); err != nil {
		t.Fatal(err)
	}
	total, used, remaining, unit, _, _, packs, ok := qoderWebQuota(root)
	if !ok {
		t.Fatal("qoderWebQuota not ok")
	}
	if total != 2000 || used != 800 || remaining != 1200 || unit != "credits" {
		t.Fatalf("got total=%v used=%v remaining=%v unit=%q", total, used, remaining, unit)
	}
	if len(packs) != 2 || packs[0].Name != "订阅额度" || packs[1].Name != "加量包" {
		t.Fatalf("packs = %+v", packs)
	}
}

func TestQoderWebZeroQuota(t *testing.T) {
	for _, raw := range []string{
		`{"plan_quota":{"quota_summary":{"limit_value":0,"used_value":0,"remaining_value":0,"usage_percentage":0,"unit":"credits"}}}`,
		`{"plan_quota":{},"resource_package_quota":null}`,
		`{}`,
	} {
		var root map[string]any
		if err := json.Unmarshal([]byte(raw), &root); err != nil {
			t.Fatal(err)
		}
		total, used, remaining, _, _, _, _, ok := qoderWebQuota(root)
		if !ok || total != 0 || used != 0 || remaining != 0 {
			t.Fatalf("%s: ok=%v total=%v used=%v remaining=%v", raw, ok, total, used, remaining)
		}
	}
	var errRoot map[string]any
	if err := json.Unmarshal([]byte(`{"errorCode":"Unauthorized"}`), &errRoot); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, _, _, _, ok := qoderWebQuota(errRoot); ok {
		t.Fatal("error payload should not be treated as zero quota")
	}
}

func TestQoderWebPlanAndAccount(t *testing.T) {
	var planRoot map[string]any
	if err := json.Unmarshal([]byte(`{"plan_tier":"PLAN_TIER_PRO","next_refresh_date":1798761600000}`), &planRoot); err != nil {
		t.Fatal(err)
	}
	if name := qoderWebPlanName(planRoot); name != "Pro" {
		t.Fatalf("plan = %q, want Pro", name)
	}
	if reset := qoderWebReset(planRoot); !strings.HasPrefix(reset, "2027-") {
		t.Fatalf("reset = %q, want 2027-...", reset)
	}
	var meRoot map[string]any
	if err := json.Unmarshal([]byte(`{"data":{"nickname":"小明","name":"cc01de","email":"a@b.com"}}`), &meRoot); err != nil {
		t.Fatal(err)
	}
	if account := qoderWebAccount(meRoot); account != "a@b.com" {
		t.Fatalf("account = %q, want email", account)
	}
	var placeholderRoot map[string]any
	if err := json.Unmarshal([]byte(`{"next_refresh_date":253402271999000}`), &placeholderRoot); err != nil {
		t.Fatal(err)
	}
	if reset := qoderWebReset(placeholderRoot); reset != "" {
		t.Fatalf("placeholder reset = %q, want empty", reset)
	}
}

func TestQoderFetchWebWithCookie(t *testing.T) {
	cookie := "qoder_session=secret-session; qoder_csrf_token=csrf123"
	var sawCSRF, sawCookie bool
	doer := qoderFakeDoer(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Cookie") == cookie {
			sawCookie = true
		}
		if req.Header.Get("X-CSRF-TOKEN") == "csrf123" {
			sawCSRF = true
		}
		switch req.URL.String() {
		case qoderWebUsageURL:
			return qoderTestResponse(`{"plan_quota":{"quota_summary":{"limit_value":2000,"used_value":800,"remaining_value":1200,"unit":"credits"}}}`), nil
		case qoderWebPlanURL:
			return qoderTestResponse(`{"plan_tier":"PLAN_TIER_PRO","next_refresh_date":1798761600000}`), nil
		case qoderWebMeURL:
			return qoderTestResponse(`{"nickname":"小明"}`), nil
		}
		t.Fatalf("unexpected URL %s", req.URL)
		return nil, nil
	})
	provider := newQoderProvider(doer)
	snapshot, err := provider.Fetch(context.Background(), Auth{Cookie: cookie, Source: SourceBrowser})
	if err != nil {
		t.Fatal(err)
	}
	if !sawCookie || !sawCSRF {
		t.Fatalf("cookie=%v csrf=%v", sawCookie, sawCSRF)
	}
	if snapshot.Total != 2000 || snapshot.Used != 800 || snapshot.Remaining != 1200 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if snapshot.Plan != "Pro" || snapshot.AccountRaw != "小明" {
		t.Fatalf("plan/account = %q / %q", snapshot.Plan, snapshot.AccountRaw)
	}
	if snapshot.ResetAt == "" || snapshot.Unit != "credits" {
		t.Fatalf("reset/unit = %q / %q", snapshot.ResetAt, snapshot.Unit)
	}
}

func TestQoderFetchWebWithDomain(t *testing.T) {
	cookie := "qoder_session=secret-com; qoder_csrf_token=csrf456"
	doer := qoderFakeDoer(func(req *http.Request) (*http.Response, error) {
		if !strings.HasPrefix(req.URL.String(), "https://qoder.com.cn/") {
			t.Fatalf("unexpected URL %s", req.URL)
		}
		if req.Header.Get("X-CSRF-TOKEN") != "csrf456" || req.Header.Get("Origin") != "https://qoder.com.cn" {
			t.Fatalf("csrf/origin = %q / %q", req.Header.Get("X-CSRF-TOKEN"), req.Header.Get("Origin"))
		}
		switch req.URL.Path {
		case qoderWebUsagePath:
			return qoderTestResponse(`{"data":{"plan_quota":{"quota_summary":{"limit_value":1000,"used_value":400,"remaining_value":600,"unit":"credits"}}}}`), nil
		case qoderWebPlanPath, qoderWebMePath:
			return qoderTestResponse(`{}`), nil
		}
		t.Fatalf("unexpected path %s", req.URL.Path)
		return nil, nil
	})
	provider := newQoderProvider(doer)
	snapshot, err := provider.Fetch(context.Background(), Auth{Cookie: cookie, Domain: "qoder.com.cn", Source: SourceBrowser})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Total != 1000 || snapshot.Used != 400 || snapshot.Remaining != 600 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
}

func TestQoderFetchWebZeroQuota(t *testing.T) {
	cookie := "qoder_session=secret; qoder_csrf_token=csrf789"
	doer := qoderFakeDoer(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case qoderWebUsagePath:
			return qoderTestResponse(`{"plan_quota":{},"total_quota":{"quota_summary":{"limit_value":0,"used_value":0,"remaining_value":0,"unit":"credits"}}}`), nil
		case qoderWebPlanPath:
			return qoderTestResponse(`{"plan_tier":"PLAN_TIER_FREE"}`), nil
		case qoderWebMePath:
			return qoderTestResponse(`{"email":"benlo@example.com"}`), nil
		}
		t.Fatalf("unexpected path %s", req.URL.Path)
		return nil, nil
	})
	provider := newQoderProvider(doer)
	snapshot, err := provider.Fetch(context.Background(), Auth{Cookie: cookie, Source: SourceBrowser})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Total != 0 || snapshot.Used != 0 || snapshot.Remaining != 0 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if snapshot.AccountRaw != "benlo@example.com" || snapshot.Plan != "Free" {
		t.Fatalf("account/plan = %q / %q", snapshot.AccountRaw, snapshot.Plan)
	}
	if snapshot.Unit != "credits" {
		t.Fatalf("unit = %q", snapshot.Unit)
	}
}

func TestQoderFetchWebUnauthorized(t *testing.T) {
	doer := qoderFakeDoer(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(`{"errorCode":"Unauthorized"}`))}, nil
	})
	provider := newQoderProvider(doer)
	_, err := provider.Fetch(context.Background(), Auth{Cookie: "qoder_session=expired"})
	if err == nil || !strings.Contains(err.Error(), "重新登录") {
		t.Fatalf("err = %v, want re-login error", err)
	}
}
