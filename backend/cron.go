package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	cronJobsFile   = "/opt/panel-go/data/cron_jobs.json"
	cronRunsFile   = "/opt/panel-go/data/cron_runs.json"
	cronBackupDir  = "/opt/panel-go/data/cron/backups"
	cronMaxOutput  = 200 * 1024
	cronMaxRunsJob = 50
	cronMaxRunsAll = 300
	cronRunTimeout = 30 // 默认超时分钟
)

type CronJob struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Type         string `json:"type"`                 // shell | site_backup | db_backup | dir_backup | clean_files
	Cron         string `json:"cron"`
	Enabled      bool   `json:"enabled"`
	Timeout      int    `json:"timeout"`               // 分钟
	Script       string `json:"script,omitempty"`      // shell
	Target       string `json:"target,omitempty"`      // 站点 ID / 数据库名 / 目录
	Extra        string `json:"extra,omitempty"`       // 数据库引擎
	KeepDays     int    `json:"keep_days,omitempty"`   // 备份保留天数 / 清理多少天前文件
	RecordOutput bool   `json:"record_output"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
	LastRunAt    int64  `json:"last_run_at,omitempty"`
	LastStatus   string `json:"last_status,omitempty"`
	NextRunAt    int64  `json:"next_run_at,omitempty"`
}

type CronRun struct {
	ID         int64  `json:"id"`
	JobID      int64  `json:"job_id"`
	Name       string `json:"name"`
	Trigger    string `json:"trigger"` // auto | manual
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at"`
	DurationMs int64  `json:"duration_ms"`
	Status     string `json:"status"` // running | success | failed
	ExitCode   int    `json:"exit_code"`
	Output     string `json:"output,omitempty"`
}

type CronScheduler struct {
	mu        sync.Mutex
	jobs      []CronJob
	runs      []CronRun
	jobFile   string
	runFile   string
	nextID    int64
	nextRunID int64
	running   map[int64]bool
	store     *SiteStore
}

func NewCronScheduler(jobFile, runFile string, store *SiteStore) (*CronScheduler, error) {
	s := &CronScheduler{
		jobFile: jobFile, runFile: runFile,
		jobs: []CronJob{}, runs: []CronRun{}, running: map[int64]bool{}, store: store,
	}
	if b, err := os.ReadFile(jobFile); err == nil {
		_ = json.Unmarshal(b, &s.jobs)
	}
	if b, err := os.ReadFile(runFile); err == nil {
		_ = json.Unmarshal(b, &s.runs)
	}
	// 启动时将残留的 running 记录标记为中断
	for i := range s.runs {
		if s.runs[i].Status == "running" {
			s.runs[i].Status = "failed"
			s.runs[i].FinishedAt = s.runs[i].StartedAt
			s.runs[i].Output += "\n[面板重启，任务执行被中断]\n"
		}
	}
	for _, j := range s.jobs {
		if j.ID > s.nextID {
			s.nextID = j.ID
		}
		if next, err := nextCronRun(j.Cron, time.Now()); err == nil {
			j.NextRunAt = next.UnixMilli()
		}
	}
	for _, r := range s.runs {
		if r.ID > s.nextRunID {
			s.nextRunID = r.ID
		}
	}
	s.saveLocked()
	return s, nil
}

func (s *CronScheduler) saveLocked() {
	if b, err := json.MarshalIndent(s.jobs, "", "  "); err == nil {
		_ = os.WriteFile(s.jobFile, b, 0644)
	}
	if len(s.runs) > cronMaxRunsAll {
		s.runs = s.runs[len(s.runs)-cronMaxRunsAll:]
	}
	if b, err := json.MarshalIndent(s.runs, "", "  "); err == nil {
		_ = os.WriteFile(s.runFile, b, 0644)
	}
}

func (s *CronScheduler) Status() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.jobs)
}

func (s *CronScheduler) Summary() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	res := map[string]int{"total": len(s.jobs), "enabled": 0, "today": 0, "failed": 0, "running": len(s.running)}
	for _, j := range s.jobs {
		if j.Enabled {
			res["enabled"]++
		}
	}
	for _, r := range s.runs {
		if r.StartedAt >= todayStart {
			res["today"]++
		}
		if r.Status == "failed" {
			res["failed"]++
		}
	}
	return res
}

