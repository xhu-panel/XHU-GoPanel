package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed apps_catalog.json
var appsCatalogRaw []byte

type AppCatalogItem struct {
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	Category       string   `json:"category"`
	Description    string   `json:"description"`
	Icon           string   `json:"icon"`
	Remarks        string   `json:"remarks"`
	Service        string   `json:"service"`
	VersionCmd     string   `json:"version_cmd"`
	Color          string   `json:"color"`
	SelectVersion  bool     `json:"select_version,omitempty"`
	Versions       []string `json:"versions,omitempty"`
	VersionDefault string   `json:"version_default,omitempty"`
	SubCategory    string   `json:"sub_category,omitempty"`
	Installer      string   `json:"installer,omitempty"`
}

type AppItem struct {
	AppCatalogItem
	Status             string `json:"status"`
	Version            string `json:"version"`
	Error              string `json:"error"`
	ServiceName        string `json:"service_name"`
	Source             string `json:"source"`
	Running            bool   `json:"running"`
	InstallerSupported bool   `json:"installer_supported"`
}

type AppCategory struct {
	Key           string        `json:"key"`
	Label         string        `json:"label"`
	Icon          string        `json:"icon"`
	Desc          string        `json:"desc"`
	SubCategories []AppCategory `json:"sub_categories,omitempty"`
}

