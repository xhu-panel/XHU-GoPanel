package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	panelSettingsFile = "/opt/panel-go/data/settings.json"
	panelBackupDir    = "/opt/panel-go/backups"
	panelVersion      = "v1.4.0"
)

var (
	backupNameRe   = regexp.MustCompile(`^panel-backup-[0-9]{8}_[0-9]{6}\.tar\.gz$`)
	settingsMu     sync.Mutex
)

type panelSettings struct {
	PanelName    string `json:"panelName"`
	Theme        string `json:"theme"`
	AutoBackup   string `json:"autoBackup"`
	BackupKeep   int    `json:"backupKeep"`
	LastBackupAt int64  `json:"lastBackupAt"`
}

func defaultPanelSettings() panelSettings {
	return panelSettings{
		PanelName:  "熙弧面板",
		Theme:      "dark",
		AutoBackup: "off",
		BackupKeep: 7,
	}
}

func loadPanelSettings() panelSettings {
	s := defaultPanelSettings()
	b, err := os.ReadFile(panelSettingsFile)
	if err == nil && len(strings.TrimSpace(string(b))) > 0 {
		var saved panelSettings
		if json.Unmarshal(b, &saved) == nil {
			if strings.TrimSpace(saved.PanelName) != "" {
				s.PanelName = saved.PanelName
			}
			if saved.Theme == "dark" || saved.Theme == "light" {
				s.Theme = saved.Theme
			}
			if saved.AutoBackup == "off" || saved.AutoBackup == "daily" || saved.AutoBackup == "weekly" {
				s.AutoBackup = saved.AutoBackup
			}
			if saved.BackupKeep >= 1 && saved.BackupKeep <= 30 {
				s.BackupKeep = saved.BackupKeep
			}
			if saved.LastBackupAt > 0 {
				s.LastBackupAt = saved.LastBackupAt
			}
		}
	}
	return s
}

func savePanelSettings(s panelSettings) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	_ = os.MkdirAll(filepath.Dir(panelSettingsFile), 0755)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := panelSettingsFile + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, panelSettingsFile)
}