// Start 启动每分钟对齐的调度循环。
func (s *CronScheduler) Start() {
	go func() {
		last := int64(0)
		for {
			now := time.Now()
			minute := now.Unix() / 60
			if minute != last {
				last = minute
				s.tick(now.Truncate(time.Minute))
			}
			time.Sleep(500 * time.Millisecond)
		}
	}()
}

func (s *CronScheduler) tick(base time.Time) {
	s.mu.Lock()
	type due struct{ job CronJob }
	var list []due
	for _, j := range s.jobs {
		if !j.Enabled || s.running[j.ID] {
			continue
		}
		if next, err := nextCronRun(j.Cron, base); err == nil {
			j.NextRunAt = next.UnixMilli()
			if !next.After(base) {
				list = append(list, due{j})
			}
		}
	}
	if len(list) > 0 {
		s.saveLocked()
	}
	s.mu.Unlock()
	for _, d := range list {
		go s.execute(d.job, "auto")
	}
}

// ---------- Cron 表达式解析（5 段：分 时 日 月 周） ----------

type cronField struct {
	all  bool
	vals map[int]bool
}

func (f cronField) match(v int) bool {
	return f.all || f.vals[v]
}

func parseCronExpr(expr string) ([5]cronField, error) {
	var out [5]cronField
	parts := strings.Fields(expr)
	if len(parts) != 5 {
		return out, fmt.Errorf("Cron 表达式需要 5 段（分 时 日 月 周）")
	}
	bounds := [5][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}
	for i, part := range parts {
		f := cronField{vals: map[int]bool{}}
		if part == "*" {
			f.all = true
			out[i] = f
			continue
		}
		step := 1
		body := part
		if strings.Contains(part, "/") {
			segs := strings.SplitN(part, "/", 2)
			body = segs[0]
			n, err := strconv.Atoi(segs[1])
			if err != nil || n < 1 || n > bounds[i][1] {
				return out, fmt.Errorf("第 %d 段步长无效：%s", i+1, part)
			}
			step = n
		}
		lo, hi := bounds[i][0], bounds[i][1]
		if body != "*" {
			if strings.Contains(body, "-") {
				segs := strings.SplitN(body, "-", 2)
				a, err1 := strconv.Atoi(segs[0])
				b, err2 := strconv.Atoi(segs[1])
				if err1 != nil || err2 != nil || a < lo || b > hi || a > b {
					return out, fmt.Errorf("第 %d 段范围无效：%s", i+1, part)
				}
				lo, hi = a, b
			} else {
				start := lo
				if body != "" {
					v, err := strconv.Atoi(body)
					if err != nil || v < lo || v > hi {
						return out, fmt.Errorf("第 %d 段取值无效：%s", i+1, part)
					}
					start = v
				}
				lo, hi = start, start
			}
		}
		for v := lo; v <= hi; v += step {
			val := v
			if i == 4 && val == 7 {
				val = 0
			}
			f.vals[val] = true
		}
		out[i] = f
	}
	return out, nil
}

func cronMatch(f [5]cronField, t time.Time) bool {
	if !f[0].match(t.Minute()) || !f[1].match(t.Hour()) || !f[3].match(int(t.Month())) {
		return false
	}
	dom, dow := f[2].match(t.Day()), f[4].match(int(t.Weekday()))
	if !f[2].all && !f[4].all {
		return dom || dow
	}
	return dom && dow
}

