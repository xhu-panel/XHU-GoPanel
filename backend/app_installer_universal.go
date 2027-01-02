package main

import (
	"crypto/rand"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// 目录中的多版本运行时与第三方应用：按用户所选版本走官方二进制包 / 第三方源真实安装。
var (
	phpKeyRe    = regexp.MustCompile(`^php([5678])([0-9])$`)
	nodeKeyRe   = regexp.MustCompile(`^node([0-9]+)$`)
	pythonKeyRe = regexp.MustCompile(`^python(3)([0-9]+)$`)
	goKeyRe     = regexp.MustCompile(`^go(1)([0-9]+)$`)
	verRe       = regexp.MustCompile(`^[0-9][0-9.]*$`)
	nodeTarRe   = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+-linux-x64\.tar\.gz$`)
	goTarRe     = regexp.MustCompile(`^go[0-9]+\.[0-9]+\.[0-9]+$`)
)

func isUniversalApp(key string) bool {
	return phpKeyRe.MatchString(key) || nodeKeyRe.MatchString(key) ||
		pythonKeyRe.MatchString(key) || goKeyRe.MatchString(key) ||
		key == "mongodb" || key == "sqlserver" || key == "tomcat" ||
		key == "phpmyadmin" || key == "site-migrate"
}

func phpVersion(key string) string {
	m := phpKeyRe.FindStringSubmatch(key)
	if m == nil {
		return ""
	}
	return m[1] + "." + m[2]
}

func phpService(key string) string {
	v := phpVersion(key)
	if v == "" {
		return ""
	}
	return "php" + v + "-fpm"
}

func universalService(key string) string {
	switch {
	case phpKeyRe.MatchString(key):
		return phpService(key)
	case key == "mongodb":
		return "mongod"
	case key == "sqlserver":
		return "mssql-server"
	case key == "tomcat":
		return "xhu-tomcat"
	}
	return ""
}

func distroInfo() (id, like, codename, versionID string) {
	b, _ := os.ReadFile("/etc/os-release")
	info := string(b)
	return osReleaseValue(info, "ID"), osReleaseValue(info, "ID_LIKE"),
		osReleaseValue(info, "VERSION_CODENAME"), osReleaseValue(info, "VERSION_ID")
}

func isDebianLike() bool {
	id, like, _, _ := distroInfo()
	for _, s := range []string{id, like} {
		s = strings.ToLower(s)
		for _, d := range []string{"debian", "ubuntu", "anduinos", "linuxmint", "pop", "raspbian", "kali"} {
			if strings.Contains(s, d) {
				return true
			}
		}
	}
	return false
}

func randomSecret(n int) string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%^&*"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("xhu%d", time.Now().UnixNano())
	}
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		out[i] = chars[int(b[i])%len(chars)]
	}
	return string(out)
}

// aptHasCandidate 判断当前 apt 源中是否存在可安装候选包。
func aptHasCandidate(key, opts, pkg string) bool {
	out, _ := runAppCmdLogged(key, 30*time.Second, "apt-cache "+opts+" policy "+pkg)
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Candidate:") && !strings.Contains(line, "(none)") {
			return true
		}
	}
	return false
}

// ensureAptBase 安装添加第三方源所需的基础工具。
func ensureAptBase(key string) (string, error) {
	opts, err := aptUpdateWithFallback(key, true)
	if err != nil {
		return "", err
	}
	cmd := "DEBIAN_FRONTEND=noninteractive apt-get " + opts + " install -y -qq apt-transport-https ca-certificates curl gnupg lsb-release"
	if out, err := runAppCmdLogged(key, 300*time.Second, cmd); err != nil {
		return "", fmt.Errorf("安装软件源基础组件失败：%s", cmdError(cmd, err, out))
	}
	return opts, nil
}

// ensureSuryRepo 为 Debian/Ubuntu 添加 Sury PHP 源（覆盖 PHP 5.6～8.6 全系列）。
func ensureSuryRepo(key string) error {
	if _, err := ensureAptBase(key); err != nil {
		return err
	}
	_, _, codename, _ := distroInfo()
	if codename == "" {
		return fmt.Errorf("无法识别系统版本代号，无法添加 Sury PHP 源")
	}
	keyring := "/usr/share/keyrings/xhu-sury-php.gpg"
	cmd := fmt.Sprintf("install -d /usr/share/keyrings && curl -fsSL https://packages.sury.org/php/apt.gpg | gpg --dearmor -o %s", keyring)
	if out, err := runAppCmdLogged(key, 120*time.Second, cmd); err != nil {
		return fmt.Errorf("下载 Sury 源签名密钥失败：%s", cmdError(cmd, err, out))
	}
	list := "/etc/apt/sources.list.d/xhu-sury-php.list"
	content := fmt.Sprintf("deb [signed-by=%s] https://packages.sury.org/php/ %s main\n", keyring, codename)
	if err := os.WriteFile(list, []byte(content), 0644); err != nil {
		return fmt.Errorf("写入 Sury 源配置失败：%s", err.Error())
	}
	appendAppLog(key, "已添加 Sury PHP 源："+codename)
	return nil
}

// ensureRemiRepo 为 RHEL/CentOS/Rocky/Alma 添加 EPEL + Remi 源。
func ensureRemiRepo(key string) error {
	_, _, _, versionID := distroInfo()
	maj := strings.Split(versionID, ".")[0]
	if maj == "" {
		return fmt.Errorf("无法识别 RHEL 主版本号")
	}
	cmd := fmt.Sprintf("dnf install -y epel-release https://rpms.remirepo.net/enterprise/remi-release-%s.rpm || yum install -y epel-release https://rpms.remirepo.net/enterprise/remi-release-%s.rpm", maj, maj)
	if out, err := runAppCmdLogged(key, 300*time.Second, cmd); err != nil {
		return fmt.Errorf("添加 Remi 源失败：%s", cmdError(cmd, err, out))
	}
	return nil
}

func installUniversalApp(s *AppStore, t AppTask) {
	switch {
	case phpKeyRe.MatchString(t.Key):
		installPHP(s, t)
	case nodeKeyRe.MatchString(t.Key):
		installNode(s, t)
	case pythonKeyRe.MatchString(t.Key):
		installPython(s, t)
	case goKeyRe.MatchString(t.Key):
		installGo(s, t)
	case t.Key == "mongodb":
		installMongoDB(s, t)
	case t.Key == "sqlserver":
		installSQLServer(s, t)
	case t.Key == "tomcat":
		installTomcat(s, t)
	case t.Key == "phpmyadmin":
		installPhpMyAdmin(s, t)
	case t.Key == "site-migrate":
		s.updateTask(t.ID, "success", "网站搬家为面板内置功能，无需安装，可在应用详情中直接使用")
	default:
		s.updateTask(t.ID, "failed", "未找到 "+t.Name+" 的安装器")
	}
}

func installPHP(s *AppStore, t AppTask) {
	ver := phpVersion(t.Key)
	fpm := "php" + ver + "-fpm"
	key := t.Key

	if isDebianLike() {
		opts, err := aptUpdateWithFallback(key, true)
		if err != nil {
			s.updateTask(t.ID, "failed", err.Error())
			return
		}
		if !aptHasCandidate(key, opts, fpm) {
			s.updateTask(t.ID, "running", "官方源无 "+fpm+"，正在添加 Sury PHP 源…")
			if err := ensureSuryRepo(key); err != nil {
				s.updateTask(t.ID, "failed", err.Error())
				return
			}
			opts, err = aptUpdateWithFallback(key, true)
			if err != nil {
				s.updateTask(t.ID, "failed", err.Error())
				return
			}
			if !aptHasCandidate(key, opts, fpm) {
				s.updateTask(t.ID, "failed", "当前系统软件源中未找到 "+fpm+"，请查看任务日志确认系统版本是否被 Sury 支持")
				return
			}
		}
		pkgs := []string{"php" + ver, "php" + ver + "-cli", fpm}
		for _, ext := range []string{"common", "mysql", "curl", "gd", "mbstring", "xml", "zip", "intl", "bcmath", "opcache", "sqlite3"} {
			p := "php" + ver + "-" + ext
			if aptHasCandidate(key, opts, p) {
				pkgs = append(pkgs, p)
			}
		}
		pkgList := strings.Join(pkgs, " ")
		s.updateTask(t.ID, "running", "正在安装 "+t.Name+"（"+pkgList+"）…")
		cmd := fmt.Sprintf("DEBIAN_FRONTEND=noninteractive apt-get %s install -y -qq -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold %s", opts, pkgList)
		if out, err := runAppCmdLogged(key, 1200*time.Second, cmd); err != nil {
			s.updateTask(t.ID, "failed", cmdError("apt-get install "+pkgList, err, out))
			return
		}
	} else {
		s.updateTask(t.ID, "running", "正在添加 Remi PHP 源…")
		if err := ensureRemiRepo(key); err != nil {
			s.updateTask(t.ID, "failed", err.Error())
			return
		}
		scl := "php" + strings.ReplaceAll(ver, ".", "")
		pkgs := []string{scl, scl + "-php-cli", scl + "-php-fpm"}
		for _, ext := range []string{"php-mysqlnd", "php-curl", "php-gd", "php-mbstring", "php-xml", "php-zip", "php-intl", "php-bcmath", "php-opcache"} {
			p := scl + "-" + ext
			pkgs = append(pkgs, p)
		}
		pkgList := strings.Join(pkgs, " ")
		s.updateTask(t.ID, "running", "正在安装 "+t.Name+"（"+pkgList+"）…")
		cmd := "(dnf install -y " + pkgList + " || yum install -y " + pkgList + ")"
		if out, err := runAppCmdLogged(key, 1200*time.Second, cmd); err != nil {
			// 个别扩展在老版本 Remi 中可能不存在，退回核心包重试
			core := scl + " " + scl + "-php-cli " + scl + "-php-fpm"
			cmd2 := "(dnf install -y " + core + " || yum install -y " + core + ")"
			if out2, err2 := runAppCmdLogged(key, 900*time.Second, cmd2); err2 != nil {
				s.updateTask(t.ID, "failed", cmdError("安装 "+t.Name, err2, out2+"\n"+out))
				return
			}
		}
	}

	s.updateTask(t.ID, "running", "正在启动 "+fpm+" 服务…")
	if out, err := runAppCmdLogged(key, 90*time.Second, "systemctl enable --now "+fpm); err != nil {
		s.updateTask(t.ID, "failed", cmdError("systemctl enable --now "+fpm, err, out))
		return
	}
	active, _ := runAppCmdLogged(key, 10*time.Second, "systemctl is-active "+fpm)
	if strings.TrimSpace(active) != "active" {
		s.updateTask(t.ID, "failed", fpm+" 服务未能启动，请查看任务日志")
		return
	}
	verOut, _ := runAppCmdLogged(key, 10*time.Second, "php"+ver+" -v 2>/dev/null | head -n1")
	s.updateTask(t.ID, "success", t.Name+" 安装完成（"+strings.TrimSpace(verOut)+"），服务 "+fpm+" 已启动")
}

func installNode(s *AppStore, t AppTask) {
	major := nodeKeyRe.FindStringSubmatch(t.Key)[1]
	key := t.Key
	dest := "/usr/local/node" + major

	s.updateTask(t.ID, "running", "正在查询 Node.js "+major+" 最新发行包…")
	lookup := fmt.Sprintf("curl -fsSL https://nodejs.org/dist/latest-v%s.x/SHASUMS256.txt | awk -F'node-v' '/linux-x64\\.tar\\.gz/{split($2,a,\" \"); print a[1]; exit}'", major)
	out, err := runAppCmdLogged(key, 90*time.Second, lookup)
	file := strings.TrimSpace(firstLine(out))
	if err != nil || !nodeTarRe.MatchString(file) {
		s.updateTask(t.ID, "failed", "未找到 Node.js "+major+" 官方发行包："+errorBrief(out, err))
		return
	}
	url := fmt.Sprintf("https://nodejs.org/dist/latest-v%s.x/node-v%s", major, file)
	tmp := "/tmp/xhu-node-" + major + ".tar.gz"
	s.updateTask(t.ID, "running", "正在下载并安装 "+url+" …")
	cmd := fmt.Sprintf("curl -fsSL '%s' -o '%s' && rm -rf '%s' && mkdir -p '%s' && tar -xzf '%s' -C '%s' --strip-components=1 && rm -f '%s'", url, tmp, dest, dest, tmp, dest, tmp)
	if out, err := runAppCmdLogged(key, 900*time.Second, cmd); err != nil {
		s.updateTask(t.ID, "failed", cmdError("安装 Node.js "+major, err, out))
		return
	}
	links := fmt.Sprintf("ln -sf '%s/bin/node' /usr/local/bin/node%s && ln -sf '%s/bin/npm' /usr/local/bin/npm%s && ln -sf '%s/bin/npx' /usr/local/bin/npx%s",
		dest, major, dest, major, dest, major)
	_, _ = runAppCmdLogged(key, 30*time.Second, links)
	ver, _ := runAppCmdLogged(key, 10*time.Second, dest+"/bin/node -v")
	s.updateTask(t.ID, "success", t.Name+" 安装完成（"+strings.TrimSpace(ver)+"），路径 "+dest)
}

func installPython(s *AppStore, t AppTask) {
	m := pythonKeyRe.FindStringSubmatch(t.Key)
	ver := m[1] + "." + m[2]
	key := t.Key
	dest := "/usr/local/python" + ver

	s.updateTask(t.ID, "running", "正在准备 Python "+ver+" 独立运行时…")
	uv := ""
	if out, err := runAppCmdLogged(key, 10*time.Second, "command -v uv"); err == nil && strings.TrimSpace(out) != "" {
		uv = strings.TrimSpace(firstLine(out))
	} else {
		out, err = runAppCmdLogged(key, 300*time.Second, "curl -LsSf https://astral.sh/uv/install.sh | sh")
		if err != nil {
			s.updateTask(t.ID, "failed", cmdError("安装 uv 工具", err, out))
			return
		}
		uv = "$HOME/.local/bin/uv"
	}
	out, err := runAppCmdLogged(key, 900*time.Second, uv+" python install "+ver)
	if err != nil {
		s.updateTask(t.ID, "failed", cmdError("下载 Python "+ver, err, out))
		return
	}
	pyBin, err := runAppCmdLogged(key, 30*time.Second, uv+" python find "+ver)
	pyBin = strings.TrimSpace(firstLine(pyBin))
	if err != nil || pyBin == "" {
		s.updateTask(t.ID, "failed", "未找到 Python "+ver+" 安装路径："+errorBrief(pyBin, err))
		return
	}
	pyDir := pyBin[:strings.LastIndex(pyBin, "/")]
	cmd := fmt.Sprintf("mkdir -p '%s/bin' && ln -sf '%s' '%s/bin/python%s' && ln -sf '%s' /usr/local/bin/python%s; '%s' -m ensurepip --upgrade >/dev/null 2>&1 || true",
		dest, pyBin, dest, ver, pyBin, ver, pyBin)
	if out, err := runAppCmdLogged(key, 180*time.Second, cmd); err != nil {
		s.updateTask(t.ID, "failed", cmdError("配置 Python "+ver, err, out))
		return
	}
	// pip 入口
	_, _ = runAppCmdLogged(key, 30*time.Second, fmt.Sprintf("ln -sf '%s/bin/pip' '%s/bin/pip%s' 2>/dev/null || true; ln -sf '%s/bin/pip' /usr/local/bin/pip%s 2>/dev/null || true",
		pyDir, dest, ver, pyDir, ver))
	v, _ := runAppCmdLogged(key, 10*time.Second, dest+"/bin/python"+ver+" -V")
	s.updateTask(t.ID, "success", t.Name+" 安装完成（"+strings.TrimSpace(v)+"），路径 "+dest)
}

func installGo(s *AppStore, t AppTask) {
	m := goKeyRe.FindStringSubmatch(t.Key)
	ver := m[1] + "." + m[2]
	key := t.Key
	dest := "/usr/local/go" + ver

	s.updateTask(t.ID, "running", "正在查询 Go "+ver+" 最新发行包…")
	lookup := fmt.Sprintf("curl -fsSL --retry 3 'https://go.dev/dl/?mode=json&include=all' | grep -o '\"version\": \"go%s\\.[0-9]*\"' | grep -o 'go%s\\.[0-9]*' | sort -V | tail -n1", ver, ver)
	out, err := runAppCmdLogged(key, 90*time.Second, lookup)
	pkg := strings.TrimSpace(firstLine(out))
	if err != nil || !goTarRe.MatchString(pkg) {
		s.updateTask(t.ID, "failed", "未找到 Go "+ver+" 官方发行包："+errorBrief(out, err))
		return
	}
	url := "https://go.dev/dl/" + pkg + ".linux-amd64.tar.gz"
	tmp := "/tmp/xhu-go-" + ver + ".tar.gz"
	s.updateTask(t.ID, "running", "正在下载并安装 "+url+" …")
	cmd := fmt.Sprintf("curl -fsSL '%s' -o '%s' && rm -rf '%s' && mkdir -p '%s' && tar -xzf '%s' -C '%s' --strip-components=1 && rm -f '%s'", url, tmp, dest, dest, tmp, dest, tmp)
	if out, err := runAppCmdLogged(key, 900*time.Second, cmd); err != nil {
		s.updateTask(t.ID, "failed", cmdError("安装 Go "+ver, err, out))
		return
	}
	_, _ = runAppCmdLogged(key, 30*time.Second, fmt.Sprintf("ln -sf '%s/bin/go' /usr/local/bin/go%s && ln -sf '%s/bin/gofmt' /usr/local/bin/gofmt%s", dest, ver, dest, ver))
	v, _ := runAppCmdLogged(key, 10*time.Second, dest+"/bin/go version")
	s.updateTask(t.ID, "success", t.Name+" 安装完成（"+strings.TrimSpace(v)+"），路径 "+dest)
}

func installMongoDB(s *AppStore, t AppTask) {
	ver := strings.TrimSpace(t.Version)
	if !verRe.MatchString(ver) {
		ver = "7.0"
	}
	key := t.Key
	if isDebianLike() {
		_, err := ensureAptBase(key)
		if err != nil {
			s.updateTask(t.ID, "failed", err.Error())
			return
		}
		id, _, codename, _ := distroInfo()
		keyring := "/usr/share/keyrings/mongodb-server-" + ver + ".gpg"
		cmd := fmt.Sprintf("curl -fsSL https://pgp.mongodb.com/server-%s.asc | gpg --dearmor -o %s", ver, keyring)
		if out, err := runAppCmdLogged(key, 120*time.Second, cmd); err != nil {
			s.updateTask(t.ID, "failed", cmdError("下载 MongoDB 签名密钥", err, out))
			return
		}
		list := "/etc/apt/sources.list.d/mongodb-org-" + ver + ".list"
		content := fmt.Sprintf("deb [ arch=amd64 signed-by=%s ] https://repo.mongodb.org/apt/%s %s/mongodb-org/%s main\n", keyring, id, codename, ver)
		if err := os.WriteFile(list, []byte(content), 0644); err != nil {
			s.updateTask(t.ID, "failed", "写入 MongoDB 源失败："+err.Error())
			return
		}
		opts, err := aptUpdateWithFallback(key, true)
		if err != nil {
			s.updateTask(t.ID, "failed", err.Error())
			return
		}
		s.updateTask(t.ID, "running", "正在安装 MongoDB "+ver+"…")
		cmd = "DEBIAN_FRONTEND=noninteractive apt-get " + opts + " install -y -qq mongodb-org"
		if out, err := runAppCmdLogged(key, 1200*time.Second, cmd); err != nil {
			s.updateTask(t.ID, "failed", cmdError("apt-get install mongodb-org", err, out))
			return
		}
	} else {
		_, _, _, versionID := distroInfo()
		maj := strings.Split(versionID, ".")[0]
		repo := "/etc/yum.repos.d/mongodb-org-" + ver + ".repo"
		content := fmt.Sprintf("[mongodb-org-%s]\nname=MongoDB Repository\nbaseurl=https://repo.mongodb.org/yum/redhat/%s/mongodb-org/%s/x86_64/\ngpgcheck=1\nenabled=1\ngpgkey=https://pgp.mongodb.com/server-%s.asc\n", ver, maj, ver, ver)
		if err := os.WriteFile(repo, []byte(content), 0644); err != nil {
			s.updateTask(t.ID, "failed", "写入 MongoDB 源失败："+err.Error())
			return
		}
		cmd := "(dnf install -y mongodb-org || yum install -y mongodb-org)"
		if out, err := runAppCmdLogged(key, 1200*time.Second, cmd); err != nil {
			s.updateTask(t.ID, "failed", cmdError("安装 mongodb-org", err, out))
			return
		}
	}
	s.updateTask(t.ID, "running", "正在启动 mongod 服务…")
	if out, err := runAppCmdLogged(key, 90*time.Second, "systemctl enable --now mongod"); err != nil {
		s.updateTask(t.ID, "failed", cmdError("systemctl enable --now mongod", err, out))
		return
	}
	v, _ := runAppCmdLogged(key, 10*time.Second, "mongod --version | head -n1")
	s.updateTask(t.ID, "success", t.Name+" "+ver+" 安装完成（"+strings.TrimSpace(v)+"），mongod 已启动")
}

func installSQLServer(s *AppStore, t AppTask) {
	ver := strings.TrimSpace(t.Version)
	if !verRe.MatchString(ver) {
		ver = "2022"
	}
	key := t.Key
	sa := randomSecret(16)
	if !isDebianLike() {
		s.updateTask(t.ID, "failed", "当前系统暂未接入 SQL Server 安装源，请在 Web 终端按微软官方文档操作")
		return
	}
	_, _, codename, versionID := distroInfo()
	id, _, _, _ := distroInfo()
	var repoLine string
	switch {
	case id == "ubuntu":
		repoLine = fmt.Sprintf("deb [arch=amd64 signed-by=/usr/share/keyrings/microsoft-prod.gpg] https://packages.microsoft.com/ubuntu/%s/mssql-server %s main", versionID, codename)
	case id == "debian" && versionID == "12":
		repoLine = fmt.Sprintf("deb [arch=amd64 signed-by=/usr/share/keyrings/microsoft-prod.gpg] https://packages.microsoft.com/debian/12/prod %s main", codename)
	default:
		s.updateTask(t.ID, "failed", "SQL Server "+ver+" 官方源不支持当前系统（"+id+" "+versionID+"），请在 Web 终端手动安装或换用 Ubuntu 22.04/24.04、Debian 12")
		return
	}
	if _, err := ensureAptBase(key); err != nil {
		s.updateTask(t.ID, "failed", err.Error())
		return
	}
	cmd := "curl -fsSL https://packages.microsoft.com/keys/microsoft.asc | gpg --dearmor -o /usr/share/keyrings/microsoft-prod.gpg"
	if out, err := runAppCmdLogged(key, 120*time.Second, cmd); err != nil {
		s.updateTask(t.ID, "failed", cmdError("下载微软源签名密钥", err, out))
		return
	}
	if err := os.WriteFile("/etc/apt/sources.list.d/mssql-server.list", []byte(repoLine+"\n"), 0644); err != nil {
		s.updateTask(t.ID, "failed", "写入微软源失败："+err.Error())
		return
	}
	opts, err := aptUpdateWithFallback(key, true)
	if err != nil {
		s.updateTask(t.ID, "failed", err.Error())
		return
	}
	s.updateTask(t.ID, "running", "正在安装 mssql-server "+ver+"（可能需要数分钟）…")
	cmd = "DEBIAN_FRONTEND=noninteractive ACCEPT_EULA=Y MSSQL_SA_PASSWORD='" + sa + "' apt-get " + opts + " install -y -qq mssql-server"
	if out, err := runAppCmdLogged(key, 1800*time.Second, cmd); err != nil {
		s.updateTask(t.ID, "failed", cmdError("apt-get install mssql-server", err, out))
		return
	}
	cmd = "ACCEPT_EULA=Y MSSQL_SA_PASSWORD='" + sa + "' /opt/mssql/bin/mssql-conf -n setup"
	if out, err := runAppCmdLogged(key, 600*time.Second, cmd); err != nil {
		s.updateTask(t.ID, "failed", cmdError("mssql-conf -n setup", err, out))
		return
	}
	if out, err := runAppCmdLogged(key, 120*time.Second, "systemctl enable --now mssql-server"); err != nil {
		s.updateTask(t.ID, "failed", cmdError("systemctl enable --now mssql-server", err, out))
		return
	}
	appendAppLog(key, "SQL Server SA 密码："+sa+"（请妥善保存，仅记录在本任务日志中）")
	s.updateTask(t.ID, "success", t.Name+" "+ver+" 安装完成，mssql-server 已启动；SA 密码见任务日志")
}

func installTomcat(s *AppStore, t AppTask) {
	key := t.Key
	s.updateTask(t.ID, "running", "正在查询 Apache Tomcat 9 最新发行包…")
	out, err := runAppCmdLogged(key, 90*time.Second,
		"curl -fsSL https://dlcdn.apache.org/tomcat/tomcat-9/ | grep -oE 'v9\\.0\\.[0-9]+/' | sort -V | tail -n1 | tr -d /")
	ver := strings.TrimSpace(firstLine(out))
	if err != nil || !strings.HasPrefix(ver, "v9.0.") {
		s.updateTask(t.ID, "failed", "未找到 Tomcat 9 官方发行包："+errorBrief(out, err))
		return
	}
	file := "apache-tomcat-" + ver[1:] + ".tar.gz"
	url := "https://dlcdn.apache.org/tomcat/tomcat-9/" + ver + "/bin/" + file
	tmp := "/tmp/xhu-" + file
	s.updateTask(t.ID, "running", "正在下载并安装 "+url+" …")
	cmd := fmt.Sprintf("(curl -fsSL '%s' -o '%s' || curl -fsSL 'https://archive.apache.org/dist/tomcat/tomcat-9/%s/bin/%s' -o '%s') && chmod +x '%s' && rm -rf /opt/tomcat && mkdir -p /opt/tomcat && tar -xzf '%s' -C /opt/tomcat --strip-components=1 && chmod +x /opt/tomcat/bin/*.sh && rm -f '%s'",
		url, tmp, ver, file, tmp, tmp, tmp, tmp)
	if out, err := runAppCmdLogged(key, 900*time.Second, cmd); err != nil {
		s.updateTask(t.ID, "failed", cmdError("安装 Tomcat 9", err, out))
		return
	}
	unit := `[Unit]
Description=Apache Tomcat 9 (XHU Panel)
After=network.target

[Service]
Type=simple
ExecStart=/opt/tomcat/bin/catalina.sh run
ExecStop=/opt/tomcat/bin/shutdown.sh
Restart=on-failure

[Install]
WantedBy=multi-user.target
`
	if err := os.WriteFile("/etc/systemd/system/xhu-tomcat.service", []byte(unit), 0644); err != nil {
		s.updateTask(t.ID, "failed", "写入 Tomcat 服务单元失败："+err.Error())
		return
	}
	s.updateTask(t.ID, "running", "正在启动 xhu-tomcat 服务…")
	if out, err := runAppCmdLogged(key, 90*time.Second, "systemctl daemon-reload && systemctl enable --now xhu-tomcat"); err != nil {
		s.updateTask(t.ID, "failed", cmdError("systemctl enable --now xhu-tomcat", err, out))
		return
	}
	active, _ := runAppCmdLogged(key, 10*time.Second, "systemctl is-active xhu-tomcat")
	if strings.TrimSpace(active) != "active" {
		s.updateTask(t.ID, "failed", "xhu-tomcat 服务未能启动，请查看任务日志")
		return
	}
	s.updateTask(t.ID, "success", t.Name+" "+ver[1:]+" 安装完成，服务 xhu-tomcat 已启动，部署目录 /opt/tomcat")
}

func installPhpMyAdmin(s *AppStore, t AppTask) {
	key := t.Key
	s.updateTask(t.ID, "running", "正在下载 phpMyAdmin 最新发行包…")
	url := "https://www.phpmyadmin.net/downloads/phpMyAdmin-latest-all-languages.tar.gz"
	tmp := "/tmp/xhu-phpmyadmin.tar.gz"
	dest := "/www/server/phpmyadmin"
	cmd := fmt.Sprintf("curl -fsSL '%s' -o '%s' && rm -rf '%s' && mkdir -p '%s' && tar -xzf '%s' -C '%s' --strip-components=1 && rm -f '%s'",
		url, tmp, dest, dest, tmp, dest, tmp)
	if out, err := runAppCmdLogged(key, 900*time.Second, cmd); err != nil {
		s.updateTask(t.ID, "failed", cmdError("下载 phpMyAdmin", err, out))
		return
	}
	secret := randomSecret(32)
	cfgCmd := fmt.Sprintf("cp -f '%s/config.sample.inc.php' '%s/config.inc.php' && sed -i \"s|\\$cfg\\['blowfish_secret'\\] = '';|\\$cfg['blowfish_secret'] = '%s';|\" '%s/config.inc.php'",
		dest, dest, secret, dest)
	if out, err := runAppCmdLogged(key, 30*time.Second, cfgCmd); err != nil {
		s.updateTask(t.ID, "failed", cmdError("生成 phpMyAdmin 配置", err, out))
		return
	}
	v, _ := runAppCmdLogged(key, 10*time.Second, "grep -oP \"VERSION\\s*=\\s*'[^']+'\" "+dest+"/libraries/classes/Version.php 2>/dev/null | head -n1")
	msg := t.Name + " 安装完成（" + strings.TrimSpace(v) + "），目录 " + dest
	if _, err := runAppCmdLogged(key, 5*time.Second, "command -v php >/dev/null 2>&1 || ls /usr/bin/php* >/dev/null 2>&1"); err != nil {
		msg += "；尚未检测到 PHP 运行时，请先在软件商店安装所需 PHP 版本"
	}
	s.updateTask(t.ID, "success", msg)
}

func uninstallUniversalApp(s *AppStore, t AppTask) {
	key := t.Key
	if key == "site-migrate" {
		s.updateTask(t.ID, "failed", "网站搬家为面板内置功能，不可卸载")
		return
	}
	if svc := universalService(key); svc != "" {
		_, _ = runAppCmdLogged(key, 60*time.Second, "systemctl disable --now "+svc)
	}
	switch {
	case phpKeyRe.MatchString(key):
		if isDebianLike() {
			ver := phpVersion(key)
			opts, err := aptUpdateWithFallback(key, true)
			if err != nil {
				s.updateTask(t.ID, "failed", err.Error())
				return
			}
			out, err := runAppCmdLogged(key, 30*time.Second, fmt.Sprintf("dpkg-query -W -f='${Package}\\n' 'php%s*' 2>/dev/null", ver))
			var pkgs []string
			for _, line := range strings.Split(out, "\n") {
				p := strings.TrimSpace(line)
				if strings.HasPrefix(p, "php"+ver) {
					pkgs = append(pkgs, p)
				}
			}
			if len(pkgs) == 0 {
				s.updateTask(t.ID, "success", t.Name+" 未安装，无需卸载")
				return
			}
			cmd := "DEBIAN_FRONTEND=noninteractive apt-get " + opts + " purge -y -qq " + strings.Join(pkgs, " ")
			if out, err := runAppCmdLogged(key, 600*time.Second, cmd); err != nil {
				s.updateTask(t.ID, "failed", cmdError("apt-get purge "+t.Name, err, out))
				return
			}
		}
	case nodeKeyRe.MatchString(key):
		maj := nodeKeyRe.FindStringSubmatch(key)[1]
		rm := fmt.Sprintf("rm -rf /usr/local/node%s /usr/local/bin/node%s /usr/local/bin/npm%s /usr/local/bin/npx%s", maj, maj, maj, maj)
		_, _ = runAppCmdLogged(key, 60*time.Second, rm)
	case pythonKeyRe.MatchString(key):
		m := pythonKeyRe.FindStringSubmatch(key)
		ver := m[1] + "." + m[2]
		rm := fmt.Sprintf("rm -rf /usr/local/python%s /usr/local/bin/python%s /usr/local/bin/pip%s", ver, ver, ver)
		_, _ = runAppCmdLogged(key, 60*time.Second, rm)
		if out, err := runAppCmdLogged(key, 10*time.Second, "command -v uv"); err == nil && strings.TrimSpace(out) != "" {
			_, _ = runAppCmdLogged(key, 120*time.Second, strings.TrimSpace(firstLine(out))+" python uninstall "+ver)
		}
	case goKeyRe.MatchString(key):
		m := goKeyRe.FindStringSubmatch(key)
		ver := m[1] + "." + m[2]
		rm := fmt.Sprintf("rm -rf /usr/local/go%s /usr/local/bin/go%s /usr/local/bin/gofmt%s", ver, ver, ver)
		_, _ = runAppCmdLogged(key, 60*time.Second, rm)
	case key == "tomcat":
		_, _ = runAppCmdLogged(key, 60*time.Second, "rm -rf /opt/tomcat /etc/systemd/system/xhu-tomcat.service && systemctl daemon-reload")
	case key == "phpmyadmin":
		_, _ = runAppCmdLogged(key, 60*time.Second, "rm -rf /www/server/phpmyadmin")
	case key == "mongodb":
		if isDebianLike() {
			opts, err := aptUpdateWithFallback(key, true)
			if err == nil {
				_, _ = runAppCmdLogged(key, 600*time.Second, "DEBIAN_FRONTEND=noninteractive apt-get "+opts+" purge -y -qq mongodb-org mongodb-org-server mongodb-org-mongos mongodb-org-tools")
			}
		} else {
			_, _ = runAppCmdLogged(key, 600*time.Second, "(dnf remove -y mongodb-org || yum remove -y mongodb-org)")
		}
		_, _ = runAppCmdLogged(key, 30*time.Second, "rm -f /etc/apt/sources.list.d/mongodb-org-*.list /etc/yum.repos.d/mongodb-org-*.repo")
	case key == "sqlserver":
		if isDebianLike() {
			opts, err := aptUpdateWithFallback(key, true)
			if err == nil {
				_, _ = runAppCmdLogged(key, 600*time.Second, "DEBIAN_FRONTEND=noninteractive apt-get "+opts+" purge -y -qq mssql-server")
			}
			_, _ = runAppCmdLogged(key, 30*time.Second, "rm -f /etc/apt/sources.list.d/mssql-server.list")
		}
	}
	s.updateTask(t.ID, "success", t.Name+" 已卸载")
}

func serviceUniversalApp(s *AppStore, t AppTask) {
	action := strings.TrimSpace(t.Version)
	if action != "start" && action != "stop" && action != "restart" {
		s.updateTask(t.ID, "failed", "不支持的服务操作: "+action)
		return
	}
	svc := universalService(t.Key)
	if svc == "" {
		s.updateTask(t.ID, "failed", t.Name+" 无系统服务")
		return
	}
	s.updateTask(t.ID, "running", "正在"+action+" "+svc+" 服务…")
	out, err := runAppCmdLogged(t.Key, 60*time.Second, "systemctl "+action+" "+svc)
	if err != nil {
		s.updateTask(t.ID, "failed", cmdError("systemctl "+action+" "+svc, err, out))
		return
	}
	s.updateTask(t.ID, "success", svc+" 服务"+action+"完成")
}
