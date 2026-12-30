package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const sshConfigFile = "/etc/ssh/sshd_config"

var sshKeys = []string{
	"Port", "PermitRootLogin", "PasswordAuthentication",
	"PubkeyAuthentication", "PermitEmptyPasswords", "MaxAuthTries",
	"AllowUsers", "UsePAM",
}

var sshAllowedValues = map[string]func(string) bool{
	"Port": func(v string) bool {
		n, err := strconv.Atoi(v)
		return err == nil && n >= 1 && n <= 65535
	},
	"PermitRootLogin": func(v string) bool {
		return v == "yes" || v == "no" || v == "prohibit-password" || v == "forced-commands-only"
	},
	"PasswordAuthentication": func(v string) bool   { return v == "yes" || v == "no" },
	"PubkeyAuthentication":   func(v string) bool   { return v == "yes" || v == "no" },
	"PermitEmptyPasswords":   func(v string) bool   { return v == "yes" || v == "no" },
	"UsePAM":                 func(v string) bool   { return v == "yes" || v == "no" },
	"MaxAuthTries": func(v string) bool {
		n, err := strconv.Atoi(v)
		return err == nil && n >= 1 && n <= 20
	},
	"AllowUsers": func(v string) bool {
		return v != "" && !strings.ContainsAny(v, "\n\r;|&$`")
	},
}

var (
	reAccepted = regexp.MustCompile(`Accepted (\S+) for (?:invalid user )?(\S+) from (\S+) port (\d+)`)
	reFailed   = regexp.MustCompile(`Failed (\S+) for (?:invalid user )?(\S+) from (\S+) port (\d+)`)
	reInvalid  = regexp.MustCompile(`Invalid user (\S+) from (\S+) port (\d+)`)
)

type sshCheckItem struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Level       string `json:"level"`
	Status      string `json:"status"`
	Current     string `json:"current"`
	Recommended string `json:"recommended"`
	Desc        string `json:"desc"`
}

type loginRecord struct {
	Time    int64  `json:"time"`
	Result  string `json:"result"`
	User    string `json:"user"`
	IP      string `json:"ip"`
	Method  string `json:"method"`
	Message string `json:"message"`
}

func parseSSHConfigLines() ([]string, map[string]string) {
	raw, err := os.ReadFile(sshConfigFile)
	if err != nil {
		return nil, map[string]string{}
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	values := map[string]string{}
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		fields := strings.Fields(trim)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "Include") {
			continue
		}
		pattern := strings.Trim(fields[1], "\"'")
		if !filepath.IsAbs(pattern) {
			pattern = filepath.Join("/etc/ssh", pattern)
		}
		matches, _ := filepath.Glob(pattern)
		sort.Strings(matches)
		for _, inc := range matches {
			b, err := os.ReadFile(inc)
			if err != nil {
				continue
			}
			for _, sub := range strings.Split(string(b), "\n") {
				t := strings.TrimSpace(sub)
				if t == "" || strings.HasPrefix(t, "#") {
					continue
				}
				f := strings.Fields(t)
				if len(f) >= 2 {
					for _, k := range sshKeys {
						if strings.EqualFold(f[0], k) {
							if _, exists := values[k]; !exists {
								values[k] = strings.Join(f[1:], " ")
							}
						}
					}
				}
			}
		}
	}
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		fields := strings.Fields(trim)
		if len(fields) < 2 {
			continue
		}
		for _, k := range sshKeys {
			if strings.EqualFold(fields[0], k) {
				if _, exists := values[k]; !exists {
					values[k] = strings.Join(fields[1:], " ")
				}
			}
		}
	}
	return lines, values
}

func hasAuthorizedKeys() bool {
	b, err := os.ReadFile("/root/.ssh/authorized_keys")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			return true
		}
	}
	return false
}

