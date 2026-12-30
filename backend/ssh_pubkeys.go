package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
)

const (
	rootSSHDir            = "/root/.ssh"
	rootAuthorizedKeys    = "/root/.ssh/authorized_keys"
	rootAuthorizedKeysTmp = "/root/.ssh/.authorized_keys.panel.tmp"
)

var sshPubkeyTypeRe = regexp.MustCompile(`^(ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp256|ecdsa-sha2-nistp384|ecdsa-sha2-nistp521|sk-ssh-ed25519@openssh\.com|sk-ecdsa-sha2-nistp256@openssh\.com)$`)

type sshPubkeyView struct {
	Index       int    `json:"index"`
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
	Comment     string `json:"comment"`
}

type sshPubkeyParsed struct {
	line        string
	dedupKey    string
	fingerprint string
	keyType     string
	comment     string
}

func parseAuthorizedKeyLine(line string) (sshPubkeyParsed, error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.ContainsAny(line, "\r\n\x00") {
		return sshPubkeyParsed{}, fmt.Errorf("公钥必须是单行有效内容")
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return sshPubkeyParsed{}, fmt.Errorf("公钥格式无效，应形如 ssh-ed25519 AAAAC3... 备注")
	}
	if !sshPubkeyTypeRe.MatchString(fields[0]) {
		return sshPubkeyParsed{}, fmt.Errorf("不支持的公钥算法：%s", fields[0])
	}
	blob, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil || len(blob) < 8 || base64.StdEncoding.EncodeToString(blob) != fields[1] {
		return sshPubkeyParsed{}, fmt.Errorf("公钥密钥体 base64 无效")
	}
	comment := ""
	if len(fields) > 2 {
		comment = strings.Join(fields[2:], " ")
	}
	sum := sha256.Sum256(blob)
	normalizedLine := fields[0] + " " + fields[1]
	if comment != "" {
		normalizedLine += " " + comment
	}
	return sshPubkeyParsed{
		line:        normalizedLine,
		dedupKey:    fields[0] + " " + fields[1],
		fingerprint: "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]),
		keyType:     fields[0],
		comment:     comment,
	}, nil
}

func readAuthorizedKeys() ([]string, []sshPubkeyParsed, error) {
	b, err := os.ReadFile(rootAuthorizedKeys)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, fmt.Errorf("读取 authorized_keys 失败: %v", err)
	}
	lines := []string{}
	parsed := []sshPubkeyParsed{}
	text := strings.TrimRight(string(b), "\r\n")
	if text == "" {
		return lines, parsed, nil
	}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, "\r")
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			lines = append(lines, line)
			continue
		}
		p, err := parseAuthorizedKeyLine(trim)
		if err != nil {
			lines = append(lines, line)
			continue
		}
		lines = append(lines, p.line)
		parsed = append(parsed, p)
	}
	return lines, parsed, nil
}

func writeAuthorizedKeys(lines []string) error {
	if err := os.MkdirAll(rootSSHDir, 0700); err != nil {
		return fmt.Errorf("创建 .ssh 目录失败: %v", err)
	}
	if err := os.Chmod(rootSSHDir, 0700); err != nil {
		return fmt.Errorf("修正 .ssh 目录权限失败: %v", err)
	}
	content := ""
	if len(lines) > 0 {
		content = strings.Join(lines, "\n") + "\n"
	}
	if err := os.WriteFile(rootAuthorizedKeysTmp, []byte(content), 0600); err != nil {
		return fmt.Errorf("写入临时文件失败: %v", err)
	}
	if err := os.Chmod(rootAuthorizedKeysTmp, 0600); err != nil {
		_ = os.Remove(rootAuthorizedKeysTmp)
		return fmt.Errorf("修正临时文件权限失败: %v", err)
	}
	if err := os.Rename(rootAuthorizedKeysTmp, rootAuthorizedKeys); err != nil {
		_ = os.Remove(rootAuthorizedKeysTmp)
		return fmt.Errorf("更新 authorized_keys 失败: %v", err)
	}
	return nil
}

func sshPubkeyViews(parsed []sshPubkeyParsed) []sshPubkeyView {
	items := make([]sshPubkeyView, 0, len(parsed))
	for i, p := range parsed {
		items = append(items, sshPubkeyView{
			Index:       i + 1,
			Type:        p.keyType,
			Fingerprint: p.fingerprint,
			Comment:     p.comment,
		})
	}
	return items
}

func handleSSHPubkeys(w http.ResponseWriter, r *http.Request) {
	method := r.Method
	if method != http.MethodGet && method != http.MethodPost && method != http.MethodDelete {
		fail(w, "接口不存在: "+method+" /api/"+strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/"))
		return
	}
	lines, parsed, err := readAuthorizedKeys()
	if err != nil {
		fail(w, err.Error())
		return
	}

	switch method {
	case http.MethodGet:
		ok(w, map[string]interface{}{"items": sshPubkeyViews(parsed), "count": len(parsed), "ready": len(parsed) > 0})
	case http.MethodPost:
		var req struct {
			Pubkey string `json:"pubkey"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, "请求参数无效")
			return
		}
		entry, err := parseAuthorizedKeyLine(req.Pubkey)
		if err != nil {
			fail(w, err.Error())
			return
		}
		for _, existing := range parsed {
			if existing.dedupKey == entry.dedupKey {
				fail(w, "该公钥已存在，无需重复添加")
				return
			}
		}
		lines = append(lines, entry.line)
		if err := writeAuthorizedKeys(lines); err != nil {
			fail(w, err.Error())
			return
		}
		_, updated, _ := readAuthorizedKeys()
		ok(w, map[string]interface{}{
			"added":       true,
			"fingerprint": entry.fingerprint,
			"count":       len(updated),
			"items":       sshPubkeyViews(updated),
		})
	case http.MethodDelete:
		var req struct {
			Fingerprint string `json:"fingerprint"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, "请求参数无效")
			return
		}
		fp := strings.TrimSpace(req.Fingerprint)
		if !strings.HasPrefix(fp, "SHA256:") || len(fp) < 20 || strings.ContainsAny(fp, "\r\n") {
			fail(w, "公钥指纹无效")
			return
		}
		kept := []string{}
		removed := false
		for _, line := range lines {
			trim := strings.TrimSpace(line)
			if trim == "" || strings.HasPrefix(trim, "#") {
				kept = append(kept, line)
				continue
			}
			p, perr := parseAuthorizedKeyLine(trim)
			if perr == nil && p.fingerprint == fp {
				removed = true
				continue
			}
			kept = append(kept, line)
		}
		if !removed {
			fail(w, "未找到指定指纹的公钥")
			return
		}
		remaining := parseAuthorizedKeyLines(kept)
		if len(remaining) == 0 {
			_, cfg := parseSSHConfigLines()
			if cfg["PasswordAuthentication"] == "no" {
				fail(w, "SSH 密码认证已关闭，禁止删除最后一把公钥以免失联")
				return
			}
		}
		if err := writeAuthorizedKeys(kept); err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"removed": true, "count": len(remaining), "items": sshPubkeyViews(remaining)})
	}
}

func countAuthorizedKeys() int {
	_, parsed, err := readAuthorizedKeys()
	if err != nil {
		return 0
	}
	return len(parsed)
}

func parseAuthorizedKeyLines(lines []string) []sshPubkeyParsed {
	parsed := []sshPubkeyParsed{}
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		p, err := parseAuthorizedKeyLine(trim)
		if err != nil {
			continue
		}
		parsed = append(parsed, p)
	}
	return parsed
}