func nextCronRun(expr string, from time.Time) (time.Time, error) {
	f, err := parseCronExpr(expr)
	if err != nil {
		return time.Time{}, err
	}
	t := from.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(1, 0, 0)
	for !t.After(limit) {
		if cronMatch(f, t) {
			return t, nil
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}, fmt.Errorf("未来一年内没有匹配的执行时间")
}

func cronHuman(expr string) string {
	f, err := parseCronExpr(expr)
	if err != nil {
		return expr
	}
	p := strings.Fields(expr)
	if f[0].all && f[1].all && f[2].all && f[3].all && f[4].all {
		return "每分钟"
	}
	if strings.HasPrefix(p[0], "*/") && f[1].all && f[2].all && f[3].all && f[4].all {
		return "每隔 " + strings.TrimPrefix(p[0], "*/") + " 分钟"
	}
	if f[2].all && f[3].all && f[4].all && !f[1].all && strings.HasPrefix(p[1], "*/") {
		return "每隔 " + strings.TrimPrefix(p[1], "*/") + " 小时"
	}
	if !f[0].all && len(f[0].vals) == 1 && f[1].all && f[2].all && f[3].all && f[4].all {
		for m := range f[0].vals {
			return fmt.Sprintf("每小时 %02d 分", m)
		}
	}
	if f[2].all && f[3].all && f[4].all && !f[1].all && !strings.Contains(p[1], "*") && !strings.Contains(p[1], ",") {
		return "每天 " + p[1] + ":" + p[0]
	}
	return fmt.Sprintf("分[%s] 时[%s] 日[%s] 月[%s] 周[%s]", p[0], p[1], p[2], p[3], p[4])
}

// ---------- 执行 ----------

type limitedBuffer struct {
	buf       bytes.Buffer
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.truncated {
		return len(p), nil
	}
	remain := cronMaxOutput - b.buf.Len()
	if len(p) > remain {
		b.buf.Write(p[:remain])
		b.buf.WriteString("\n[输出超过 200KB，已截断]\n")
		b.truncated = true
		return len(p), nil
	}
	return b.buf.Write(p)
}

func (b *limitedBuffer) WriteString(s string) (int, error) {
	return b.Write([]byte(s))
}

func cronBackupPath(job CronJob, ext string) string {
	ts := time.Now().Format("20060102_150405")
	slug := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, job.Name)
	if len(slug) > 32 {
		slug = slug[:32]
	}
	return filepath.Join(cronBackupDir, fmt.Sprintf("job%d_%s_%d_%s.%s", job.ID, slug, job.ID, ts, ext))
}

func validateCleanDir(dir string) error {
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("请填写绝对路径")
	}
	clean := filepath.Clean(dir)
	banned := []string{"/", "/etc", "/usr", "/bin", "/sbin", "/boot", "/proc", "/sys", "/dev", "/lib", "/lib64", "/root", "/opt", "/www", "/var"}
	for _, b := range banned {
		if clean == b {
			return fmt.Errorf("出于安全考虑，不允许直接清理系统关键目录 %s，请指定其子目录", clean)
		}
	}
	return nil
}