func securityChecks() []sshCheckItem {
	_, cfg := parseSSHConfigLines()
	items := []sshCheckItem{}
	get := func(k string) string {
		if v, ok := cfg[k]; ok {
			return v
		}
		return "未设置"
	}
	rootLogin := get("PermitRootLogin")
	items = append(items, sshCheckItem{
		Key: "PermitRootLogin", Title: "root 直接登录", Level: "high",
		Status: statusOf(rootLogin == "no", rootLogin == "prohibit-password"),
		Current: rootLogin, Recommended: "no 或 prohibit-password",
		Desc: "允许 root 使用密码直接登录是暴力破解的主要目标；禁用前请确认已有可用公钥或普通管理员账号。",
	})
	pwdAuth := get("PasswordAuthentication")
	pubkey := get("PubkeyAuthentication")
	hasKey := hasAuthorizedKeys()
	pwdStatus := "risk"
	if pwdAuth == "no" {
		pwdStatus = "pass"
	} else if pubkey == "yes" && hasKey {
		pwdStatus = "warn"
	}
	items = append(items, sshCheckItem{
		Key: "PasswordAuthentication", Title: "SSH 密码认证", Level: "high",
		Status: pwdStatus, Current: pwdAuth, Recommended: "no（需先配置公钥）",
		Desc: "关闭密码认证可大幅降低爆破风险，但必须先录入并验证 /root/.ssh/authorized_keys，否则会失联。",
	})
	items = append(items, sshCheckItem{
		Key: "PubkeyAuthentication", Title: "公钥认证", Level: "medium",
		Status: statusOf(pubkey == "yes", false), Current: pubkey, Recommended: "yes",
		Desc: "公钥认证是禁用密码登录的前提，当前 root 公钥" + map[bool]string{true: "已配置", false: "未配置"}[hasKey] + "。",
	})
	emptyPwd := get("PermitEmptyPasswords")
	items = append(items, sshCheckItem{
		Key: "PermitEmptyPasswords", Title: "空密码登录", Level: "high",
		Status: statusOf(emptyPwd != "yes", false), Current: emptyPwd, Recommended: "no",
		Desc: "禁止空密码账户通过 SSH 登录。",
	})
	maxTries := get("MaxAuthTries")
	triesNum, _ := strconv.Atoi(maxTries)
	items = append(items, sshCheckItem{
		Key: "MaxAuthTries", Title: "单次连接最大认证次数", Level: "low",
		Status: statusOf(triesNum > 0 && triesNum <= 3, triesNum > 3 && triesNum <= 6),
		Current: maxTries, Recommended: "3",
		Desc: "降低单次连接可尝试的密码次数，减缓暴力破解。",
	})
	items = append(items, sshCheckItem{
		Key: "panel.auth", Title: "面板登录鉴权", Level: "high",
		Status: statusOf(authEnabled(), false),
		Current: map[bool]string{true: "已开启", false: "未开启"}[authEnabled()],
		Recommended: "开启 (PANEL_REQUIRE_AUTH=1)",
		Desc: "面板 80 端口对公网开放，必须开启管理员登录鉴权。",
	})
	items = append(items, sshCheckItem{
		Key: "panel.firewall", Title: "防火墙规则集", Level: "medium",
		Status: statusOf(firewallTableActive(), false),
		Current: map[bool]string{true: "已生效", false: "未应用"}[firewallTableActive()],
		Recommended: "应用 nftables 规则",
		Desc: "通过防火墙模块限制公网暴露端口，仅开放必要服务。",
	})
	f2bInstalled, f2bActive := fail2banState()
	items = append(items, sshCheckItem{
		Key: "fail2ban", Title: "fail2ban 防护", Level: "low",
		Status: statusOf(f2bActive, f2bInstalled && !f2bActive),
		Current: map[bool]string{true: "运行中", false: map[bool]string{true: "已安装未运行", false: "未安装"}[f2bInstalled]}[f2bActive],
		Recommended: "按需安装并启用 sshd jail",
		Desc: "自动封禁反复登录失败的来源 IP；本模块不擅自安装软件包。",
	})
	return items
}

func statusOf(pass, warn bool) string {
	if pass {
		return "pass"
	}
	if warn {
		return "warn"
	}
	return "risk"
}

func securityScore(items []sshCheckItem) int {
	score := 100
	for _, it := range items {
		if it.Status == "risk" {
			score -= 18
		} else if it.Status == "warn" {
			score -= 7
		}
	}
	if score < 0 {
		score = 0
	}
	return score
}

func fail2banState() (bool, bool) {
	_, err := exec.LookPath("fail2ban-client")
	if err != nil {
		return false, false
	}
	out, err := exec.Command("systemctl", "is-active", "fail2ban").Output()
	return true, err == nil && strings.TrimSpace(string(out)) == "active"
}