type AppTask struct {
	ID         int64  `json:"id"`
	Key        string `json:"key"`
	Name       string `json:"name"`
	Action     string `json:"action"`
	Version    string `json:"version,omitempty"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	CreatedAt  int64  `json:"created_at"`
	StartedAt  int64  `json:"started_at,omitempty"`
	FinishedAt int64  `json:"finished_at,omitempty"`
}

type AppStore struct {
	mu       sync.Mutex
	catalog  []AppCatalogItem
	catByKey map[string]AppCatalogItem
	tasks    []AppTask
	taskFile string
}

func NewAppStore(dataFile string) (*AppStore, error) {
	var items []AppCatalogItem
	if err := json.Unmarshal(appsCatalogRaw, &items); err != nil {
		return nil, err
	}
	s := &AppStore{
		catalog:  items,
		catByKey: map[string]AppCatalogItem{},
		taskFile: dataFile,
		tasks:    []AppTask{},
	}
	for _, it := range items {
		s.catByKey[it.Key] = it
	}
	if b, err := os.ReadFile(dataFile); err == nil {
		_ = json.Unmarshal(b, &s.tasks)
	}
	if s.tasks == nil {
		s.tasks = []AppTask{}
	}
	return s, nil
}

func (s *AppStore) saveTasks() {
	b, err := json.MarshalIndent(s.tasks, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(s.taskFile, b, 0644)
}

func appCategories() []AppCategory {
	return []AppCategory{
		{Key: "server", Label: "服务器软件", Icon: "Cpu", Desc: "Nginx、Apache 等 Web 服务器"},
		{Key: "database", Label: "数据库", Icon: "Coin", Desc: "MySQL、PostgreSQL、MongoDB、Redis、Memcached 等"},
		{Key: "cache", Label: "缓存", Icon: "DataLine", Desc: "Redis、Memcached 等内存缓存"},
		{Key: "runtime", Label: "运行环境", Icon: "Files", Desc: "PHP、Node.js、Python、Go、Java 等", SubCategories: []AppCategory{
			{Key: "lang:java", Label: "Java", Icon: "Coffee"},
			{Key: "lang:python", Label: "Python", Icon: "TrendCharts"},
			{Key: "lang:php", Label: "PHP", Icon: "Files"},
			{Key: "lang:nodejs", Label: "Node.js", Icon: "VideoPlay"},
			{Key: "lang:golang", Label: "Go", Icon: "Cpu"},
		}},
		{Key: "tool", Label: "系统工具", Icon: "Box", Desc: "Docker、fail2ban 等系统级工具"},
	}
}

func appCategoryLabel(key string) string {
	for _, c := range appCategories() {
		if c.Key == key {
			return c.Label
		}
	}
	return key
}

func runShell(timeout time.Duration, cmd string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, "bash", "-lc", cmd)
	out, err := c.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

func detectVersionedApp(it AppCatalogItem) (string, bool) {
	k := it.Key
	switch {
	case strings.HasPrefix(k, "php") && len(k) == 5:
		ver := string(k[3]) + "." + string(k[4])
		cmd := "php" + ver + " -v 2>/dev/null || php -v 2>/dev/null"
		out, err := runShell(3*time.Second, cmd)
		if err == nil && strings.Contains(out, "PHP "+ver) {
			return firstLine(out), true
		}
		return "", false
	case strings.HasPrefix(k, "node") && len(k) >= 6:
		ver := k[4:]
		out, err := runShell(3*time.Second, "node -v 2>/dev/null")
		if err == nil && (strings.HasPrefix(out, "v"+ver+".") || strings.HasPrefix(out, "v"+ver)) {
			return firstLine(out), true
		}
		return "", false
	case strings.HasPrefix(k, "python") && len(k) >= 9:
		ver := string(k[6]) + "." + k[7:]
		out, err := runShell(3*time.Second, "python"+ver+" -V 2>&1 || python3 -V 2>&1")
		if err == nil && strings.Contains(out, "Python "+ver) {
			return firstLine(out), true
		}
		return "", false
	case strings.HasPrefix(k, "go1") && len(k) == 5:
		ver := "go" + k[2:]
		out, err := runShell(3*time.Second, "go version 2>/dev/null")
		if err == nil && strings.Contains(out, ver) {
			return firstLine(out), true
		}
		return "", false
	}
	return "", false
}

func detectService(key, service string) (string, bool) {
	if service == "" {
		return "", false
	}
	unit := service
	if strings.HasPrefix(key, "php") && len(key) == 5 {
		unit = "php" + key[3:4] + "." + key[4:5] + "-fpm"
	}
	out, err := runShell(2*time.Second, "systemctl is-active "+unit+" 2>/dev/null")
	if err == nil && strings.TrimSpace(out) == "active" {
		return unit, true
	}
	return unit, false
}

func (s *AppStore) detect(it AppCatalogItem) AppItem {
	item := AppItem{
		AppCatalogItem:     it,
		Status:             "not_installed",
		InstallerSupported: appInstallerAvailable(it) || it.Key == "docker",
	}
	version, ok := detectVersionedApp(it)
	if !ok {
		cmd := it.VersionCmd
		if cmd == "" {
			cmd = "command -v " + it.Service
		}
		if it.Key == "site-migrate" {
			cmd = ""
		}
		if cmd != "" {
			out, err := runShell(3*time.Second, cmd)
			if err == nil && out != "" && !strings.Contains(strings.ToLower(out), "command not found") {
				version, ok = firstLine(out), true
			}
		}
	}
	if ok {
		item.Status = "installed"
		item.Version = version
		item.Source = "system"
		svc, running := detectService(it.Key, it.Service)
		item.ServiceName = svc
		item.Running = running
	}
	return item
}

func (s *AppStore) List() []AppItem {
	out := make([]AppItem, 0, len(s.catalog))
	for _, it := range s.catalog {
		out = append(out, s.detect(it))
	}
	return out
}

func (s *AppStore) ServiceStatus(key string) (map[string]interface{}, error) {
	it, found := s.catByKey[key]
	if !found {
		return nil, fmt.Errorf("应用不存在")
	}
	item := s.detect(it)
	return map[string]interface{}{
		"key":       key,
		"name":      it.Name,
		"service":   item.ServiceName,
		"installed": item.Status == "installed",
		"running":   item.Running,
		"status":    map[bool]string{true: "running", false: "stopped"}[item.Running],
		"version":   item.Version,
	}, nil
}

func (s *AppStore) Tasks() []AppTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tasks
}

func (s *AppStore) AddTask(key, action, version, clientIP string) (AppTask, error) {
	it, found := s.catByKey[key]
	if !found {
		return AppTask{}, fmt.Errorf("应用不存在")
	}
	if !appInstallerAvailable(it) {
		return AppTask{}, fmt.Errorf("%s 暂不支持一键安装，请使用系统包管理器手动安装", it.Name)
	}
	s.mu.Lock()
	for _, old := range s.tasks {
		if old.Key == key && old.Status == "running" {
			s.mu.Unlock()
			return AppTask{}, fmt.Errorf("%s 有任务正在执行，请稍候", it.Name)
		}
	}
	now := time.Now().UnixMilli()
	t := AppTask{
		ID:        now,
		Key:       key,
		Name:      it.Name,
		Action:    action,
		Version:   version,
		Status:    "running",
		Message:   "任务已提交，正在执行…",
		CreatedAt: now,
		StartedAt: now,
	}
	s.tasks = append([]AppTask{t}, s.tasks...)
	if len(s.tasks) > 100 {
		s.tasks = s.tasks[:100]
	}
	s.saveTasks()
	s.mu.Unlock()
	appendAppLog(key, fmt.Sprintf("[%s] %s %s: %s", action, it.Name, version, t.Message))
	go runAppInstaller(s, t, clientIP)
	return t, nil
}

var appKeyRe = regexp.MustCompile(`^[a-z0-9-]+$`)

func handleAppAction(w http.ResponseWriter, r *http.Request, store *AppStore, action string) {
	var body struct {
		Key     string `json:"key"`
		Action  string `json:"action"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !appKeyRe.MatchString(body.Key) {
		fail(w, "参数错误")
		return
	}
	routeAction := action
	if body.Action != "" {
		action = body.Action
	}
	if routeAction == "service" {
		action = "service"
		if body.Action != "" {
			body.Version = body.Action
		}
	}
	if body.Key == "docker" {
		if action == "install" {
			t, err := installDocker(store, authClientIP(r))
			if err != nil {
				fail(w, err.Error())
				return
			}
			ok(w, t)
			return
		}
		fail(w, "Docker 请在「Docker」页面管理")
		return
	}
	t, err := store.AddTask(body.Key, action, body.Version, authClientIP(r))
	if err != nil {
		fail(w, err.Error())
		return
	}
	ok(w, t)
}