func (s *CronScheduler) buildScript(job CronJob) (string, error) {
	switch job.Type {
	case "shell":
		if strings.TrimSpace(job.Script) == "" {
			return "", fmt.Errorf("请填写脚本内容")
		}
		return job.Script, nil

	case "site_backup":
		if s.store == nil {
			return "", fmt.Errorf("站点数据不可用")
		}
		site, ok := s.store.Get(job.Target)
		if !ok {
			return "", fmt.Errorf("站点不存在：%s", job.Target)
		}
		root := filepath.Clean(site.Root)
		if !filepath.IsAbs(root) || root == "/" {
			return "", fmt.Errorf("站点目录无效：%s", root)
		}
		out := cronBackupPath(job, "tar.gz")
		keep := job.KeepDays
		if keep < 1 {
			keep = 7
		}
		return fmt.Sprintf("mkdir -p %s && tar -czf %s -C %s %s && find %s -maxdepth 1 -type f -name 'job%d_*' -mtime +%d -delete && echo '备份完成: %s'",
			shellQuote(cronBackupDir), shellQuote(out), shellQuote(filepath.Dir(root)), shellQuote(filepath.Base(root)),
			shellQuote(cronBackupDir), job.ID, keep, shellQuote(out)), nil

	case "dir_backup":
		dir := filepath.Clean(job.Target)
		if !filepath.IsAbs(dir) || dir == "/" {
			return "", fmt.Errorf("请填写有效的绝对目录")
		}
		out := cronBackupPath(job, "tar.gz")
		keep := job.KeepDays
		if keep < 1 {
			keep = 7
		}
		return fmt.Sprintf("mkdir -p %s && tar -czf %s -C %s %s && find %s -maxdepth 1 -type f -name 'job%d_*' -mtime +%d -delete && echo '备份完成: %s'",
			shellQuote(cronBackupDir), shellQuote(out), shellQuote(filepath.Dir(dir)), shellQuote(filepath.Base(dir)),
			shellQuote(cronBackupDir), job.ID, keep, shellQuote(out)), nil

	case "db_backup":
		target := strings.TrimSpace(job.Target)
		if !dbValidName(target) {
			return "", fmt.Errorf("数据库名无效：%s", target)
		}
		engine := job.Extra
		if engine == "" {
			engine = "mysql"
		}
		out := cronBackupPath(job, "sql.gz")
		keep := job.KeepDays
		if keep < 1 {
			keep = 7
		}
		cleanup := fmt.Sprintf("find %s -maxdepth 1 -type f -name 'job%d_*' -mtime +%d -delete", shellQuote(cronBackupDir), job.ID, keep)
		var dump string
		switch engine {
		case "mysql":
			dump = fmt.Sprintf("export MYSQL_PWD=%s; mysqldump -uroot --single-transaction --routines --events %s | gzip > %s",
				shellQuote(dbRootPassword()), shellQuote(target), shellQuote(out))
		case "postgresql":
			dump = fmt.Sprintf("pg_dump -U postgres %s | gzip > %s", shellQuote(target), shellQuote(out))
		case "redis":
			out = strings.TrimSuffix(out, ".sql.gz") + ".rdb"
			dump = fmt.Sprintf("redis-cli --rdb %s", shellQuote(out))
		default:
			return "", fmt.Errorf("不支持的数据库类型：%s", engine)
		}
		return fmt.Sprintf("mkdir -p %s && %s && %s && echo '备份完成: %s'",
			shellQuote(cronBackupDir), dump, cleanup, shellQuote(out)), nil

	case "clean_files":
		dir := filepath.Clean(job.Target)
		if err := validateCleanDir(dir); err != nil {
			return "", err
		}
		days := job.KeepDays
		if days < 1 {
			return "", fmt.Errorf("清理天数至少为 1 天")
		}
		return fmt.Sprintf("find %s -type f -mtime +%d -print -delete | tail -n 200", shellQuote(dir), days), nil

	default:
		return "", fmt.Errorf("不支持的任务类型：%s", job.Type)
	}
}

func (s *CronScheduler) execute(job CronJob, trigger string) {
	s.mu.Lock()
	if s.running[job.ID] {
		s.mu.Unlock()
		return
	}
	s.running[job.ID] = true
	s.nextRunID++
	run := CronRun{
		ID: s.nextRunID, JobID: job.ID, Name: job.Name, Trigger: trigger,
		StartedAt: time.Now().UnixMilli(), Status: "running",
	}
	s.runs = append(s.runs, run)
	for i := range s.jobs {
		if s.jobs[i].ID == job.ID {
			s.jobs[i].LastRunAt = run.StartedAt
			break
		}
	}
	s.saveLocked()
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.running, job.ID)
		s.saveLocked()
		s.mu.Unlock()
	}()

	script, err := s.buildScript(job)
	if err != nil {
		s.finishRun(run, 1, err.Error(), false)
		return
	}
	timeout := job.Timeout
	if timeout < 1 || timeout > 1440 {
		timeout = cronRunTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/bash", "-c", script)
	workDir := "/www/wwwroot"
	if st, err := os.Stat(workDir); err != nil || !st.IsDir() {
		workDir = "/tmp"
	}
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), fmt.Sprintf("PANEL_CRON_JOB_ID=%d", job.ID), "PANEL_CRON_NAME="+job.Name)
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	exitCode := 0
	status := "success"
	if ctx.Err() == context.DeadlineExceeded {
		exitCode = 124
		status = "failed"
		out.WriteString(fmt.Sprintf("\n[任务超时，超过 %d 分钟已被终止]\n", timeout))
	} else if err != nil {
		exitCode = 1
		status = "failed"
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		}
		if out.buf.Len() == 0 {
			out.WriteString(err.Error())
		}
	}
	s.finishRun(run, exitCode, out.buf.String(), status == "success")
}