func applySSHChanges(changes map[string]string, confirm bool) (string, string, error) {
	if len(changes) == 0 {
		return "", "", fmt.Errorf("没有需要修改的配置项")
	}
	raw := map[string]string{}
	for k, v := range changes {
		canonical := ""
		for _, key := range sshKeys {
			if strings.EqualFold(k, key) {
				canonical = key
				break
			}
		}
		if canonical == "" {
			return "", "", fmt.Errorf("不支持修改 SSH 配置项: %s", k)
		}
		fn := sshAllowedValues[canonical]
		if strings.TrimSpace(v) == "" || (fn != nil && !fn(strings.TrimSpace(v))) {
			return "", "", fmt.Errorf("配置项 %s 的值无效: %s", canonical, v)
		}
		raw[canonical] = strings.TrimSpace(v)
	}

	lines, current := parseSSHConfigLines()
	merged := map[string]string{}
	for k, v := range current {
		merged[k] = v
	}
	for k, v := range raw {
		merged[k] = v
	}
	highRisk := (raw["PasswordAuthentication"] == "no") || (raw["PermitRootLogin"] == "no")
	if highRisk && !confirm {
		return "", "", fmt.Errorf("该操作可能导致 SSH 失联，请确认后重试")
	}
	if raw["PasswordAuthentication"] == "no" {
		if !hasAuthorizedKeys() || merged["PubkeyAuthentication"] != "yes" {
			return "", "", fmt.Errorf("禁用密码认证前必须启用 PubkeyAuthentication=yes 且已在 /root/.ssh/authorized_keys 配置可用公钥")
		}
	}

	applied := map[string]bool{}
	outLines := make([]string, 0, len(lines)+len(raw))
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		replaced := false
		if trim != "" && !strings.HasPrefix(trim, "#") {
			fields := strings.Fields(trim)
			if len(fields) >= 2 {
				for k, v := range raw {
					if strings.EqualFold(fields[0], k) {
						if !applied[k] {
							outLines = append(outLines, k+" "+v)
							applied[k] = true
						} else {
							outLines = append(outLines, "# [panel disabled] "+line)
						}
						replaced = true
						break
					}
				}
			}
		}
		if !replaced {
			outLines = append(outLines, line)
		}
	}
	for k, v := range raw {
		if !applied[k] {
			outLines = append(outLines, k+" "+v)
		}
	}
	newContent := strings.Join(outLines, "\n") + "\n"

	tmp := "/etc/ssh/.sshd_config.panel.tmp"
	if err := os.WriteFile(tmp, []byte(newContent), 0600); err != nil {
		return "", "", fmt.Errorf("写入临时配置失败: %v", err)
	}
	defer func() { _ = os.Remove(tmp) }()
	if out, err := exec.Command("sshd", "-t", "-f", tmp).CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("sshd -t 配置校验失败: %s", strings.TrimSpace(string(out)))
	}

	backup := fmt.Sprintf("%s.bak.%s", sshConfigFile, time.Now().Format("20060102_150405"))
	orig, err := os.ReadFile(sshConfigFile)
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(backup, orig, 0600); err != nil {
		return "", "", fmt.Errorf("备份 sshd_config 失败: %v", err)
	}
	if err := os.WriteFile(sshConfigFile, []byte(newContent), 0600); err != nil {
		_ = os.WriteFile(sshConfigFile, orig, 0600)
		return "", "", fmt.Errorf("写入 sshd_config 失败: %v", err)
	}
	if out, err := exec.Command("systemctl", "reload", "ssh").CombinedOutput(); err != nil {
		_ = os.WriteFile(sshConfigFile, orig, 0600)
		_, _ = exec.Command("systemctl", "reload", "ssh").CombinedOutput()
		return "", "", fmt.Errorf("重载 SSH 失败已自动回滚: %s", strings.TrimSpace(string(out)))
	}
	warning := ""
	if _, ok := raw["Port"]; ok {
		warning = "SSH 端口已变更，请同步在防火墙模块放行新端口并保持当前会话不断开后再退出。"
	}
	return backup, warning, nil
}

func listSSHBackups() []string {
	files, _ := filepath.Glob(sshConfigFile + ".bak.*")
	sort.Sort(sort.Reverse(sort.StringSlice(files)))
	out := []string{}
	for _, f := range files {
		out = append(out, filepath.Base(f))
	}
	return out
}

