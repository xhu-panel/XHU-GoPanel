package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	panelEnvFile       = "/opt/panel-go/data/panel.env"
	sessionCookieName  = "panel_session"
	authSessionTTL     = 24 * time.Hour
	authMaxFailures    = 5
	authFailWindow     = time.Minute
	authPBKDF2Iter     = 100000
	authPBKDF2KeyLen   = 32
)

type authConfig struct {
	User          string
	Salt          []byte
	Hash          []byte
	PlainPassword string
}

type panelSession struct {
	User    string
	Expires int64
}

type loginFailure struct {
	Count   int
	ResetAt int64
}

var (
	authMu       sync.RWMutex
	currentAuth  *authConfig
	sessionMu    sync.Mutex
	sessions     = make(map[string]panelSession)
	failureMu    sync.Mutex
	loginFails   = make(map[string]*loginFailure)
)

func authEnabled() bool { return os.Getenv("PANEL_REQUIRE_AUTH") == "1" }

func loadAuthConfig() *authConfig {
	vals := map[string]string{}
	readEnvFile := func(path string) {
		b, err := os.ReadFile(path)
		if err != nil {
			return
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				vals[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
			}
		}
	}
	readEnvFile(panelEnvFile)
	// systemd EnvironmentFile 在进程启动时把旧凭据注入 os.Environ；
	// 在线改密重写 panel.env 后必须优先读文件，否则内存配置不会刷新。
	get := func(key string) string {
		if v := vals[key]; v != "" {
			return v
		}
		return os.Getenv(key)
	}

	cfg := &authConfig{User: get("PANEL_ADMIN_USER")}
	if cfg.User == "" {
		cfg.User = "admin"
	}
	if raw := get("PANEL_ADMIN_PASSWORD_HASH"); raw != "" {
		parts := strings.SplitN(raw, ":", 2)
		if len(parts) == 2 {
			salt, err1 := hex.DecodeString(parts[0])
			hash, err2 := hex.DecodeString(parts[1])
			if err1 == nil && err2 == nil && len(salt) >= 8 && len(hash) >= 16 {
				cfg.Salt = salt
				cfg.Hash = hash
			} else {
				log.Printf("auth: invalid PANEL_ADMIN_PASSWORD_HASH format")
			}
		} else {
			log.Printf("auth: invalid PANEL_ADMIN_PASSWORD_HASH format")
		}
	}
	if len(cfg.Hash) == 0 {
		cfg.PlainPassword = get("PANEL_ADMIN_PASSWORD")
	}
	if len(cfg.Hash) == 0 && cfg.PlainPassword == "" {
		log.Printf("auth: no admin credential configured; login will be denied (set %s)", panelEnvFile)
	}
	authMu.Lock()
	currentAuth = cfg
	authMu.Unlock()
	return cfg
}

func pbkdf2SHA256(password string, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, []byte(password))
	hashLen := prf.Size()
	numBlocks := (keyLen + hashLen - 1) / hashLen
	dk := make([]byte, 0, numBlocks*hashLen)
	var counter [4]byte
	for block := 1; block <= numBlocks; block++ {
		counter[0] = byte(block >> 24)
		counter[1] = byte(block >> 16)
		counter[2] = byte(block >> 8)
		counter[3] = byte(block)
		prf.Reset()
		_, _ = prf.Write(salt)
		_, _ = prf.Write(counter[:])
		u := prf.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			prf.Reset()
			_, _ = prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func (c *authConfig) verify(user, password string) bool {
	if c == nil || user != c.User {
		return false
	}
	if len(c.Hash) > 0 {
		got := pbkdf2SHA256(password, c.Salt, authPBKDF2Iter, len(c.Hash))
		return subtle.ConstantTimeCompare(got, c.Hash) == 1
	}
	if c.PlainPassword != "" {
		return subtle.ConstantTimeCompare([]byte(password), []byte(c.PlainPassword)) == 1
	}
	return false
}

func authClientIP(r *http.Request) string {
	if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
		return ip
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func authRateAllowed(ip string) bool {
	now := time.Now().UnixMilli()
	failureMu.Lock()
	defer failureMu.Unlock()
	f, ok := loginFails[ip]
	if !ok || now > f.ResetAt {
		loginFails[ip] = &loginFailure{Count: 0, ResetAt: now + authFailWindow.Milliseconds()}
		return true
	}
	return f.Count < authMaxFailures
}

func authRateFail(ip string) {
	now := time.Now().UnixMilli()
	failureMu.Lock()
	defer failureMu.Unlock()
	f, ok := loginFails[ip]
	if !ok || now > f.ResetAt {
		loginFails[ip] = &loginFailure{Count: 1, ResetAt: now + authFailWindow.Milliseconds()}
		return
	}
	f.Count++
}

func authRateReset(ip string) {
	failureMu.Lock()
	defer failureMu.Unlock()
	delete(loginFails, ip)
}

func authIssueSession(w http.ResponseWriter, user string) string {
	tok := newToken()
	sessionMu.Lock()
	sessions[tok] = panelSession{User: user, Expires: time.Now().Add(authSessionTTL).UnixMilli()}
	sessionMu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(authSessionTTL.Seconds()),
	})
	return tok
}