func (s *CronScheduler) finishRun(run CronRun, exitCode int, output string, success bool) {
	now := time.Now().UnixMilli()
	status := "failed"
	if success {
		status = "success"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.runs {
		if s.runs[i].ID == run.ID {
			s.runs[i].FinishedAt = now
			s.runs[i].DurationMs = now - s.runs[i].StartedAt
			s.runs[i].Status = status
			s.runs[i].ExitCode = exitCode
			if exitCode == 0 || strings.TrimSpace(output) != "" {
				s.runs[i].Output = output
			}
			break
		}
	}
	for i := range s.jobs {
		if s.jobs[i].ID == run.JobID {
			s.jobs[i].LastStatus = status
			break
		}
	}
	s.saveLocked()
}

// ---------- HTTP API ----------

func cronJobTemplates() []map[string]string {
	return []map[string]string{
		{"name": "重载 Nginx", "script": "nginx -t && systemctl reload nginx"},
		{"name": "清理 7 天前的网站日志", "script": "find /www/wwwroot -type f -path '*/logs/*' -name '*.log' -mtime +7 -delete"},
		{"name": "清理系统日志（journal）", "script": "journalctl --vacuum-time=7d"},
		{"name": "检查磁盘与内存", "script": "df -h\nfree -h"},
		{"name": "检查站点 Nginx 配置", "script": "nginx -t"},
	}
}

func (s *CronScheduler) Handle(w http.ResponseWriter, r *http.Request) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	seg := strings.Split(p, "/")
	method := r.Method

	if p == "cron/status" && method == http.MethodGet {
		ok(w, s.Status())
		return
	}
	if p == "cron/summary" && method == http.MethodGet {
		ok(w, s.Summary())
		return
	}
	if p == "cron/templates" && method == http.MethodGet {
		ok(w, cronJobTemplates())
		return
	}
	if p == "cron/logs" && method == http.MethodGet {
		s.mu.Lock()
		list := append([]CronRun{}, s.runs...)
		s.mu.Unlock()
		sort.Slice(list, func(i, j int) bool { return list[i].ID > list[j].ID })
		if len(list) > cronMaxRunsAll {
			list = list[:cronMaxRunsAll]
		}
		ok(w, list)
		return
	}
	if p == "cron" {
		switch method {
		case http.MethodGet:
			s.mu.Lock()
			list := append([]CronJob{}, s.jobs...)
			s.mu.Unlock()
			sort.Slice(list, func(i, j int) bool { return list[i].ID > list[j].ID })
			ok(w, list)
			return
		case http.MethodPost:
			s.createOrUpdate(w, r, 0)
			return
		}
	}
	if len(seg) >= 2 && seg[0] == "cron" {
		id, err := strconv.ParseInt(seg[1], 10, 64)
		if err != nil {
			fail(w, "任务 ID 无效")
			return
		}
		if len(seg) == 2 {
			switch method {
			case http.MethodPut:
				s.createOrUpdate(w, r, id)
				return
			case http.MethodDelete:
				s.mu.Lock()
				idx := -1
				for i, j := range s.jobs {
					if j.ID == id {
						idx = i
						break
					}
				}
				if idx < 0 {
					s.mu.Unlock()
					fail(w, "任务不存在")
					return
				}
				s.jobs = append(s.jobs[:idx], s.jobs[idx+1:]...)
				kept := s.runs[:0]
				for _, run := range s.runs {
					if run.JobID != id {
						kept = append(kept, run)
					}
				}
				s.runs = kept
				s.saveLocked()
				s.mu.Unlock()
				ok(w, true)
				return
			}
		}
		if len(seg) == 3 {
			switch {
			case seg[2] == "toggle" && method == http.MethodPost:
				var body struct{ Enabled bool `json:"enabled"` }
				_ = json.NewDecoder(r.Body).Decode(&body)
				s.mu.Lock()
				found := false
				for i := range s.jobs {
					if s.jobs[i].ID == id {
						s.jobs[i].Enabled = body.Enabled
						s.jobs[i].UpdatedAt = time.Now().UnixMilli()
						if next, err := nextCronRun(s.jobs[i].Cron, time.Now()); err == nil {
							s.jobs[i].NextRunAt = next.UnixMilli()
						}
						found = true
						break
					}
				}
				if found {
					s.saveLocked()
				}
				s.mu.Unlock()
				if !found {
					fail(w, "任务不存在")
					return
				}
				ok(w, true)
				return
			case seg[2] == "run" && method == http.MethodPost:
				s.mu.Lock()
				var job CronJob
				found := false
				for _, j := range s.jobs {
					if j.ID == id {
						job = j
						found = true
						break
					}
				}
				busy := s.running[id]
				s.mu.Unlock()
				if !found {
					fail(w, "任务不存在")
					return
				}
				if busy {
					fail(w, "该任务正在执行中，请稍候")
					return
				}
				go s.execute(job, "manual")
				ok(w, map[string]interface{}{"started": true, "job_id": id})
				return
			case seg[2] == "logs" && method == http.MethodGet:
				s.mu.Lock()
				list := []CronRun{}
				for _, run := range s.runs {
					if run.JobID == id {
						list = append(list, run)
					}
				}
				s.mu.Unlock()
				sort.Slice(list, func(i, j int) bool { return list[i].ID > list[j].ID })
				if len(list) > cronMaxRunsJob {
					list = list[:cronMaxRunsJob]
				}
				ok(w, list)
				return
			case seg[2] == "logs" && method == http.MethodDelete:
				s.mu.Lock()
				kept := s.runs[:0]
				for _, run := range s.runs {
					if run.JobID != id {
						kept = append(kept, run)
					}
				}
				s.runs = kept
				s.saveLocked()
				s.mu.Unlock()
				ok(w, true)
				return
			}
		}
	}
	fail(w, "接口不存在: "+method+" /api/"+p)
}

