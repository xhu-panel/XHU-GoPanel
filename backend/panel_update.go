package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	panelUpdateRepo       = "xhu-panel/XHU-GoPanel"
	panelUpdateReleaseAPI = "https://api.github.com/repos/" + panelUpdateRepo + "/releases/latest"
	panelUpdateEngine     = "/usr/local/bin/xhu-update"
	panelUpdateStatusFile = "/opt/panel-go/data/update_status.json"
	panelUpdateLogFile    = "/var/log/xhu-panel-update.log"
	panelUpdateBackupDir  = "/opt/panel-go/backups"
	panelUpdateBackupRe   = `^panel-update-backup-[0-9]{8}_[0-9]{6}\.tar\.gz$`
)

var panelUpdateVersionRe = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+$`)
var panelUpdateBackupNameRe = regexp.MustCompile(panelUpdateBackupRe)

type panelReleaseInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	PublishedAt    string `json:"publishedAt"`
	ReleaseNotes   string `json:"releaseNotes"`
	ReleaseURL     string `json:"releaseUrl"`
	AssetsReady    bool   `json:"assetsReady"`
	EngineReady    bool   `json:"engineReady"`
	Error          string `json:"error"`
}

type panelUpdateStatus struct {
	Running      bool     `json:"running"`
	Step         string   `json:"step"`
	Progress     int      `json:"progress"`
	FromVersion  string   `json:"fromVersion"`
	ToVersion    string   `json:"toVersion"`
	Success      bool     `json:"success"`
	Error        string   `json:"error"`
	Backup       string   `json:"backup"`
	StartedAt    int64    `json:"startedAt"`
	FinishedAt   int64    `json:"finishedAt"`
	Logs         []string `json:"logs"`
	EngineReady  bool     `json:"engineReady"`
	Backups      []string `json:"backups"`
}

// parseSemver 解析 vX.Y.Z，忽略预发布后缀，仅用于比较主次修订号
func parseSemver(v string) (int, int, int, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 3 {
		return 0, 0, 0, false
	}
	nums := make([]int, 3)
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return 0, 0, 0, false
		}
		nums[i] = n
	}
	return nums[0], nums[1], nums[2], true
}

// compareVersions 返回 1 表示 a 新于 b，-1 表示 a 旧于 b，0 表示相等
func compareVersions(a, b string) int {
	a1, a2, a3, okA := parseSemver(a)
	b1, b2, b3, okB := parseSemver(b)
	if !okA || !okB {
		return strings.Compare(a, b)
	}
	if a1 != b1 {
		if a1 > b1 {
			return 1
		}
		return -1
	}
	if a2 != b2 {
		if a2 > b2 {
			return 1
		}
		return -1
	}
	if a3 != b3 {
		if a3 > b3 {
			return 1
		}
		return -1
	}
	return 0
}

func panelUpdateAPIBase() string {
	if v := strings.TrimSpace(os.Getenv("PANEL_UPDATE_API")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return panelUpdateReleaseAPI
}

func fetchPanelRelease() (panelReleaseInfo, error) {
	info := panelReleaseInfo{
		CurrentVersion: panelVersion,
		EngineReady:    updateEngineReady(),
	}
	client := &http.Client{Timeout: 12 * time.Second}
	req, err := http.NewRequest(http.MethodGet, panelUpdateAPIBase(), nil)
	if err != nil {
		return info, err
	}
	req.Header.Set("User-Agent", "XHU-GoPanel-Updater/"+panelVersion)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return info, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return info, fmt.Errorf("GitHub Release 查询失败 (HTTP %d)", resp.StatusCode)
	}
	var rel struct {
		TagName     string `json:"tag_name"`
		PublishedAt string `json:"published_at"`
		HTMLURL     string `json:"html_url"`
		Body        string `json:"body"`
		Assets      []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return info, err
	}
	info.LatestVersion = rel.TagName
	info.PublishedAt = rel.PublishedAt
	info.ReleaseURL = rel.HTMLURL
	info.ReleaseNotes = strings.TrimSpace(rel.Body)
	if len([]rune(info.ReleaseNotes)) > 1200 {
		info.ReleaseNotes = string([]rune(info.ReleaseNotes)[:1200]) + "..."
	}
	hasBin, hasUI := false, false
	for _, a := range rel.Assets {
		if a.Name == "panel-go-linux-amd64" {
			hasBin = true
		}
		if a.Name == "dist.tar.gz" {
			hasUI = true
		}
	}
	info.AssetsReady = hasBin && hasUI
	info.HasUpdate = compareVersions(rel.TagName, panelVersion) > 0
	return info, nil
}

func updateEngineReady() bool {
	st, err := os.Stat(panelUpdateEngine)
	return err == nil && !st.IsDir() && st.Mode()&0111 != 0
}

func listUpdateBackups() []string {
	items := []string{}
	entries, err := os.ReadDir(panelUpdateBackupDir)
	if err != nil {
		return items
	}
	for _, e := range entries {
		if !e.IsDir() && panelUpdateBackupNameRe.MatchString(e.Name()) {
			items = append(items, e.Name())
		}
	}
	return items
}

func loadUpdateStatus() panelUpdateStatus {
	st := panelUpdateStatus{
		EngineReady: updateEngineReady(),
		Backups:     listUpdateBackups(),
		Logs:        []string{},
	}
	b, err := os.ReadFile(panelUpdateStatusFile)
	if err == nil {
		var saved panelUpdateStatus
		if json.Unmarshal(b, &saved) == nil {
			st.Running = saved.Running
			st.Step = saved.Step
			st.Progress = saved.Progress
			st.FromVersion = saved.FromVersion
			st.ToVersion = saved.ToVersion
			st.Success = saved.Success
			st.Error = saved.Error
			st.Backup = saved.Backup
			st.StartedAt = saved.StartedAt
			st.FinishedAt = saved.FinishedAt
		}
	}
	if b, err := os.ReadFile(panelUpdateLogFile); err == nil {
		lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
		if len(lines) > 80 {
			lines = lines[len(lines)-80:]
		}
		for _, line := range lines {
			if strings.TrimSpace(line) != "" {
				st.Logs = append(st.Logs, line)
			}
		}
	}
	return st
}

func startPanelUpdate(target string) error {
	if !updateEngineReady() {
		return fmt.Errorf("更新执行器未就绪，请先运行一次引导更新：wget -qO- https://raw.githubusercontent.com/%s/main/scripts/update.sh | sudo bash", panelUpdateRepo)
	}
	st := loadUpdateStatus()
	if st.Running {
		return fmt.Errorf("已有更新任务正在执行，请等待完成")
	}
	args := []string{}
	if target != "" {
		if !panelUpdateVersionRe.MatchString(strings.TrimSpace(target)) {
			return fmt.Errorf("版本号格式无效，应为 vX.Y.Z，例如 v1.4.0")
		}
		args = append(args, strings.TrimSpace(target))
	}
	cmd := exec.Command(panelUpdateEngine, args...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Env = append(os.Environ(), "PANEL_UPDATE_DETACH=1")
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动更新执行器失败: %w", err)
	}
	_ = cmd.Process.Release()
	return nil
}

func startPanelRollback(backup string) error {
	if !updateEngineReady() {
		return fmt.Errorf("更新执行器未就绪，无法执行回滚")
	}
	st := loadUpdateStatus()
	if st.Running {
		return fmt.Errorf("已有更新任务正在执行，请等待完成")
	}
	if backup != "" && !panelUpdateBackupNameRe.MatchString(backup) {
		return fmt.Errorf("备份文件名无效")
	}
	if backup != "" {
		if _, err := os.Stat(filepath.Join(panelUpdateBackupDir, backup)); err != nil {
			return fmt.Errorf("回滚备份不存在: %s", backup)
		}
	}
	args := []string{"--rollback"}
	if backup != "" {
		args = append(args, backup)
	}
	cmd := exec.Command(panelUpdateEngine, args...)
	cmd.Env = append(os.Environ(), "PANEL_UPDATE_DETACH=1")
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动回滚失败: %w", err)
	}
	_ = cmd.Process.Release()
	return nil
}

func handlePanelUpdate(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/api/settings")
	p = strings.Trim(p, "/")
	method := r.Method

	switch {
	case p == "update/check" && method == http.MethodGet:
		info, err := fetchPanelRelease()
		if err != nil {
			info.Error = err.Error()
		}
		ok(w, info)

	case p == "update/status" && method == http.MethodGet:
		ok(w, loadUpdateStatus())

	case p == "update" && method == http.MethodPost:
		var req struct {
			Version string `json:"version"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if err := startPanelUpdate(strings.TrimSpace(req.Version)); err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"started": true, "status": loadUpdateStatus()})

	case p == "update/rollback" && method == http.MethodPost:
		var req struct {
			Backup string `json:"backup"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if err := startPanelRollback(strings.TrimSpace(req.Backup)); err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"rollbackStarted": true, "status": loadUpdateStatus()})

	default:
		fail(w, "接口不存在: "+method+" /api/settings"+p)
	}
}