func handleApps(w http.ResponseWriter, r *http.Request, store *AppStore) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	method := r.Method
	q := r.URL.Query()

	switch {
	case p == "apps/categories" && method == http.MethodGet:
		ok(w, appCategories())
	case p == "apps/list" && method == http.MethodGet, p == "apps/refresh" && method == http.MethodPost:
		ok(w, store.List())
	case p == "apps/tasks" && method == http.MethodGet:
		ok(w, store.Tasks())
	case p == "apps/task-log" && method == http.MethodGet:
		key := q.Get("key")
		if !appKeyRe.MatchString(key) {
			fail(w, "参数错误")
			return
		}
		lines := 200
		if n, err := strconv.Atoi(q.Get("lines")); err == nil && n > 0 && n <= 1000 {
			lines = n
		}
		ok(w, map[string]interface{}{"key": key, "log": readAppLog(key, lines)})
	case p == "apps/service/status" && method == http.MethodGet:
		res, err := store.ServiceStatus(q.Get("key"))
		if err != nil {
			fail(w, err.Error())
		} else {
			ok(w, res)
		}
	case p == "apps/install" && method == http.MethodPost:
		handleAppAction(w, r, store, "install")
	case p == "apps/uninstall" && method == http.MethodPost:
		handleAppAction(w, r, store, "uninstall")
	case p == "apps/service" && method == http.MethodPost:
		handleAppAction(w, r, store, "service")
	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}
