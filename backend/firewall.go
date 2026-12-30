package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	firewallStateFile = "/opt/panel-go/data/firewall_state.json"
	firewallSnapDir   = "/opt/panel-go/data/firewall_snapshots"
	firewallTable     = "inet panel_fw"
)

type firewallRule struct {
	ID        string `json:"id"`
	Port      string `json:"port"`
	Protocol  string `json:"protocol"`
	Src       string `json:"src"`
	Action    string `json:"action"`
	Enabled   bool   `json:"enabled"`
	Remark    string `json:"remark"`
	Builtin   bool   `json:"builtin"`
	CreatedAt int64  `json:"createdAt"`
}

type firewallState struct {
	Policy    string         `json:"policy"`
	Rules     []firewallRule `json:"rules"`
	AppliedAt int64          `json:"appliedAt"`
}

type listeningPort struct {
	Port    string `json:"port"`
	Bind    string `json:"bind"`
	Process string `json:"process"`
	Public  bool   `json:"public"`
	Blocked bool   `json:"blocked"`
}

func portMatchesRule(port, rulePort string) bool {
	if rulePort == "" || rulePort == port {
		return true
	}
	parts := strings.FieldsFunc(rulePort, func(c rune) bool { return c == ':' || c == '-' })
	if len(parts) != 2 {
		return false
	}
	a, err1 := strconv.Atoi(parts[0])
	b, err2 := strconv.Atoi(parts[1])
	n, err3 := strconv.Atoi(port)
	return err1 == nil && err2 == nil && err3 == nil && n >= a && n <= b
}

type firewallManager struct {
	mu    sync.Mutex
	state firewallState
}

func sshListenPort() string {
	b, err := os.ReadFile("/etc/ssh/sshd_config")
	if err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 2 && strings.EqualFold(fields[0], "Port") {
				if n, err := strconv.Atoi(fields[1]); err == nil && n > 0 && n < 65536 {
					return strconv.Itoa(n)
				}
			}
		}
	}
	return "22"
}

func newFirewallManager() *firewallManager {
	m := &firewallManager{}
	if b, err := os.ReadFile(firewallStateFile); err == nil {
		_ = json.Unmarshal(b, &m.state)
	}
	if m.state.Policy != "accept" && m.state.Policy != "drop" {
		m.state.Policy = "accept"
	}
	if m.state.Rules == nil {
		m.state.Rules = []firewallRule{}
	}
	// 确保 SSH 保护规则始终存在
	sshPort := sshListenPort()
	found := false
	for _, r := range m.state.Rules {
		if r.Builtin && r.Protocol == "tcp" && r.Port == sshPort {
			found = true
			break
		}
	}
	if !found {
		m.state.Rules = append([]firewallRule{{
			ID:        "builtin-ssh",
			Port:      sshPort,
			Protocol:  "tcp",
			Src:       "0.0.0.0/0",
			Action:    "accept",
			Enabled:   true,
			Remark:    "SSH 端口保护（系统自动维护，禁止删除或禁用）",
			Builtin:   true,
			CreatedAt: time.Now().UnixMilli(),
		}}, m.state.Rules...)
		m.saveLocked()
	}
	_ = os.MkdirAll(firewallSnapDir, 0700)
	return m
}

func (m *firewallManager) saveLocked() {
	b, _ := json.MarshalIndent(m.state, "", "  ")
	_ = os.WriteFile(firewallStateFile, b, 0600)
}

func firewallToolAvailable() bool {
	_, err := exec.LookPath("nft")
	return err == nil
}

func firewallTableActive() bool {
	if !firewallToolAvailable() {
		return false
	}
	out, err := exec.Command("nft", "list", "table", firewallTable).CombinedOutput()
	return err == nil && strings.Contains(string(out), "table inet panel_fw")
}

var portRangeRe = regexp.MustCompile(`^\d{1,5}([:-]\d{1,5})?$`)

