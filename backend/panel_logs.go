package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	panelLogDataFile   = "/opt/panel-go/data/oplog.json"
	panelLogPolicyFile = "/opt/panel-go/data/oplog_policy.json"
	panelLogRunFile    = "/opt/panel-go/data/panel.log"
	panelAppLogDir     = "/opt/panel-go/data/app_logs"
	opLogExportToken   = "panel-op-log-export"
)

type OpLogEntry struct {
	ID        int64  `json:"id"`
	CreatedAt int64  `json:"createdAt"`
	Source    string `json:"source"` // operation | api | mcp
	Action    string `json:"action"`
	Detail    string `json:"detail"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Status    int    `json:"status"`
	Success   bool   `json:"success"`
	IP        string `json:"ip"`
	RemoteGeo string `json:"remoteGeo,omitempty"`
	ClientID  string `json:"clientId,omitempty"`
}

type OpLogPolicy struct {
	KeepDays int `json:"keepDays"`
}

type OpLogStore struct {
	mu         sync.Mutex
	entries    []OpLogEntry
	nextID     int64
	policy     OpLogPolicy
	dataFile   string
	policyFile string
}

func NewOpLogStore(dataFile, policyFile string) (*OpLogStore, error) {
	s := &OpLogStore{
		entries:    []OpLogEntry{},
		dataFile:   dataFile,
		policyFile: policyFile,
	}
	_ = os.MkdirAll(filepath.Dir(dataFile), 0755)
	if b, err := os.ReadFile(dataFile); err == nil && len(bytes.TrimSpace(b)) > 0 {
		_ = json.Unmarshal(b, &s.entries)
	}
	if s.entries == nil {
		s.entries = []OpLogEntry{}
	}
	for _, e := range s.entries {
		if e.ID > s.nextID {
			s.nextID = e.ID
		}
	}
	if b, err := os.ReadFile(policyFile); err == nil {
		_ = json.Unmarshal(b, &s.policy)
	}
	if s.policy.KeepDays < 0 {
		s.policy.KeepDays = 0
	}
	s.applyRetentionLocked()
	return s, nil
}

func (s *OpLogStore) saveLocked() {
	b, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return
	}
	tmp := s.dataFile + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err == nil {
		_ = os.Rename(tmp, s.dataFile)
	}
}

func (s *OpLogStore) applyRetentionLocked() {
	cutoff := int64(0)
	if s.policy.KeepDays > 0 {
		cutoff = time.Now().AddDate(0, 0, -s.policy.KeepDays).UnixMilli()
	}
	out := make([]OpLogEntry, 0, len(s.entries))
	for _, e := range s.entries {
		if cutoff == 0 || e.CreatedAt >= cutoff {
			out = append(out, e)
		}
	}
	if len(out) > 10000 {
		out = out[len(out)-10000:]
	}
	s.entries = out
}

func (s *OpLogStore) Add(e OpLogEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	e.ID = s.nextID
	if e.CreatedAt == 0 {
		e.CreatedAt = time.Now().UnixMilli()
	}
	s.entries = append(s.entries, e)
	s.applyRetentionLocked()
	s.saveLocked()
}

func (s *OpLogStore) List(source string, page, pageSize int) ([]OpLogEntry, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := make([]OpLogEntry, 0, len(s.entries))
	for i := len(s.entries) - 1; i >= 0; i-- {
		e := s.entries[i]
		if source == "" || source == "all" || e.Source == source {
			filtered = append(filtered, e)
		}
	}
	total := len(filtered)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	if start >= total {
		return []OpLogEntry{}, total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return filtered[start:end], total
}

func (s *OpLogStore) Overview() map[string]interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	operation := make([]OpLogEntry, 0, 200)
	api := make([]OpLogEntry, 0, 200)
	for i := len(s.entries) - 1; i >= 0 && (len(operation) < 200 || len(api) < 200); i-- {
		e := s.entries[i]
		switch e.Source {
		case "operation":
			if len(operation) < 200 {
				operation = append(operation, e)
			}
		case "api", "mcp":
			if len(api) < 200 {
				api = append(api, e)
			}
		}
	}
	return map[string]interface{}{
		"operation": operation,
		"api":       api,
		"policy":    s.policy,
	}
}

func (s *OpLogStore) GetPolicy() OpLogPolicy {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.policy
}

func (s *OpLogStore) SetPolicy(keepDays int) OpLogPolicy {
	if keepDays < 0 {
		keepDays = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.policy = OpLogPolicy{KeepDays: keepDays}
	b, _ := json.MarshalIndent(s.policy, "", "  ")
	_ = os.WriteFile(s.policyFile, b, 0644)
	s.applyRetentionLocked()
	s.saveLocked()
	return s.policy
}

func (s *OpLogStore) Clear(scope string, before int64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := make([]OpLogEntry, 0, len(s.entries))
	removed := 0
	for _, e := range s.entries {
		hitScope := scope == "" || scope == "all" ||
			(scope == "operation" && e.Source == "operation") ||
			(scope == "api" && (e.Source == "api" || e.Source == "mcp")) ||
			(scope == "mcp" && e.Source == "mcp") ||
			(scope == "login" && e.Source == "operation")
		if hitScope && (before == 0 || e.CreatedAt < before) {
			removed++
			continue
		}
		kept = append(kept, e)
	}
	s.entries = kept
	s.saveLocked()
	return removed
}

func (s *OpLogStore) ExportCSV(scope string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"ID", "时间", "来源", "模块", "操作", "详情", "方法", "路径", "IP", "结果"})
	for i := len(s.entries) - 1; i >= 0; i-- {
		e := s.entries[i]
		if scope != "" && scope != "all" && e.Source != scope {
			continue
		}
		status := "失败"
		if e.Success {
			status = "成功"
		}
		_ = w.Write([]string{
			strconv.FormatInt(e.ID, 10),
			time.UnixMilli(e.CreatedAt).Format("2006-01-02 15:04:05"),
			e.Source,
			strings.Split(e.Action, ".")[0],
			e.Action,
			e.Detail,
			e.Method,
			e.Path,
			e.IP,
			status,
		})
	}
	w.Flush()
	// UTF-8 BOM，Excel 打开中文不乱码
	return append([]byte{0xEF, 0xBB, 0xBF}, buf.Bytes()...)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	if s.body.Len() < 4096 {
		_, _ = s.body.Write(b)
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hj.Hijack()
}

func clientIP(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); v != "" {
		return strings.TrimSpace(strings.Split(v, ",")[0])
	}
	if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); v != "" {
		return v
	}
	host := r.RemoteAddr
	if idx := strings.LastIndex(host, ":"); idx > 0 && !strings.Contains(host, "]") {
		return host[:idx]
	}
	return host
}

func opActionFor(method, path string) (source, action, detail string) {
	source = "operation"
	switch {
	case method == http.MethodPost && path == "login":
		return "operation", "auth.login", "登录面板"
	case method == http.MethodPost && path == "logout":
		return "operation", "auth.logout", "退出登录"
	case strings.HasPrefix(path, "firewall"):
		if method == http.MethodGet {
			return "operation", "firewall.view", ""
		}
		switch {
		case strings.HasSuffix(path, "/rollback"):
			return "operation", "firewall.rollback", "回滚防火墙规则"
		case strings.Contains(path, "block-ip"):
			return "operation", "firewall.block_ip", "封禁/放行 IP"
		case strings.HasSuffix(path, "/apply"):
			return "operation", "firewall.apply", "应用防火墙规则"
		case method == http.MethodPost:
			return "operation", "firewall.create", "新增防火墙规则"
		case method == http.MethodPut:
			return "operation", "firewall.update", "修改防火墙规则"
		case method == http.MethodDelete:
			return "operation", "firewall.delete", "删除防火墙规则"
		}
		return "operation", "firewall.op", "防火墙操作"
	case strings.HasPrefix(path, "security"):
		if method == http.MethodGet {
			return "operation", "security.view", ""
		}
		switch {
		case strings.Contains(path, "block-ip"):
			return "operation", "security.block_ip", "安全封禁 IP"
		case strings.Contains(path, "rollback"):
			return "operation", "security.rollback", "回滚 SSH 配置"
		case strings.Contains(path, "harden"):
			return "operation", "security.harden", "SSH 安全加固"
		case strings.Contains(path, "ssh-config"):
			return "operation", "security.ssh_config", "修改 SSH 配置"
		case strings.Contains(path, "ssh-pubkey"):
			if method == http.MethodDelete {
				return "operation", "security.pubkey_delete", "删除 root 公钥"
			}
			return "operation", "security.pubkey_add", "录入 root 公钥"
		}
		return "operation", "security.op", "安全设置操作"
	case strings.HasPrefix(path, "docker"):
		if method == http.MethodGet {
			return "operation", "docker.view", ""
		}
		switch {
		case strings.Contains(path, "/install"):
			return "operation", "docker.install", "安装 Docker"
		case strings.Contains(path, "/pull"):
			return "operation", "docker.pull", "拉取镜像"
		case strings.Contains(path, "/logs"):
			return "operation", "docker.logs", "查看容器日志"
		case strings.Contains(path, "/terminal"):
			return "operation", "docker.terminal", "连接容器终端"
		case method == http.MethodDelete:
			return "operation", "docker.delete", "删除 Docker 资源"
		case method == http.MethodPost:
			return "operation", "docker.create", "创建或操作 Docker 资源"
		}
		return "operation", "docker.op", "Docker 操作"
	case path == "logs" || strings.HasPrefix(path, "logs/"):
		if method == http.MethodPost && (strings.Contains(path, "clear") || strings.Contains(path, "policy")) {
			if strings.Contains(path, "clear") {
				return "operation", "oplog.clear", "清空日志"
			}
			return "operation", "oplog.policy", "修改日志保留策略"
		}
		return "operation", "oplog.view", ""
	}
	if strings.HasPrefix(path, "sites/") || path == "sites" {
		switch {
		case method == http.MethodPost && path == "sites":
			return "operation", "site.create", "创建网站"
		case method == http.MethodPost && path == "sites/batch-create":
			return "operation", "site.batch_create", "批量建站"
		case method == http.MethodPost && path == "sites/batch":
			return "operation", "site.batch", "批量操作网站"
		case method == http.MethodPut && strings.HasPrefix(path, "sites/"):
			return "operation", "site.settings", "修改网站设置"
		case method == http.MethodDelete && strings.HasPrefix(path, "sites/"):
			return "operation", "site.delete", "删除网站"
		case strings.HasSuffix(path, "/toggle"):
			return "operation", "site.action", "启停网站"
		case strings.HasSuffix(path, "/config"):
			return "operation", "site.config", "修改站点配置"
		case strings.Contains(path, "/ssl") || strings.Contains(path, "/cert"):
			return "operation", "site.ssl", "修改 HTTPS 设置"
		case strings.Contains(path, "/nginx"):
			return "operation", "site.nginx", "查看/修改 Nginx 配置"
		case strings.Contains(path, "/restart"):
			return "operation", "site.restart", "重启站点"
		case strings.Contains(path, "/backups") || strings.Contains(path, "/restore"):
			return "operation", "site.backup", "备份/恢复网站"
		default:
			return "operation", "site.op", "网站操作"
		}
	}
	if strings.HasPrefix(path, "files") {
		switch method {
		case http.MethodDelete:
			return "operation", "file.delete", "删除文件"
		case http.MethodPost:
			if strings.Contains(path, "transfer") {
				return "operation", "file.mv", "移动/复制文件"
			}
			if strings.Contains(path, "rename") {
				return "operation", "file.rename", "重命名文件"
			}
			if strings.Contains(path, "compress") || strings.Contains(path, "extract") {
				return "operation", "file.zip", "压缩/解压文件"
			}
			if strings.Contains(path, "upload") {
				return "operation", "file.upload", "上传文件"
			}
			return "operation", "file.create", "创建文件/目录"
		case http.MethodPut:
			return "operation", "file.write", "写入文件/修改权限"
		}
		return "operation", "file.view", ""
	}
	if strings.HasPrefix(path, "databases") || strings.HasPrefix(path, "dbengines") {
		if method == http.MethodGet {
			return "operation", "database.view", ""
		}
		return "operation", "database.op", "数据库操作"
	}
	if strings.HasPrefix(path, "apps/") {
		if method == http.MethodGet {
			return "operation", "app.view", ""
		}
		return "operation", "app.install", "应用安装/卸载/服务操作"
	}
	if strings.HasPrefix(path, "cron") {
		switch {
		case strings.HasSuffix(path, "/run"):
			return "operation", "cron.run", "手动执行计划任务"
		case strings.HasSuffix(path, "/toggle"):
			return "operation", "cron.toggle", "启停计划任务"
		case strings.Contains(path, "logs"):
			return "operation", "cron.clear_logs", "清空任务日志"
		case method == http.MethodPost:
			return "operation", "cron.create", "创建计划任务"
		case method == http.MethodPut:
			return "operation", "cron.update", "修改计划任务"
		case method == http.MethodDelete:
			return "operation", "cron.delete", "删除计划任务"
		default:
			return "operation", "cron.op", "计划任务操作"
		}
	}
	if method == http.MethodGet {
		return "operation", "panel.view", ""
	}
	module := strings.Split(path, "/")[0]
	if module == "" {
		module = "panel"
	}
	return "operation", module + ".op", module + " 操作"
}

func (s *OpLogStore) Record(r *http.Request, status int, respBody []byte) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	if p == "system/live" || p == "health" || p == "logs/export" || p == "logs/export-token" ||
		strings.HasPrefix(p, "logs/") || p == "logs" {
		return
	}
	source, action, detail := opActionFor(r.Method, p)
	isExternal := false
	if v := strings.ToLower(r.Header.Get("X-Panel-Source")); v == "api" || v == "mcp" {
		source, isExternal = v, true
	}
	if r.Header.Get("X-API-Token") != "" {
		source, isExternal = "api", true
	}
	if r.Header.Get("X-MCP-Token") != "" {
		source, isExternal = "mcp", true
	}
	// 面板自身的只读轮询不记入操作日志；外部开放 API / MCP 的 GET 调用仍记录
	if !isExternal && (r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions) {
		return
	}
	success := status > 0 && status < 400
	if status == http.StatusOK && len(respBody) > 0 {
		var parsed struct {
			Code int `json:"code"`
		}
		if json.Unmarshal(respBody, &parsed) == nil && parsed.Code != 0 {
			success = false
		}
	}
	if detail == "" {
		detail = r.Method + " /api/" + p
	}
	s.Add(OpLogEntry{
		CreatedAt: time.Now().UnixMilli(),
		Source:    source,
		Action:    action,
		Detail:    detail,
		Method:    r.Method,
		Path:      "/api/" + p,
		Status:    status,
		Success:   success,
		IP:        clientIP(r),
		ClientID:  r.Header.Get("X-Client-ID"),
	})
}

func tailLines(data []byte, max int) []string {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return []string{}
	}
	if len(lines) > max {
		lines = lines[len(lines)-max:]
	}
	return lines
}

type SystemLogLine struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	IP      string `json:"ip"`
	Message string `json:"message"`
}

func readSystemLogLines(limit int) ([]SystemLogLine, int) {
	if limit < 1 {
		limit = 200
	}
	b, err := os.ReadFile(panelLogRunFile)
	if err != nil {
		return []SystemLogLine{}, 0
	}
	raw := tailLines(b, 10000)
	out := make([]SystemLogLine, 0, limit)
	for _, line := range raw {
		level := "INFO"
		upper := strings.ToUpper(line)
		switch {
		case strings.Contains(upper, "ERROR") || strings.Contains(upper, "FATAL"):
			level = "ERROR"
		case strings.Contains(upper, "WARN"):
			level = "WARN"
		case strings.Contains(upper, "DEBUG"):
			level = "DEBUG"
		}
		timeStr := ""
		msg := line
		if len(line) >= 19 && line[4] == '/' && line[7] == '/' && line[13] == ' ' {
			timeStr = line[:19]
			msg = strings.TrimSpace(line[20:])
		}
		ip := ""
		if idx := strings.Index(msg, "ip="); idx >= 0 {
			tail := msg[idx+3:]
			if sp := strings.IndexByte(tail, ' '); sp > 0 {
				ip = tail[:sp]
			} else {
				ip = tail
			}
		}
		out = append(out, SystemLogLine{Time: timeStr, Level: level, IP: ip, Message: msg})
	}
	count := len(out)
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, count
}

func listAppLogs() []string {
	_ = os.MkdirAll(panelAppLogDir, 0755)
	names := []string{}
	entries, err := os.ReadDir(panelAppLogDir)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".log") {
				names = append(names, strings.TrimSuffix(e.Name(), ".log"))
			}
		}
	}
	sort.Strings(names)
	return names
}

func appendAppLog(key, message string) {
	if key == "" {
		return
	}
	_ = os.MkdirAll(panelAppLogDir, 0755)
	line := fmt.Sprintf("%s %s\n", time.Now().Format("2006-01-02 15:04:05"), message)
	f, err := os.OpenFile(filepath.Join(panelAppLogDir, key+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
}

func readAppLog(key string, limit int) string {
	if strings.ContainsAny(key, "/\\") {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(panelAppLogDir, key+".log"))
	if err != nil {
		return ""
	}
	return strings.Join(tailLines(b, limit), "\n")
}

func handleLogs(w http.ResponseWriter, r *http.Request, store *OpLogStore) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	method := r.Method
	q := r.URL.Query()

	switch {
	case p == "logs" && method == http.MethodGet:
		ok(w, store.Overview())
	case p == "logs/overview" && method == http.MethodGet:
		ok(w, store.Overview())
	case p == "logs/oplog" && method == http.MethodGet:
		page, _ := strconv.Atoi(q.Get("page"))
		pageSize, _ := strconv.Atoi(q.Get("page_size"))
		list, total := store.List(q.Get("source"), page, pageSize)
		ok(w, map[string]interface{}{"list": list, "total": total})
	case p == "logs/policy" && method == http.MethodGet:
		ok(w, store.GetPolicy())
	case p == "logs/policy" && method == http.MethodPost:
		var payload struct {
			KeepDays int `json:"keepDays"`
		}
		if err := decodeJSONBody(r, &payload); err != nil {
			fail(w, "参数错误")
			return
		}
		ok(w, store.SetPolicy(payload.KeepDays))
	case p == "logs/clear" && method == http.MethodPost:
		var payload struct {
			Scope  string `json:"scope"`
			Before int64  `json:"before"`
		}
		_ = decodeJSONBody(r, &payload)
		ok(w, store.Clear(payload.Scope, payload.Before))
	case p == "logs/export-token" && method == http.MethodPost:
		ok(w, map[string]string{"token": opLogExportToken})
	case p == "logs/export" && method == http.MethodGet:
		if q.Get("token") != opLogExportToken {
			fail(w, "导出令牌无效")
			return
		}
		data := store.ExportCSV(q.Get("source"))
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=panel-logs.csv")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	case p == "logs/system" && method == http.MethodGet:
		lines, _ := strconv.Atoi(q.Get("lines"))
		list, count := readSystemLogLines(lines)
		ok(w, map[string]interface{}{"lines": list, "count": count})
	case p == "logs/system/clear" && method == http.MethodPost:
		_ = os.WriteFile(panelLogRunFile, []byte{}, 0644)
		ok(w, true)
	case p == "logs/install-list" && method == http.MethodGet:
		ok(w, listAppLogs())
	case p == "logs/app" && method == http.MethodGet:
		lines, _ := strconv.Atoi(q.Get("lines"))
		if lines < 1 {
			lines = 200
		}
		key := q.Get("key")
		ok(w, map[string]interface{}{"key": key, "log": readAppLog(key, lines)})
	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}
