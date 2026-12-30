package main

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPanelEntryServer(t *testing.T) {
	uiDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(uiDir, "index.html"), []byte("<html>INDEX</html>"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(uiDir, "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uiDir, "assets", "app.js"), []byte("console.log('ok')"), 0644); err != nil {
		t.Fatal(err)
	}

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "UPSTREAM:"+r.URL.Path)
	}))
	defer up.Close()

	ln, err := startPanelEntryServerWithUpstream("0", "a7Kp9Qm2", uiDir, up.URL)
	if err != nil || ln == nil {
		t.Fatalf("start entry server: %v", err)
	}
	defer ln.Close()

	_, port, _ := net.SplitHostPort(ln.Addr().String())
	base := "http://127.0.0.1:" + port
	client := &http.Client{
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	cases := []struct {
		path   string
		status int
		body   string
		loc    string
	}{
		{"/a7Kp9Qm2", 302, "", "/a7Kp9Qm2/"},
		{"/a7Kp9Qm2/", 200, "INDEX", ""},
		{"/a7Kp9Qm2/assets/app.js", 200, "console.log('ok')", ""},
		{"/a7Kp9Qm2/api/auth/status", 200, "UPSTREAM:/api/auth/status", ""},
		{"/a7Kp9Qm2/api/health", 200, "UPSTREAM:/api/health", ""},
		{"/", 404, "", ""},
		{"/other", 404, "", ""},
	}
	for _, c := range cases {
		resp, err := client.Get(base + c.path)
		if err != nil {
			t.Fatalf("GET %s: %v", c.path, err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != c.status {
			t.Errorf("GET %s: status %d, want %d", c.path, resp.StatusCode, c.status)
		}
		if c.body != "" && !strings.Contains(string(b), c.body) {
			t.Errorf("GET %s: body %q, want contains %q", c.path, string(b), c.body)
		}
		if c.loc != "" && resp.Header.Get("Location") != c.loc {
			t.Errorf("GET %s: Location %q, want %q", c.path, resp.Header.Get("Location"), c.loc)
		}
	}
}

func TestPanelEntryWebSocketUpgrade(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || r.URL.Path != "/api/ws" {
			http.Error(w, "bad upgrade request", http.StatusBadRequest)
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "no hijack", http.StatusInternalServerError)
			return
		}
		conn, rw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\nREADY\n")
		_ = rw.Flush()
		buf := make([]byte, 64)
		n, err := conn.Read(buf)
		if err != nil {
			return
		}
		_, _ = conn.Write([]byte("ECHO:" + string(buf[:n])))
	}))
	defer up.Close()

	ln, err := startPanelEntryServerWithUpstream("0", "a7Kp9Qm2", t.TempDir(), up.URL)
	if err != nil || ln == nil {
		t.Fatalf("start entry server: %v", err)
	}
	defer ln.Close()

	_, port, _ := net.SplitHostPort(ln.Addr().String())
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	_, err = io.WriteString(conn, "GET /a7Kp9Qm2/api/ws HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	status, err := br.ReadString('\n')
	if err != nil || !strings.Contains(status, "101") {
		t.Fatalf("upgrade status: %q err=%v", status, err)
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	ready, err := br.ReadString('\n')
	if err != nil || !strings.Contains(ready, "READY") {
		t.Fatalf("ready line: %q err=%v", ready, err)
	}
	_, _ = io.WriteString(conn, "PING")
	echo, err := br.ReadString('\n')
	if !strings.Contains(echo, "ECHO:PING") {
		t.Fatalf("echo line: %q err=%v", echo, err)
	}
}