func validateFirewallRule(r *firewallRule) error {
	if r.Protocol == "" {
		r.Protocol = "tcp"
	}
	if r.Action == "" {
		r.Action = "accept"
	}
	if r.Src == "" {
		r.Src = "0.0.0.0/0"
	}
	if r.Protocol != "tcp" && r.Protocol != "udp" && r.Protocol != "all" && r.Protocol != "icmp" {
		return fmt.Errorf("协议仅支持 tcp / udp / icmp / all")
	}
	if r.Action != "accept" && r.Action != "drop" {
		return fmt.Errorf("动作仅支持 accept / drop")
	}
	if r.Protocol != "icmp" && r.Protocol != "all" {
		port := strings.TrimSpace(r.Port)
		if port == "" {
			return fmt.Errorf("请填写端口或端口范围（如 80、8000:8100）")
		}
		if !portRangeRe.MatchString(port) {
			return fmt.Errorf("端口格式无效")
		}
		parts := strings.FieldsFunc(port, func(c rune) bool { return c == ':' || c == '-' })
		for _, ps := range parts {
			n, err := strconv.Atoi(ps)
			if err != nil || n < 1 || n > 65535 {
				return fmt.Errorf("端口超出 1-65535 范围")
			}
		}
		if len(parts) == 2 {
			a, _ := strconv.Atoi(parts[0])
			b, _ := strconv.Atoi(parts[1])
			if a > b {
				return fmt.Errorf("端口范围起始值不能大于结束值")
			}
		}
		r.Port = port
	} else {
		r.Port = ""
	}
	src := strings.TrimSpace(r.Src)
	if strings.Contains(src, "/") {
		if _, _, err := net.ParseCIDR(src); err != nil {
			return fmt.Errorf("来源 CIDR 格式无效")
		}
	} else if net.ParseIP(src) == nil {
		return fmt.Errorf("来源 IP 格式无效")
	}
	r.Src = src
	return nil
}

func nftComment(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c == '"' || c == '\\' || c == '\n' || c == '\r' {
			b.WriteRune(' ')
		} else {
			b.WriteRune(c)
		}
	}
	if len([]rune(b.String())) > 80 {
		return string([]rune(b.String())[:80])
	}
	return b.String()
}

func (m *firewallManager) renderRuleset(policy string) string {
	var b strings.Builder
	// 先声明并清空本模块的表，再原子重建，避免 nft -f 对已有链反复追加规则
	b.WriteString("table inet panel_fw\n")
	b.WriteString("flush table inet panel_fw\n")
	b.WriteString("table inet panel_fw {\n")
	b.WriteString("\tchain input {\n")
	fmt.Fprintf(&b, "\t\ttype filter hook input priority 0; policy %s;\n", policy)
	b.WriteString("\t\tiif \"lo\" accept\n")
	b.WriteString("\t\tct state established,related accept\n")
	for _, r := range m.state.Rules {
		if !r.Enabled {
			continue
		}
		var parts []string
		if strings.Contains(r.Src, ":") {
			parts = append(parts, "ip6 saddr "+r.Src)
		} else if r.Src != "0.0.0.0/0" {
			parts = append(parts, "ip saddr "+r.Src)
		}
		if r.Protocol == "icmp" {
			parts = append(parts, "meta l4proto icmp")
		} else if r.Protocol == "all" {
			// 不追加传输层条件
		} else {
			proto := r.Protocol
			port := strings.Replace(r.Port, ":", "-", 1)
			parts = append(parts, proto+" dport "+port)
		}
		parts = append(parts, r.Action)
		remark := r.Remark
		if r.Builtin {
			remark = "panel_ssh_protect"
		}
		if remark != "" {
			parts = append(parts, "comment \""+nftComment(remark)+"\"")
		}
		b.WriteString("\t\t" + strings.Join(parts, " ") + "\n")
	}
	b.WriteString("\t}\n}\n")
	return b.String()
}

func (m *firewallManager) snapshot() (string, error) {
	_ = os.MkdirAll(firewallSnapDir, 0700)
	name := time.Now().Format("20060102_150405.000") + ".nft"
	out, err := exec.Command("nft", "list", "ruleset").Output()
	if err != nil {
		return "", err
	}
	path := filepath.Join(firewallSnapDir, name)
	if err := os.WriteFile(path, out, 0600); err != nil {
		return "", err
	}
	return name, nil
}