func parseJournalRecords(maxLines int) []loginRecord {
	if maxLines <= 0 || maxLines > 2000 {
		maxLines = 500
	}
	cmd := exec.Command("journalctl", "-u", "ssh", "--no-pager", "-o", "json", "-n", strconv.Itoa(maxLines))
	out, err := cmd.Output()
	if err != nil {
		return []loginRecord{}
	}
	res := []loginRecord{}
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
	for scanner.Scan() {
		var entry struct {
			Message string `json:"MESSAGE"`
			Time    string `json:"__REALTIME_TIMESTAMP"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		msg := strings.TrimSpace(entry.Message)
		ts, _ := strconv.ParseInt(entry.Time, 10, 64)
		ts /= 1000 // 微秒 -> 毫秒
		rec := loginRecord{Time: ts, Message: msg}
		if m := reAccepted.FindStringSubmatch(msg); m != nil {
			rec.Result, rec.Method, rec.User, rec.IP = "success", m[1], m[2], m[3]
		} else if m := reFailed.FindStringSubmatch(msg); m != nil {
			rec.Result, rec.Method, rec.User, rec.IP = "failed", m[1], m[2], m[3]
		} else if m := reInvalid.FindStringSubmatch(msg); m != nil {
			rec.Result, rec.User, rec.IP = "invalid", m[1], m[2]
		} else {
			continue
		}
		res = append(res, rec)
	}
	for i, j := 0, len(res)-1; i < j; i, j = i+1, j-1 {
		res[i], res[j] = res[j], res[i]
	}
	return res
}

func loginStats(records []loginRecord) map[string]interface{} {
	success, failed, invalid := 0, 0, 0
	ipCount := map[string]int{}
	for _, r := range records {
		switch r.Result {
		case "success":
			success++
		case "failed":
			failed++
		case "invalid":
			invalid++
		}
		if r.IP != "" && r.Result != "success" {
			ipCount[r.IP]++
		}
	}
	type kv struct {
		IP    string `json:"ip"`
		Count int    `json:"count"`
	}
	top := []kv{}
	for ip, c := range ipCount {
		top = append(top, kv{ip, c})
	}
	sort.Slice(top, func(i, j int) bool { return top[i].Count > top[j].Count })
	if len(top) > 8 {
		top = top[:8]
	}
	return map[string]interface{}{
		"success": success, "failed": failed, "invalid": invalid, "topIPs": top,
	}
}

func fail2banInfo() map[string]interface{} {
	installed, active := fail2banState()
	info := map[string]interface{}{"installed": installed, "active": active, "jails": []interface{}{}}
	if !installed || !active {
		return info
	}
	out, err := exec.Command("fail2ban-client", "status").Output()
	if err != nil {
		return info
	}
	jails := []interface{}{}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "Jail list:") {
			continue
		}
		part := strings.SplitN(line, ":", 2)[1]
		for _, name := range strings.Split(part, ",") {
			name = strings.TrimSpace(name)
			if name == "" || !regexp.MustCompile(`^[a-zA-Z0-9_-]+$`).MatchString(name) {
				continue
			}
			item := map[string]interface{}{"name": name, "banned": []string{}, "total": 0}
			if sub, err := exec.Command("fail2ban-client", "status", name).Output(); err == nil {
				for _, sl := range strings.Split(string(sub), "\n") {
					if strings.Contains(sl, "Currently banned:") {
						n, _ := strconv.Atoi(strings.TrimSpace(strings.SplitN(sl, ":", 2)[1]))
						item["total"] = n
					}
					if strings.Contains(sl, "Banned IP list:") {
						ips := strings.Fields(strings.SplitN(sl, ":", 2)[1])
						item["banned"] = ips
					}
				}
			}
			jails = append(jails, item)
		}
	}
	info["jails"] = jails
	return info
}

func handleSecurity(w http.ResponseWriter, r *http.Request, fw *firewallManager) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	method := r.Method

	switch {
	case p == "security/overview" && method == http.MethodGet:
		items := securityChecks()
		records := parseJournalRecords(500)
		ok(w, map[string]interface{}{
			"score":        securityScore(items),
			"items":        items,
			"sshPort":      sshListenPort(),
			"pubkeyReady":  hasAuthorizedKeys(),
			"pubkeyCount":  countAuthorizedKeys(),
			"loginStats":   loginStats(records),
			"fail2ban":     fail2banInfo(),
			"sshBackups":   listSSHBackups(),
		})
	case p == "security/ssh-pubkeys" && method == http.MethodGet:
		handleSSHPubkeys(w, r)
	case p == "security/ssh-pubkey" && (method == http.MethodPost || method == http.MethodDelete):
		handleSSHPubkeys(w, r)
	case p == "security/ssh-config" && method == http.MethodGet:
		_, cfg := parseSSHConfigLines()
		labels := map[string]string{
			"Port": "SSH 端口", "PermitRootLogin": "root 登录",
			"PasswordAuthentication": "密码认证", "PubkeyAuthentication": "公钥认证",
			"PermitEmptyPasswords": "空密码登录", "MaxAuthTries": "最大认证次数",
			"AllowUsers": "允许登录用户", "UsePAM": "PAM 认证",
		}
		items := []map[string]interface{}{}
		for _, k := range sshKeys {
			items = append(items, map[string]interface{}{
				"key": k, "label": labels[k], "value": cfg[k],
				"recommended": sshRecommend(k),
			})
		}
		ok(w, map[string]interface{}{"items": items, "backups": listSSHBackups(), "pubkeyReady": hasAuthorizedKeys()})
	case p == "security/ssh-config" && method == http.MethodPut:
		var req struct {
			Changes map[string]string `json:"changes"`
			Confirm bool              `json:"confirm"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, "请求参数无效")
			return
		}
		backup, warning, err := applySSHChanges(req.Changes, req.Confirm)
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"backup": filepath.Base(backup), "warning": warning})
	case p == "security/ssh-harden" && method == http.MethodPost:
		var req struct {
			Item    string `json:"item"`
			Confirm bool   `json:"confirm"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, "请求参数无效")
			return
		}
		presets := map[string]map[string]string{
			"max_auth_tries":         {"MaxAuthTries": "3"},
			"permit_empty_passwords": {"PermitEmptyPasswords": "no"},
			"enable_pubkey":          {"PubkeyAuthentication": "yes"},
			"disable_root_password":  {"PermitRootLogin": "prohibit-password"},
			"disable_password":       {"PasswordAuthentication": "no"},
		}
		changes, okPreset := presets[req.Item]
		if !okPreset {
			fail(w, "未知的加固项")
			return
		}
		backup, warning, err := applySSHChanges(changes, req.Confirm)
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"backup": filepath.Base(backup), "warning": warning})
	case p == "security/ssh-rollback" && method == http.MethodPost:
		var req struct {
			Backup string `json:"backup"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, "请求参数无效")
			return
		}
		if !regexp.MustCompile(`^sshd_config\.bak\.\d{8}_\d{6}$`).MatchString(req.Backup) {
			fail(w, "备份文件名无效")
			return
		}
		src := filepath.Join("/etc/ssh", req.Backup)
		if out, err := exec.Command("sshd", "-t", "-f", src).CombinedOutput(); err != nil {
			fail(w, "备份配置校验失败: "+strings.TrimSpace(string(out)))
			return
		}
		b, err := os.ReadFile(src)
		if err != nil {
			fail(w, "读取备份失败")
			return
		}
		if err := os.WriteFile(sshConfigFile, b, 0600); err != nil {
			fail(w, "恢复配置失败")
			return
		}
		if out, err := exec.Command("systemctl", "reload", "ssh").CombinedOutput(); err != nil {
			fail(w, "重载 SSH 失败: "+strings.TrimSpace(string(out)))
			return
		}
		ok(w, true)
	case p == "security/login-records" && method == http.MethodGet:
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		all := parseJournalRecords(500)
		result := q.Get("result")
		ipFilter := strings.TrimSpace(q.Get("ip"))
		items := []loginRecord{}
		for _, rec := range all {
			if result != "" && result != "all" && rec.Result != result {
				continue
			}
			if ipFilter != "" && !strings.Contains(rec.IP, ipFilter) {
				continue
			}
			items = append(items, rec)
		}
		if limit > 0 && len(items) > limit {
			items = items[:limit]
		}
		if len(items) > 200 {
			items = items[:200]
		}
		ok(w, map[string]interface{}{"items": items, "stats": loginStats(all), "total": len(items)})
	case p == "security/fail2ban" && method == http.MethodGet:
		ok(w, fail2banInfo())
	case p == "security/block-ip" && method == http.MethodPost:
		fw.addBlockIP(w, r)
	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}

func sshRecommend(key string) string {
	switch key {
	case "Port":
		return "22 或自定义高位端口（需同步防火墙）"
	case "PermitRootLogin":
		return "no / prohibit-password"
	case "PasswordAuthentication":
		return "no（先配置公钥）"
	case "PubkeyAuthentication":
		return "yes"
	case "PermitEmptyPasswords":
		return "no"
	case "MaxAuthTries":
		return "3"
	case "AllowUsers":
		return "按实际管理员限制"
	case "UsePAM":
		return "yes"
	}
	return ""
}
