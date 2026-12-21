package service

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseAtomRelease(t *testing.T) {
	raw := `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <updated>2026-12-18T14:18:53Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.5.0"/>
    <title>v1.5.0</title>
    <content type="html">&lt;h2&gt;[1.5.0]&lt;/h2&gt;
&lt;h3&gt;新增&lt;/h3&gt;
&lt;ul&gt;
&lt;li&gt;支持 &lt;code&gt;[ USB ]&lt;/code&gt; 与 &amp;quot;引号&amp;quot;&lt;/li&gt;
&lt;/ul&gt;
&lt;p&gt;&lt;strong&gt;Full Changelog&lt;/strong&gt;&lt;/p&gt;</content>
  </entry>
</feed>`
	rel, err := parseAtomRelease([]byte(raw))
	if err != nil {
		t.Fatalf("parseAtomRelease failed: %v", err)
	}
	if rel.TagName != "v1.5.0" {
		t.Fatalf("unexpected tag %q", rel.TagName)
	}
	if rel.HTMLURL != "https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.5.0" {
		t.Fatalf("unexpected url %q", rel.HTMLURL)
	}
	if rel.PublishedAt.IsZero() || rel.PublishedAt.Year() != 2026 {
		t.Fatalf("unexpected published time %v", rel.PublishedAt)
	}
	if len(rel.Assets) != 2 {
		t.Fatalf("expected 2 synthesized assets, got %d", len(rel.Assets))
	}
	if !strings.HasSuffix(rel.Assets[0].Name, "-win-x64.exe") && !strings.HasSuffix(rel.Assets[0].Name, "-"+rel.TagName) {
		if !strings.Contains(rel.Assets[0].Name, "ZhiAi-Assistant-1.5.0-") {
			t.Fatalf("unexpected asset name %q", rel.Assets[0].Name)
		}
	}
	if !strings.Contains(rel.Assets[0].BrowserDownloadURL, "/releases/download/v1.5.0/") {
		t.Fatalf("unexpected download url %q", rel.Assets[0].BrowserDownloadURL)
	}
	if !strings.Contains(rel.Body, "## [1.5.0]") {
		t.Fatalf("missing heading in notes: %q", rel.Body)
	}
	if !strings.Contains(rel.Body, "- 支持 [ USB ]") {
		t.Fatalf("missing list item in notes: %q", rel.Body)
	}
	if strings.Contains(rel.Body, "<") {
		t.Fatalf("notes still contain html tags: %q", rel.Body)
	}
	if strings.Contains(rel.Body, "\n\n\n") {
		t.Fatalf("notes contain excessive blank lines: %q", rel.Body)
	}
}

func TestRateLimitWait(t *testing.T) {
	resp := &http.Response{Header: http.Header{}}
	resp.Header.Set("X-RateLimit-Remaining", "0")
	resp.Header.Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(2*time.Minute).Unix(), 10))
	wait, ok := rateLimitWait(resp)
	if !ok {
		t.Fatal("expected rate limit to be detected")
	}
	if wait < 90*time.Second || wait > 130*time.Second {
		t.Fatalf("unexpected wait %v", wait)
	}

	retry := &http.Response{Header: http.Header{}}
	retry.Header.Set("Retry-After", "45")
	wait, ok = rateLimitWait(retry)
	if !ok || wait != 45*time.Second {
		t.Fatalf("unexpected retry-after wait %v, ok=%v", wait, ok)
	}

	if _, ok := rateLimitWait(&http.Response{Header: http.Header{}}); ok {
		t.Fatal("expected no rate limit without headers")
	}
}