func authSessionValid(tok string) bool {
	if tok == "" {
		return false
	}
	sessionMu.Lock()
	defer sessionMu.Unlock()
	s, ok := sessions[tok]
	if !ok {
		return false
	}
	if time.Now().UnixMilli() > s.Expires {
		delete(sessions, tok)
		return false
	}
	return true
}

func authCheckRequest(r *http.Request) (string, bool) {
	tok := ""
	if c, err := r.Cookie(sessionCookieName); err == nil {
		tok = c.Value
	}
	if tok == "" {
		tok = r.Header.Get("Authorization")
	}
	if !authSessionValid(tok) {
		return "", false
	}
	sessionMu.Lock()
	user := sessions[tok].User
	sessionMu.Unlock()
	return user, true
}

func authInvalidateRequest(w http.ResponseWriter, r *http.Request) {
	tok := ""
	if c, err := r.Cookie(sessionCookieName); err == nil {
		tok = c.Value
	}
	if tok == "" {
		tok = r.Header.Get("Authorization")
	}
	if tok != "" {
		sessionMu.Lock()
		delete(sessions, tok)
		sessionMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func handleAuth(w http.ResponseWriter, r *http.Request, p string) {
	switch {
	case p == "login" && r.Method == http.MethodPost:
		ip := authClientIP(r)
		if !authRateAllowed(ip) {
			writeJSON(w, 429, "登录尝试过于频繁，请 1 分钟后再试", nil)
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, "请求参数无效", nil)
			return
		}
		authMu.RLock()
		cfg := currentAuth
		authMu.RUnlock()
		if cfg == nil {
			cfg = loadAuthConfig()
		}
		if cfg == nil || !cfg.verify(req.Username, req.Password) {
			authRateFail(ip)
			log.Printf("auth: failed login for %q from %s", req.Username, ip)
			writeJSON(w, 401, "用户名或密码错误", nil)
			return
		}
		authRateReset(ip)
		tok := authIssueSession(w, cfg.User)
		writeJSON(w, 0, "ok", map[string]interface{}{
			"token":     tok,
			"username":  cfg.User,
			"expiresAt": time.Now().Add(authSessionTTL).UnixMilli(),
		})
	case p == "logout" && r.Method == http.MethodPost:
		authInvalidateRequest(w, r)
		ok(w, true)
	case p == "auth/status" && r.Method == http.MethodGet:
		user, authed := authCheckRequest(r)
		ok(w, map[string]interface{}{
			"requireAuth":   authEnabled(),
			"authenticated": authed,
			"username":      user,
		})
	default:
		fail(w, "接口不存在: "+r.Method+" /api/"+p)
	}
}

func authStatusLine() string {
	authMu.RLock()
	cfg := currentAuth
	authMu.RUnlock()
	if cfg != nil && len(cfg.Hash) > 0 {
		return "admin credential: PBKDF2 hash (" + strconv.Itoa(authPBKDF2Iter) + " iter)"
	}
	return "admin credential: env/plain"
}
