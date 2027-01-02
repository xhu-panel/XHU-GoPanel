package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseSemver(t *testing.T) {
	cases := []struct {
		in  string
		maj int
		min int
		pat int
		ok  bool
	}{
		{"v1.4.0", 1, 4, 0, true},
		{"1.3.1", 1, 3, 1, true},
		{"v2.0.0-rc1", 2, 0, 0, true},
		{"v1.4", 0, 0, 0, false},
		{"latest", 0, 0, 0, false},
	}
	for _, c := range cases {
		a, b, d, ok := parseSemver(c.in)
		if ok != c.ok || a != c.maj || b != c.min || d != c.pat {
			t.Errorf("parseSemver(%q) = (%d,%d,%d,%v), want (%d,%d,%d,%v)", c.in, a, b, d, ok, c.maj, c.min, c.pat, c.ok)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	if compareVersions("v1.4.0", "v1.3.1") != 1 {
		t.Fatal("v1.4.0 should be newer than v1.3.1")
	}
	if compareVersions("v1.3.1", "v1.4.0") != -1 {
		t.Fatal("v1.3.1 should be older than v1.4.0")
	}
	if compareVersions("v1.4.0", "1.4.0") != 0 {
		t.Fatal("v1.4.0 and 1.4.0 should be equal")
	}
	if compareVersions("v2.0.0", "v10.0.0") != -1 {
		t.Fatal("numeric comparison required")
	}
}

func TestFetchPanelRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"tag_name":     "v1.5.0",
			"published_at": "2027-01-02T10:00:00Z",
			"html_url":     "https://github.com/xhu-panel/XHU-GoPanel/releases/tag/v1.5.0",
			"body":         "测试更新说明",
			"assets": []map[string]string{
				{"name": "panel-go-linux-amd64"},
				{"name": "dist.tar.gz"},
			},
		})
	}))
	defer srv.Close()
	t.Setenv("PANEL_UPDATE_API", srv.URL)
	info, err := fetchPanelRelease()
	if err != nil {
		t.Fatalf("fetchPanelRelease: %v", err)
	}
	if info.LatestVersion != "v1.5.0" || !info.AssetsReady || !info.HasUpdate {
		t.Fatalf("unexpected release info: %+v", info)
	}
	if info.CurrentVersion != panelVersion {
		t.Fatalf("unexpected current version: %s", info.CurrentVersion)
	}
}

func TestStartPanelUpdateRejectsBadVersion(t *testing.T) {
	for _, v := range []string{"../evil", "v1.4.0;rm -rf /", "abc"} {
		if err := startPanelUpdate(v); err == nil {
			t.Errorf("startPanelUpdate(%q) should reject invalid version", v)
		}
	}
}