func (m *firewallManager) applyLocked(policy string) (string, error) {
	if !firewallToolAvailable() {
		return "", fmt.Errorf("系统未安装 nftables，无法应用规则")
	}
	if policy != "accept" && policy != "drop" {
		return "", fmt.Errorf("默认策略仅支持 accept / drop")
	}
	if policy == "drop" {
		sshPort := sshListenPort()
		protected := false
		for _, r := range m.state.Rules {
			if r.Builtin && r.Enabled && r.Port == sshPort && r.Action == "accept" {
				protected = true
				break
			}
		}
		if !protected {
			return "", fmt.Errorf("缺少 SSH 端口 %s 的放行保护规则，拒绝启用默认 drop", sshPort)
		}
	}
	snap, err := m.snapshot()
	if err != nil {
		return "", fmt.Errorf("保存当前规则快照失败: %v", err)
	}
	content := m.renderRuleset(policy)
	tmp := filepath.Join(firewallSnapDir, ".pending.nft")
	if err := os.WriteFile(tmp, []byte(content), 0600); err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp) }()
	if out, err := exec.Command("nft", "--check", "-f", tmp).CombinedOutput(); err != nil {
		return "", fmt.Errorf("规则校验失败: %s", strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("nft", "-f", tmp).CombinedOutput(); err != nil {
		return "", fmt.Errorf("规则应用失败: %s", strings.TrimSpace(string(out)))
	}
	m.state.Policy = policy
	m.state.AppliedAt = time.Now().UnixMilli()
	m.saveLocked()
	return snap, nil
}

// 供 Docker 容器端口发布时幂等放行，仅追加 accept 规则，不改变默认策略。
func (m *firewallManager) ensureAllowPort(port, proto, remark string) (bool, error) {
	if proto != "tcp" && proto != "udp" {
		return false, fmt.Errorf("协议仅支持 tcp / udp")
	}
	if _, err := strconv.Atoi(port); err != nil {
		return false, fmt.Errorf("端口无效")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.state.Rules {
		if r.Enabled && r.Action == "accept" && r.Port == port && r.Protocol == proto && r.Src == "0.0.0.0/0" {
			return false, nil
		}
	}
	rule := firewallRule{
		ID:        newToken()[:12],
		Port:      port,
		Protocol:  proto,
		Src:       "0.0.0.0/0",
		Action:    "accept",
		Enabled:   true,
		Remark:    remark,
		CreatedAt: time.Now().UnixMilli(),
	}
	if err := validateFirewallRule(&rule); err != nil {
		return false, err
	}
	m.state.Rules = append(m.state.Rules, rule)
	if m.state.AppliedAt > 0 {
		if _, err := m.applyLocked(m.state.Policy); err != nil {
			m.state.Rules = m.state.Rules[:len(m.state.Rules)-1]
			m.saveLocked()
			return false, err
		}
	} else {
		m.saveLocked()
	}
	return true, nil
}

func listSnapshots() []string {
	entries, err := os.ReadDir(firewallSnapDir)
	if err != nil {
		return []string{}
	}
	out := []string{}
	for i := len(entries) - 1; i >= 0; i-- {
		if !entries[i].IsDir() && strings.HasSuffix(entries[i].Name(), ".nft") && !strings.HasPrefix(entries[i].Name(), ".") {
			out = append(out, entries[i].Name())
		}
	}
	return out
}

func getListeningPorts() []listeningPort {
	out, err := exec.Command("ss", "-tlnp").Output()
	if err != nil {
		return []listeningPort{}
	}
	res := []listeningPort{}
	seen := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[0] != "LISTEN" {
			continue
		}
		local := fields[3]
		idx := strings.LastIndex(local, ":")
		if idx < 0 {
			continue
		}
		port := local[idx+1:]
		bind := local[:idx]
		proc := ""
		if len(fields) >= 6 {
			proc = fields[5]
			if start := strings.Index(proc, `("`); start >= 0 {
				if end := strings.Index(proc[start+2:], `"`); end > 0 {
					proc = proc[start+2 : start+2+end]
				}
			}
		}
		key := bind + ":" + port
		if seen[key] {
			continue
		}
		seen[key] = true
		res = append(res, listeningPort{
			Port:    port,
			Bind:    bind,
			Process: proc,
			Public:  bind == "0.0.0.0" || bind == "*" || bind == "[::]",
		})
	}
	return res
}

func (m *firewallManager) status() map[string]interface{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	ports := getListeningPorts()
	public := []listeningPort{}
	for _, p := range ports {
		if !p.Public {
			continue
		}
		for _, rule := range m.state.Rules {
			if !rule.Enabled || rule.Action != "drop" || rule.Src != "0.0.0.0/0" {
				continue
			}
			if (rule.Protocol == "all" || rule.Protocol == "tcp") && portMatchesRule(p.Port, rule.Port) {
				p.Blocked = true
				break
			}
		}
		public = append(public, p)
	}
	return map[string]interface{}{
		"available":   firewallToolAvailable(),
		"tableActive": firewallTableActive(),
		"policy":      m.state.Policy,
		"ruleCount":   len(m.state.Rules),
		"sshPort":     sshListenPort(),
		"listening":   public,
		"appliedAt":   m.state.AppliedAt,
		"snapshots":   listSnapshots(),
	}
}

func (m *firewallManager) handle(w http.ResponseWriter, r *http.Request) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	seg := strings.Split(p, "/")
	method := r.Method

	if !firewallToolAvailable() {
		fail(w, "系统未安装 nftables，防火墙模块不可用")
		return
	}

	switch {
	case p == "firewall/status" && method == http.MethodGet:
		ok(w, m.status())
	case p == "firewall/rules" && method == http.MethodGet:
		m.mu.Lock()
		ok(w, map[string]interface{}{"items": m.state.Rules, "policy": m.state.Policy, "appliedAt": m.state.AppliedAt})
		m.mu.Unlock()
	case p == "firewall/rules" && method == http.MethodPost:
		var rule firewallRule
		if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
			fail(w, "请求参数无效")
			return
		}
		if rule.Builtin {
			fail(w, "禁止手动创建内置保护规则")
			return
		}
		if err := validateFirewallRule(&rule); err != nil {
			fail(w, err.Error())
			return
		}
		rule.ID = newToken()[:12]
		rule.Enabled = true
		rule.CreatedAt = time.Now().UnixMilli()
		m.mu.Lock()
		m.state.Rules = append(m.state.Rules, rule)
		m.saveLocked()
		m.mu.Unlock()
		ok(w, rule)
	case len(seg) == 3 && seg[0] == "firewall" && seg[1] == "rules" && method == http.MethodPut:
		var input firewallRule
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			fail(w, "请求参数无效")
			return
		}
		input.ID = seg[2]
		m.mu.Lock()
		defer m.mu.Unlock()
		idx := -1
		for i, item := range m.state.Rules {
			if item.ID == seg[2] {
				idx = i
				break
			}
		}
		if idx < 0 {
			fail(w, "规则不存在")
			return
		}
		old := m.state.Rules[idx]
		if old.Builtin {
			m.state.Rules[idx].Remark = input.Remark
		} else {
			if err := validateFirewallRule(&input); err != nil {
				fail(w, err.Error())
				return
			}
			input.Builtin = false
			input.CreatedAt = old.CreatedAt
			m.state.Rules[idx] = input
		}
		m.saveLocked()
		ok(w, m.state.Rules[idx])
	case len(seg) == 3 && seg[0] == "firewall" && seg[1] == "rules" && method == http.MethodDelete:
		m.mu.Lock()
		defer m.mu.Unlock()
		idx := -1
		for i, item := range m.state.Rules {
			if item.ID == seg[2] {
				idx = i
				break
			}
		}
		if idx < 0 {
			fail(w, "规则不存在")
			return
		}
		if m.state.Rules[idx].Builtin {
			fail(w, "内置 SSH 保护规则禁止删除")
			return
		}
		m.state.Rules = append(m.state.Rules[:idx], m.state.Rules[idx+1:]...)
		m.saveLocked()
		ok(w, true)
	case p == "firewall/preview" && method == http.MethodGet:
		policy := r.URL.Query().Get("policy")
		m.mu.Lock()
		if policy != "accept" && policy != "drop" {
			policy = m.state.Policy
		}
		ruleset := m.renderRuleset(policy)
		m.mu.Unlock()
		ok(w, map[string]interface{}{"policy": policy, "ruleset": ruleset})
	case p == "firewall/apply" && method == http.MethodPost:
		var req struct {
			Policy string `json:"policy"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, "请求参数无效")
			return
		}
		m.mu.Lock()
		snap, err := m.applyLocked(req.Policy)
		m.mu.Unlock()
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"policy": req.Policy, "snapshot": snap, "appliedAt": time.Now().UnixMilli()})
	case p == "firewall/rollback" && method == http.MethodPost:
		var req struct {
			Snapshot string `json:"snapshot"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Snapshot == "" {
			fail(w, "请选择要回滚的快照")
			return
		}
		if strings.ContainsAny(req.Snapshot, "/\\") || !strings.HasSuffix(req.Snapshot, ".nft") {
			fail(w, "快照名称无效")
			return
		}
		path := filepath.Join(firewallSnapDir, req.Snapshot)
		snapBytes, err := os.ReadFile(path)
		if err != nil {
			fail(w, "快照不存在")
			return
		}
		// 先清空本模块表再原子加载快照，避免规则重复累积
		rollbackScript := "table inet panel_fw\nflush table inet panel_fw\n" + string(snapBytes)
		tmp := filepath.Join(firewallSnapDir, ".rollback.nft")
		if err := os.WriteFile(tmp, []byte(rollbackScript), 0600); err != nil {
			fail(w, "写入回滚脚本失败")
			return
		}
		defer func() { _ = os.Remove(tmp) }()
		if out, err := exec.Command("nft", "--check", "-f", tmp).CombinedOutput(); err != nil {
			fail(w, "快照校验失败: "+strings.TrimSpace(string(out)))
			return
		}
		if out, err := exec.Command("nft", "-f", tmp).CombinedOutput(); err != nil {
			fail(w, "快照恢复失败: "+strings.TrimSpace(string(out)))
			return
		}
		policy := "accept"
		if strings.Contains(string(snapBytes), "policy drop;") {
			policy = "drop"
		}
		m.mu.Lock()
		m.state.Policy = policy
		m.state.AppliedAt = time.Now().UnixMilli()
		m.saveLocked()
		m.mu.Unlock()
		ok(w, true)
	case p == "firewall/snapshots" && method == http.MethodGet:
		ok(w, map[string]interface{}{"items": listSnapshots()})
	case p == "firewall/block-ip" && method == http.MethodPost:
		m.addBlockIP(w, r)
	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}

func (m *firewallManager) addBlockIP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP     string `json:"ip"`
		Action string `json:"action"`
		Remark string `json:"remark"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		fail(w, "请求参数无效")
		return
	}
	ip := strings.TrimSpace(req.IP)
	if ip == "" {
		fail(w, "请填写 IP 或 CIDR")
		return
	}
	clientIP := authClientIP(r)
	if ip == clientIP || strings.HasPrefix(ip, clientIP+"/") {
		fail(w, "禁止封禁当前登录来源 IP，以免面板失联")
		return
	}
	action := req.Action
	if action == "" {
		action = "drop"
	}
	remark := req.Remark
	if remark == "" {
		remark = "安全模块快捷封禁 " + ip
	}
	rule := firewallRule{
		ID: newToken()[:12], Port: "", Protocol: "all", Src: ip,
		Action: action, Enabled: true, Remark: remark, CreatedAt: time.Now().UnixMilli(),
	}
	if err := validateFirewallRule(&rule); err != nil {
		fail(w, err.Error())
		return
	}
	m.mu.Lock()
	m.state.Rules = append(m.state.Rules, rule)
	m.saveLocked()
	m.mu.Unlock()
	ok(w, rule)
}