type panelBackupItem struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"createdAt"`
}

func listPanelBackups() []panelBackupItem {
	items := []panelBackupItem{}
	entries, err := os.ReadDir(panelBackupDir)
	if err != nil {
		return items
	}
	for _, e := range entries {
		if e.IsDir() || !backupNameRe.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		stamp := strings.TrimSuffix(strings.TrimPrefix(e.Name(), "panel-backup-"), ".tar.gz")
		t, err := time.ParseInLocation("20060102_150405", stamp, time.Local)
		created := info.ModTime().UnixMilli()
		if err == nil {
			created = t.UnixMilli()
		}
		items = append(items, panelBackupItem{Name: e.Name(), Size: info.Size(), CreatedAt: created})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	return items
}

func createPanelBackup() (string, error) {
	if err := os.MkdirAll(panelBackupDir, 0700); err != nil {
		return "", err
	}
	name := "panel-backup-" + time.Now().Format("20060102_150405") + ".tar.gz"
	dest := filepath.Join(panelBackupDir, name)
	cmd := exec.Command("tar", "-czf", dest, "-C", "/opt/panel-go",
		"--exclude=./backups", "--exclude=./data/app_logs", "--exclude=./data/panel.log", "data")
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(dest)
		return "", fmt.Errorf("打包失败: %s", strings.TrimSpace(string(out)))
	}
	s := loadPanelSettings()
	s.LastBackupAt = time.Now().UnixMilli()
	_ = savePanelSettings(s)
	trimPanelBackups(s.BackupKeep)
	return name, nil
}

func trimPanelBackups(keep int) {
	if keep < 1 {
		return
	}
	items := listPanelBackups()
	for i := keep; i < len(items); i++ {
		_ = os.Remove(filepath.Join(panelBackupDir, items[i].Name))
	}
}

func verifyBackupArchive(path string) error {
	cmd := exec.Command("tar", "-tzf", path)
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("备份文件损坏或格式无效")
	}
	for _, line := range strings.Split(string(out), "\n") {
		p := strings.TrimSpace(line)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "/") || strings.Contains(p, "..") || !strings.HasPrefix(p, "data/") {
			return fmt.Errorf("备份归档包含越界路径: %s", p)
		}
	}
	return nil
}

func serviceActive(name string) string {
	out, err := exec.Command("systemctl", "is-active", name).Output()
	if err != nil {
		return "inactive"
	}
	return strings.TrimSpace(string(out))
}

func systemUptimeSeconds() int64 {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	parts := strings.Fields(string(b))
	if len(parts) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(parts[0], 64)
	return int64(v)
}

func currentAuthSessionToken(r *http.Request) string {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	return r.Header.Get("Authorization")
}

func invalidateOtherSessions(keepToken string) int {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	n := 0
	for tok := range sessions {
		if tok == keepToken || keepToken == "" {
			continue
		}
		delete(sessions, tok)
		n++
	}
	return n
}

func handleSettings(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/api/settings")
	p = strings.Trim(p, "/")
	method := r.Method

	if strings.HasPrefix(p, "update") {
		handlePanelUpdate(w, r)
		return
	}

	switch {
	case p == "" && method == http.MethodGet:
		s := loadPanelSettings()
		authMu.RLock()
		cfg := currentAuth
		authMu.RUnlock()
		credMode := "env/plain"
		if cfg != nil && len(cfg.Hash) > 0 {
			credMode = "PBKDF2-SHA256"
		}
		adminUser := ""
		if cfg != nil {
			adminUser = cfg.User
		}
		sessionMu.Lock()
		online := len(sessions)
		sessionMu.Unlock()
		host, _ := os.Hostname()
		ok(w, map[string]interface{}{
			"panelName":      s.PanelName,
			"theme":          s.Theme,
			"autoBackup":     s.AutoBackup,
			"backupKeep":     s.BackupKeep,
			"lastBackupAt":   s.LastBackupAt,
			"adminUser":      adminUser,
			"authEnabled":    authEnabled(),
			"credentialMode": credMode,
			"sessionTTLHours": int(authSessionTTL.Hours()),
			"onlineSessions": online,
			"httpPort":       os.Getenv("PANEL_PORT"),
			"panelEntry":     os.Getenv("PANEL_ENTRY"),
			"backendAddr":    "127.0.0.1:8777",
			"serviceStatus":  serviceActive("panel-go"),
			"nginxStatus":    serviceActive("nginx"),
			"dataDir":        "/opt/panel-go/data",
			"backupDir":      panelBackupDir,
			"backupCount":    len(listPanelBackups()),
			"version":        panelVersion,
			"updateEngineReady": updateEngineReady(),
			"goVersion":      runtime.Version(),
			"hostname":       host,
			"uptimeSeconds":  systemUptimeSeconds(),
		})

	case p == "" && method == http.MethodPut:
		var req struct {
			PanelName  *string `json:"panelName"`
			Theme      *string `json:"theme"`
			AutoBackup *string `json:"autoBackup"`
			BackupKeep *int    `json:"backupKeep"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, "请求参数无效")
			return
		}
		s := loadPanelSettings()
		if req.PanelName != nil {
			name := strings.TrimSpace(*req.PanelName)
			if name == "" || len([]rune(name)) > 24 || strings.ContainsAny(name, "\r\n\x00") {
				fail(w, "面板名称需为 1-24 个字符且不能包含换行")
				return
			}
			s.PanelName = name
		}
		if req.Theme != nil {
			if *req.Theme == "dark" || *req.Theme == "light" {
				s.Theme = *req.Theme
			} else {
				fail(w, "主题仅支持 dark 或 light")
				return
			}
		}
		if req.AutoBackup != nil {
			if *req.AutoBackup == "off" || *req.AutoBackup == "daily" || *req.AutoBackup == "weekly" {
				s.AutoBackup = *req.AutoBackup
			} else {
				fail(w, "自动备份策略仅支持 off / daily / weekly")
				return
			}
		}
		if req.BackupKeep != nil {
			if *req.BackupKeep < 1 || *req.BackupKeep > 30 {
				fail(w, "备份保留份数需在 1-30 之间")
				return
			}
			s.BackupKeep = *req.BackupKeep
		}
		if err := savePanelSettings(s); err != nil {
			fail(w, "保存设置失败: "+err.Error())
			return
		}
		trimPanelBackups(s.BackupKeep)
		ok(w, s)

	case p == "password" && method == http.MethodPost:
		var req struct {
			OldPassword string `json:"oldPassword"`
			NewPassword string `json:"newPassword"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, "请求参数无效")
			return
		}
		authMu.RLock()
		cfg := currentAuth
		authMu.RUnlock()
		if cfg == nil {
			cfg = loadAuthConfig()
		}
		if cfg == nil || !cfg.verify(cfg.User, req.OldPassword) {
			fail(w, "当前密码不正确")
			return
		}
		if len(req.NewPassword) < 8 || len(req.NewPassword) > 72 {
			fail(w, "新密码长度需在 8-72 位之间")
			return
		}
		if req.NewPassword == req.OldPassword {
			fail(w, "新密码不能与当前密码相同")
			return
		}
		hasLetter, hasDigit := false, false
		for _, ch := range req.NewPassword {
			if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' {
				hasLetter = true
			} else if ch >= '0' && ch <= '9' {
				hasDigit = true
			}
		}
		if !hasLetter || !hasDigit {
			fail(w, "新密码需同时包含字母和数字")
			return
		}
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			fail(w, "生成盐值失败")
			return
		}
		hash := pbkdf2SHA256(req.NewPassword, salt, authPBKDF2Iter, authPBKDF2KeyLen)
		newLine := "PANEL_ADMIN_PASSWORD_HASH=" + hex.EncodeToString(salt) + ":" + hex.EncodeToString(hash)
		if err := updateEnvFile([]string{newLine}, []string{"PANEL_ADMIN_PASSWORD_HASH", "PANEL_ADMIN_PASSWORD"}); err != nil {
			fail(w, "写入管理员凭据失败: "+err.Error())
			return
		}
		loadAuthConfig()
		cleared := invalidateOtherSessions(currentAuthSessionToken(r))
		ok(w, map[string]interface{}{"updated": true, "sessionsCleared": cleared})

	case p == "sessions" && method == http.MethodPost:
		cleared := invalidateOtherSessions(currentAuthSessionToken(r))
		ok(w, map[string]interface{}{"sessionsCleared": cleared, "remaining": 1})

	case p == "backups" && method == http.MethodGet:
		ok(w, map[string]interface{}{"items": listPanelBackups(), "autoBackup": loadPanelSettings().AutoBackup, "backupKeep": loadPanelSettings().BackupKeep})

	case p == "backup" && method == http.MethodPost:
		name, err := createPanelBackup()
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"name": name, "items": listPanelBackups()})

	case p == "backup/restore" && method == http.MethodPost:
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !backupNameRe.MatchString(req.Name) {
			fail(w, "备份文件名无效")
			return
		}
		path := filepath.Join(panelBackupDir, req.Name)
		if _, err := os.Stat(path); err != nil {
			fail(w, "备份文件不存在")
			return
		}
		if err := verifyBackupArchive(path); err != nil {
			fail(w, err.Error())
			return
		}
		safety, err := createPanelBackup()
		if err != nil {
			fail(w, "恢复前自动备份失败，已中止恢复: "+err.Error())
			return
		}
		cmd := exec.Command("tar", "-xzf", path, "-C", "/opt/panel-go", "--exclude=data/panel.env")
		if out, err := cmd.CombinedOutput(); err != nil {
			fail(w, "解压恢复失败: "+strings.TrimSpace(string(out)))
			return
		}
		go func() {
			time.Sleep(1200 * time.Millisecond)
			_ = exec.Command("systemctl", "restart", "panel-go").Run()
		}()
		ok(w, map[string]interface{}{"restored": req.Name, "safetyBackup": safety, "restarting": true})

	case p == "backup/download" && method == http.MethodGet:
		name := r.URL.Query().Get("name")
		if !backupNameRe.MatchString(name) {
			fail(w, "备份文件名无效")
			return
		}
		path := filepath.Join(panelBackupDir, name)
		if _, err := os.Stat(path); err != nil {
			fail(w, "备份文件不存在")
			return
		}
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+name+"\"")
		http.ServeFile(w, r, path)

	case strings.HasPrefix(p, "backup/") && method == http.MethodDelete:
		name := strings.TrimPrefix(p, "backup/")
		if !backupNameRe.MatchString(name) {
			fail(w, "备份文件名无效")
			return
		}
		if err := os.Remove(filepath.Join(panelBackupDir, name)); err != nil {
			fail(w, "删除备份失败: "+err.Error())
			return
		}
		ok(w, map[string]interface{}{"removed": name, "items": listPanelBackups()})

	case p == "restart" && method == http.MethodPost:
		go func() {
			time.Sleep(800 * time.Millisecond)
			_ = exec.Command("systemctl", "restart", "panel-go").Run()
		}()
		ok(w, map[string]interface{}{"restarting": true})

	default:
		fail(w, "接口不存在: "+method+" /api/settings"+p)
	}
}

func updateEnvFile(setLines []string, removeKeys []string) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	existing, _ := os.ReadFile(panelEnvFile)
	remove := map[string]bool{}
	for _, k := range removeKeys {
		remove[k] = true
	}
	lines := []string{}
	for _, line := range strings.Split(string(existing), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			if trimmed != "" {
				lines = append(lines, line)
			}
			continue
		}
		parts := strings.SplitN(trimmed, "=", 2)
		if len(parts) == 2 && remove[strings.TrimSpace(parts[0])] {
			continue
		}
		lines = append(lines, line)
	}
	lines = append(lines, setLines...)
	tmp := panelEnvFile + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, panelEnvFile)
}

func startAutoBackup() {
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			s := loadPanelSettings()
			if s.AutoBackup == "off" {
				continue
			}
			interval := 24 * time.Hour
			if s.AutoBackup == "weekly" {
				interval = 7 * 24 * time.Hour
			}
			if s.LastBackupAt > 0 && time.Now().UnixMilli()-s.LastBackupAt < interval.Milliseconds() {
				continue
			}
			if _, err := createPanelBackup(); err != nil {
				fmt.Fprintf(os.Stderr, "auto backup failed: %v\n", err)
			}
		}
	}()
}
