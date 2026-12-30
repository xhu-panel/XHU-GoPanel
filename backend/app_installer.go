package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
)

// 仅对带 installer 标记的应用接入真实执行器，其余保持「任务登记」原有语义。
func appInstallerAvailable(it AppCatalogItem) bool {
	return it.Installer == "apt-fail2ban"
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
	t := AppTask{
		ID:        time.Now().UnixMilli(),
		Key:       key,
		Name:      name,
		Action:    action,
		Status:    "running",
		Message:   "任务已提交，正在执行…",
		CreatedAt: time.Now().UnixMilli(),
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

func runAppCmd(timeout time.Duration, cmd string) (string, error) {
	out, err := runShell(timeout, cmd)
	if len(out) > 900 {
		out = "...\n" + out[len(out)-900:]
	}
	return out, err
}

func cmdError(cmd string, err error, out string) string {
	msg := strings.TrimSpace(out)
	if msg == "" && err != nil {
		msg = err.Error()
	}
	if len(msg) > 400 {
		msg = msg[len(msg)-400:]
	}
	return fmt.Sprintf("执行失败（%s）：%s", cmd, msg)
}

func runAppInstaller(s *AppStore, t AppTask, clientIP string) {
	switch t.Action {
	case "install":
		installFail2ban(s, t, clientIP)
	case "uninstall":
		uninstallFail2ban(s, t)
	case "service":
		serviceFail2ban(s, t)
	default:
		s.updateTask(t.ID, "failed", "不支持的操作: "+t.Action)
	}
}

func installFail2ban(s *AppStore, t AppTask, clientIP string) {
	const jailPath = "/etc/fail2ban/jail.local"

	s.updateTask(t.ID, "running", "正在更新软件包索引…")
	_, _ = runAppCmd(180*time.Second, "DEBIAN_FRONTEND=noninteractive apt-get update -qq")

	s.updateTask(t.ID, "running", "正在安装 fail2ban 软件包…")
	out, err := runAppCmd(600*time.Second,
		"DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "+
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
	if out, err := runAppCmd(30*time.Second, "fail2ban-client -t"); err != nil {
		rollback()
		s.updateTask(t.ID, "failed", cmdError("fail2ban-client -t", err, out))
		return
	}

	if out, err := runAppCmd(90*time.Second, "systemctl enable --now fail2ban"); err != nil {
		rollback()
		s.updateTask(t.ID, "failed", cmdError("systemctl enable --now fail2ban", err, out))
		return
	}
	active, _ := runAppCmd(10*time.Second, "systemctl is-active fail2ban")
	if strings.TrimSpace(active) != "active" {
		rollback()
		s.updateTask(t.ID, "failed", "fail2ban 服务未能启动，配置已回滚")
		return
	}
	ver, _ := runAppCmd(10*time.Second, "fail2ban-client version")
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
	_, _ = runAppCmd(60*time.Second, "systemctl disable --now fail2ban")
	out, err := runAppCmd(600*time.Second,
		"DEBIAN_FRONTEND=noninteractive apt-get purge -y -qq fail2ban")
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
	out, err := runAppCmd(60*time.Second, "systemctl "+action+" fail2ban")
	if err != nil {
		s.updateTask(t.ID, "failed", cmdError("systemctl "+action+" fail2ban", err, out))
		return
	}
	s.updateTask(t.ID, "success", "fail2ban 服务"+action+"完成")
}
