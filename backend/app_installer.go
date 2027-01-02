package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// aptAppSpec 描述一个可通过系统包管理器一键安装/卸载/管理的应用。
type aptAppSpec struct {
	Packages []string
	Service  string
}

// 发行版官方源（含 EOL 归档源）可直接 apt 安装的应用；
// 其余应用由 app_installer_universal.go 提供第三方源 / 官方二进制包等真实安装路径。
// 安装哪个版本由用户自行决定，面板不预设白名单限制。
var aptAppSpecs = map[string]aptAppSpec{
	"nginx":      {Packages: []string{"nginx"}, Service: "nginx"},
	"apache":     {Packages: []string{"apache2"}, Service: "apache2"},
	"mysql":      {Packages: []string{"default-mysql-server"}, Service: "mysql"},
	"mariadb":    {Packages: []string{"mariadb-server"}, Service: "mariadb"},
	"postgresql": {Packages: []string{"postgresql"}, Service: "postgresql"},
	"redis":      {Packages: []string{"redis-server"}, Service: "redis-server"},
	"memcached":  {Packages: []string{"memcached"}, Service: "memcached"},
	"java":       {Packages: []string{"default-jdk-headless"}},
	"sqlite":     {Packages: []string{"sqlite3"}},
	"ftp":        {Packages: []string{"vsftpd"}, Service: "vsftpd"},
}

// 软件商店目录中的所有应用均开放安装入口，由具体安装器执行真实安装并如实反馈日志。
func appInstallerAvailable(it AppCatalogItem) bool {
	return true
}