func (s *CronScheduler) createOrUpdate(w http.ResponseWriter, r *http.Request, id int64) {
	var job CronJob
	if err := json.NewDecoder(r.Body).Decode(&job); err != nil {
		fail(w, "参数格式错误")
		return
	}
	job.Name = strings.TrimSpace(job.Name)
	job.Cron = strings.TrimSpace(job.Cron)
	job.Script = strings.TrimSpace(job.Script)
	job.Target = strings.TrimSpace(job.Target)
	job.Extra = strings.TrimSpace(job.Extra)
	if job.Name == "" || len(job.Name) > 80 {
		fail(w, "请填写任务名称（不超过 80 字）")
		return
	}
	if _, err := parseCronExpr(job.Cron); err != nil {
		fail(w, err.Error())
		return
	}
	validTypes := map[string]bool{"shell": true, "site_backup": true, "db_backup": true, "dir_backup": true, "clean_files": true}
	if !validTypes[job.Type] {
		fail(w, "请选择任务类型")
		return
	}
	if job.Timeout < 1 || job.Timeout > 1440 {
		job.Timeout = cronRunTimeout
	}
	if job.KeepDays < 0 || job.KeepDays > 3650 {
		job.KeepDays = 7
	}
	// 预校验可执行脚本
	probe := job
	if id > 0 {
		probe.ID = id
	} else {
		probe.ID = time.Now().Unix()
	}
	if _, err := s.buildScript(probe); err != nil {
		fail(w, err.Error())
		return
	}

	now := time.Now()
	next, err := nextCronRun(job.Cron, now)
	if err != nil {
		fail(w, err.Error())
		return
	}
	job.NextRunAt = next.UnixMilli()
	job.UpdatedAt = now.UnixMilli()

	s.mu.Lock()
	if id > 0 {
		found := false
		for i := range s.jobs {
			if s.jobs[i].ID == id {
				job.ID = id
				job.CreatedAt = s.jobs[i].CreatedAt
				job.LastRunAt = s.jobs[i].LastRunAt
				job.LastStatus = s.jobs[i].LastStatus
				s.jobs[i] = job
				found = true
				break
			}
		}
		if !found {
			s.mu.Unlock()
			fail(w, "任务不存在")
			return
		}
	} else {
		s.nextID++
		job.ID = s.nextID
		job.CreatedAt = now.UnixMilli()
		s.jobs = append(s.jobs, job)
	}
	s.saveLocked()
	s.mu.Unlock()
	ok(w, job)
}