// 供独立模块（如 Docker 安装）向顶栏任务中心登记异步任务。
func (s *AppStore) AddExternalTask(key, name, action, clientIP string) (AppTask, error) {
	s.mu.Lock()
	for _, old := range s.tasks {
		if old.Key == key && old.Status == "running" {
			s.mu.Unlock()
			return AppTask{}, fmt.Errorf("%s 有任务正在执行，请稍候", name)
		}
	}
	now := time.Now().UnixMilli()
	t := AppTask{
		ID:        now,
		Key:       key,
		Name:      name,
		Action:    action,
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
	appendAppLog(key, fmt.Sprintf("[%s] %s %s: %s", action, name, clientIP, t.Message))
	return t, nil
}

func (s *AppStore) updateTask(id int64, status, message string) {
	s.mu.Lock()
	found := false
	key := ""
	for i := range s.tasks {
		if s.tasks[i].ID == id {
			s.tasks[i].Status = status
			s.tasks[i].Message = message
			if status == "success" || status == "failed" {
				s.tasks[i].FinishedAt = time.Now().UnixMilli()
				if s.tasks[i].StartedAt == 0 {
					s.tasks[i].StartedAt = s.tasks[i].CreatedAt
				}
			}
			key = s.tasks[i].Key
			found = true
			break
		}
	}
	if found {
		s.saveTasks()
	}
	s.mu.Unlock()
	if found {
		appendAppLog(key, fmt.Sprintf("[%s] %s", status, message))
	}
}

// lineLogWriter 将命令输出按行实时写入应用日志，避免安装期间「看不到进度」。
type lineLogWriter struct {
	key string
	buf bytes.Buffer
}

func (w *lineLogWriter) Write(p []byte) (int, error) {
	n, err := w.buf.Write(p)
	text := w.buf.String()
	for {
		idx := strings.IndexByte(text, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimRight(text[:idx], "\r")
		if line != "" {
			if len(line) > 1000 {
				line = line[:1000] + "..."
			}
			appendAppLog(w.key, line)
		}
		text = text[idx+1:]
	}
	w.buf.Reset()
	w.buf.WriteString(text)
	return n, err
}

func runShellLogged(timeout time.Duration, cmd, key string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, "bash", "-lc", cmd)
	var buf bytes.Buffer
	if key != "" {
		c.Stdout = io.MultiWriter(&buf, &lineLogWriter{key: key})
		c.Stderr = io.MultiWriter(&buf, &lineLogWriter{key: key})
	} else {
		c.Stdout = &buf
		c.Stderr = &buf
	}
	err := c.Run()
	return strings.TrimSpace(buf.String()), err
}

func runAppCmd(timeout time.Duration, cmd string) (string, error) {
	return runAppCmdLogged("", timeout, cmd)
}

func runAppCmdLogged(key string, timeout time.Duration, cmd string) (string, error) {
	if key != "" {
		appendAppLog(key, "$ "+cmd)
	}
	return runShellLogged(timeout, cmd, key)
}

// aptUpdateWithFallback 先做标准软件源更新；若 Debian EOL 官方源失效，
// 自动临时切换到 archive.debian.org 归档源（不改系统 /etc/apt/sources.list）。
// keepSourceParts 为 true 时保留 /etc/apt/sources.list.d 中的第三方源（如 Sury PHP）。
// 返回附加的 apt -o 参数，供后续 install/purge 使用。
func aptUpdateWithFallback(key string, keepSourceParts bool) (string, error) {
	out, err := runAppCmdLogged(key, 180*time.Second, "DEBIAN_FRONTEND=noninteractive apt-get update -qq")
	if err == nil {
		return "", nil
	}
	stdErr := errorBrief(out, err)
	b, _ := os.ReadFile("/etc/os-release")
	info := string(b)
	codename := osReleaseValue(info, "VERSION_CODENAME")
	distro := osReleaseValue(info, "ID")
	eol := map[string]bool{"bullseye": true, "buster": true, "stretch": true, "jessie": true}
	if distro != "debian" || !eol[codename] {
		return "", fmt.Errorf("软件源更新失败：%s", stdErr)
	}

	appendAppLog(key, fmt.Sprintf("检测到 Debian %s 已过维护期，正在切换 archive.debian.org 归档源…", codename))
	src := fmt.Sprintf(
		"deb [check-valid-until=no] http://archive.debian.org/debian %s main\n"+
			"deb [check-valid-until=no] http://archive.debian.org/debian-security %s-security main\n",
		codename, codename)
	listPath := filepath.Join(os.TempDir(), "xhu-apt-archive-"+codename+".list")
	if err := os.WriteFile(listPath, []byte(src), 0644); err != nil {
		return "", fmt.Errorf("写入临时归档源失败：%s", err.Error())
	}
	sourceParts := "-"
	if keepSourceParts {
		sourceParts = "/etc/apt/sources.list.d"
	}
	opts := fmt.Sprintf("-o Dir::Etc::sourcelist=%s -o Dir::Etc::sourceparts=%s -o Acquire::Check-Valid-Until=false", listPath, sourceParts)
	out2, err2 := runAppCmdLogged(key, 180*time.Second, "DEBIAN_FRONTEND=noninteractive apt-get "+opts+" update -qq")
	if err2 != nil {
		return "", fmt.Errorf("官方源与归档源均更新失败：官方源[%s]；归档源[%s]", stdErr, errorBrief(out2, err2))
	}
	appendAppLog(key, "已自动切换归档源，继续安装")
	return opts, nil
}

func runAppInstaller(s *AppStore, t AppTask, clientIP string) {
	switch t.Action {
	case "install":
		switch {
		case t.Key == "fail2ban":
			installFail2ban(s, t, clientIP)
		case isUniversalApp(t.Key):
			installUniversalApp(s, t)
		default:
			installAptApp(s, t)
		}
	case "uninstall":
		switch {
		case t.Key == "fail2ban":
			uninstallFail2ban(s, t)
		case isUniversalApp(t.Key):
			uninstallUniversalApp(s, t)
		default:
			uninstallAptApp(s, t)
		}
	case "service":
		switch {
		case t.Key == "fail2ban":
			serviceFail2ban(s, t)
		case isUniversalApp(t.Key):
			serviceUniversalApp(s, t)
		default:
			serviceAptApp(s, t)
		}
	default:
		s.updateTask(t.ID, "failed", "不支持的操作: "+t.Action)
	}
}

func installAptApp(s *AppStore, t AppTask) {
	spec, ok := aptAppSpecs[t.Key]
	if !ok {
		s.updateTask(t.ID, "failed", "该应用暂不支持一键安装")
		return
	}
	s.updateTask(t.ID, "running", "正在更新软件包索引…")
	opts, err := aptUpdateWithFallback(t.Key, false)
	if err != nil {
		s.updateTask(t.ID, "failed", err.Error())
		return
	}

	pkgs := strings.Join(spec.Packages, " ")
	s.updateTask(t.ID, "running", "正在安装 "+t.Name+"（"+pkgs+"）…")
	cmd := fmt.Sprintf("DEBIAN_FRONTEND=noninteractive apt-get %s install -y -qq "+
		"-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold %s", opts, pkgs)
	out, err := runAppCmdLogged(t.Key, 900*time.Second, cmd)
	if err != nil {
		s.updateTask(t.ID, "failed", cmdError("apt-get install "+pkgs, err, out))
		return
	}

	if spec.Service != "" {
		s.updateTask(t.ID, "running", "正在启动 "+spec.Service+" 服务…")
		out, err = runAppCmdLogged(t.Key, 90*time.Second, "systemctl enable --now "+spec.Service)
		if err != nil {
			s.updateTask(t.ID, "failed", cmdError("systemctl enable --now "+spec.Service, err, out))
			return
		}
		active, _ := runAppCmdLogged(t.Key, 10*time.Second, "systemctl is-active "+spec.Service)
		if strings.TrimSpace(active) != "active" {
			s.updateTask(t.ID, "failed", spec.Service+" 服务未能启动，请查看任务日志")
			return
		}
	}

	ver := ""
	if it, found := s.catByKey[t.Key]; found && it.VersionCmd != "" {
		v, _ := runAppCmdLogged(t.Key, 10*time.Second, it.VersionCmd)
		ver = firstLine(v)
	}
	msg := t.Name + " 安装完成"
	if ver != "" {
		msg += "（" + ver + "）"
	}
	if spec.Service != "" {
		msg += "，服务 " + spec.Service + " 已启动"
	}
	s.updateTask(t.ID, "success", msg)
}

func uninstallAptApp(s *AppStore, t AppTask) {
	spec, ok := aptAppSpecs[t.Key]
	if !ok {
		s.updateTask(t.ID, "failed", "该应用暂不支持一键卸载")
		return
	}
	s.updateTask(t.ID, "running", "正在卸载 "+t.Name+"…")
	if spec.Service != "" {
		_, _ = runAppCmdLogged(t.Key, 60*time.Second, "systemctl disable --now "+spec.Service)
	}
	opts, err := aptUpdateWithFallback(t.Key, false)
	if err != nil {
		s.updateTask(t.ID, "failed", err.Error())
		return
	}
	pkgs := strings.Join(spec.Packages, " ")
	out, err := runAppCmdLogged(t.Key, 600*time.Second,
		fmt.Sprintf("DEBIAN_FRONTEND=noninteractive apt-get %s purge -y -qq %s", opts, pkgs))
	if err != nil {
		s.updateTask(t.ID, "failed", cmdError("apt-get purge "+pkgs, err, out))
		return
	}
	s.updateTask(t.ID, "success", t.Name+" 已卸载")
}

func serviceAptApp(s *AppStore, t AppTask) {
	spec, ok := aptAppSpecs[t.Key]
	if !ok {
		s.updateTask(t.ID, "failed", "该应用暂不支持一键服务管理")
		return
	}
	action := strings.TrimSpace(t.Version)
	if action != "start" && action != "stop" && action != "restart" {
		s.updateTask(t.ID, "failed", "不支持的服务操作: "+action)
		return
	}
	if spec.Service == "" {
		s.updateTask(t.ID, "failed", t.Name+" 无系统服务")
		return
	}
	s.updateTask(t.ID, "running", "正在"+action+" "+spec.Service+" 服务…")
	out, err := runAppCmdLogged(t.Key, 60*time.Second, "systemctl "+action+" "+spec.Service)
	if err != nil {
		s.updateTask(t.ID, "failed", cmdError("systemctl "+action+" "+spec.Service, err, out))
		return
	}
	s.updateTask(t.ID, "success", spec.Service+" 服务"+action+"完成")
}

func installFail2ban(s *AppStore, t AppTask, clientIP string) {
	const jailPath = "/etc/fail2ban/jail.local"

	s.updateTask(t.ID, "running", "正在更新软件包索引…")
	opts, err := aptUpdateWithFallback(t.Key, false)
	if err != nil {
		s.updateTask(t.ID, "failed", err.Error())
		return
	}

	s.updateTask(t.ID, "running", "正在安装 fail2ban 软件包…")
	out, err := runAppCmdLogged(t.Key, 600*time.Second,
		"DEBIAN_FRONTEND=noninteractive apt-get "+opts+" install -y -qq "+
			"-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold fail2ban")
	if err != nil {
		s.updateTask(t.ID, "failed", cmdError("apt-get install fail2ban", err, out))
		return
	}
	if _, err := exec.LookPath("fail2ban-client"); err != nil {
		s.updateTask(t.ID, "failed", "fail2ban-client 未找到，请检查软件源或手动安装")
		return
	}

	// 备份既有配置，失败时自动回滚
	backup := ""
	if _, err := os.Stat(jailPath); err == nil {
		backup = fmt.Sprintf("%s.bak.%s", jailPath, time.Now().Format("20060102_150405"))
		if b, err := os.ReadFile(jailPath); err == nil {
			_ = os.WriteFile(backup, b, 0600)
		} else {
			backup = ""
		}
	}
	rollback := func() {
		if backup != "" {
			if b, err := os.ReadFile(backup); err == nil {
				_ = os.WriteFile(jailPath, b, 0644)
			}
		} else {
			_ = os.Remove(jailPath)
		}
	}

	// 过滤非法的来源 IP，防止配置注入；将当前登录 IP 加入白名单避免失联
	ignore := "127.0.0.1/8 ::1"
	ip := strings.TrimSpace(clientIP)
	if ip != "" && net.ParseIP(ip) != nil {
		ignore += " " + ip
	}
	cfg := fmt.Sprintf(`[DEFAULT]
ignoreip = %s

[sshd]
enabled = true
backend = systemd
maxretry = 5
findtime = 10m
bantime = 1h
`, ignore)

	s.updateTask(t.ID, "running", "正在写入 sshd jail 配置并校验…")
	if err := os.WriteFile(jailPath, []byte(cfg), 0644); err != nil {
		s.updateTask(t.ID, "failed", "写入 jail.local 失败: "+err.Error())
		return
	}
	if out, err := runAppCmdLogged(t.Key, 30*time.Second, "fail2ban-client -t"); err != nil {
		rollback()
		s.updateTask(t.ID, "failed", cmdError("fail2ban-client -t", err, out))
		return
	}

	if out, err := runAppCmdLogged(t.Key, 90*time.Second, "systemctl enable --now fail2ban"); err != nil {
		rollback()
		s.updateTask(t.ID, "failed", cmdError("systemctl enable --now fail2ban", err, out))
		return
	}
	active, _ := runAppCmdLogged(t.Key, 10*time.Second, "systemctl is-active fail2ban")
	if strings.TrimSpace(active) != "active" {
		rollback()
		s.updateTask(t.ID, "failed", "fail2ban 服务未能启动，配置已回滚")
		return
	}
	ver, _ := runAppCmdLogged(t.Key, 10*time.Second, "fail2ban-client version")
	if ver == "" {
		ver = "已安装"
	}
	msg := fmt.Sprintf("安装完成（%s），sshd jail 已启用，来源白名单含当前登录 IP", firstLine(ver))
	if ip != "" && net.ParseIP(ip) != nil {
		msg += " " + ip
	}
	s.updateTask(t.ID, "success", msg)
}

func uninstallFail2ban(s *AppStore, t AppTask) {
	s.updateTask(t.ID, "running", "正在停止并卸载 fail2ban…")
	_, _ = runAppCmdLogged(t.Key, 60*time.Second, "systemctl disable --now fail2ban")
	opts, err := aptUpdateWithFallback(t.Key, false)
	if err != nil {
		s.updateTask(t.ID, "failed", err.Error())
		return
	}
	out, err := runAppCmdLogged(t.Key, 600*time.Second,
		"DEBIAN_FRONTEND=noninteractive apt-get "+opts+" purge -y -qq fail2ban")
	if err != nil {
		s.updateTask(t.ID, "failed", cmdError("apt-get purge fail2ban", err, out))
		return
	}
	s.updateTask(t.ID, "success", "fail2ban 已卸载（jail.local 备份已保留）")
}

func serviceFail2ban(s *AppStore, t AppTask) {
	action := strings.TrimSpace(t.Version)
	if action != "start" && action != "stop" && action != "restart" {
		s.updateTask(t.ID, "failed", "不支持的服务操作: "+action)
		return
	}
	s.updateTask(t.ID, "running", "正在"+action+" fail2ban 服务…")
	out, err := runAppCmdLogged(t.Key, 60*time.Second, "systemctl "+action+" fail2ban")
	if err != nil {
		s.updateTask(t.ID, "failed", cmdError("systemctl "+action+" fail2ban", err, out))
		return
	}
	s.updateTask(t.ID, "success", "fail2ban 服务"+action+"完成")
}
