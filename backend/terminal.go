package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	terminalHostsDir    = "/opt/panel-go/data"
	terminalHostsFile   = "/opt/panel-go/data/terminal_hosts.json"
	terminalRecordsFile = "/opt/panel-go/data/terminal_records.json"
	terminalKeyFile     = "/opt/panel-go/data/.terminal_key"
	terminalKnownHosts  = "/opt/panel-go/data/terminal_known_hosts"
	maxTermRecordBytes  = 2 << 20
	maxTermRecords      = 60
)

type terminalHost struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Auth        string `json:"auth"`
	Secret      string `json:"secret,omitempty"`
	Passphrase  string `json:"passphrase,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Remark      string `json:"remark,omitempty"`
	UpdatedAt   int64  `json:"updated_at,omitempty"`
}

type terminalPublicHost struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Auth        string `json:"auth"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Remark      string `json:"remark,omitempty"`
	UpdatedAt   int64  `json:"updated_at,omitempty"`
}

type terminalHostStore struct {
	mu    sync.Mutex
	items []terminalHost
}

type terminalRecord struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	At     int64  `json:"at"`
	Output string `json:"output"`
	Size   int    `json:"size"`
}

type terminalRecordStore struct {
	mu    sync.Mutex
	items []terminalRecord
}

type terminalAuthMsg struct {
	Type      string `json:"type"`
	Token     string `json:"token"`
	Cols      int    `json:"cols"`
	Rows      int    `json:"rows"`
	Record    bool   `json:"record"`
	Directory string `json:"directory"`
	SSH       *struct {
		HostID      string `json:"host_id"`
		Host        string `json:"host"`
		Port        int    `json:"port"`
		User        string `json:"user"`
		Password    string `json:"password"`
		PrivateKey  string `json:"private_key"`
		Passphrase  string `json:"passphrase"`
		Fingerprint string `json:"fingerprint"`
	} `json:"ssh"`
}

type terminalControlMsg struct {
	Type string `json:"type"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

type terminalWinsize struct {
	Row    uint16
	Col    uint16
	Xpixel uint16
	Ypixel uint16
}

type ptyProcess struct {
	ptmx *os.File
	cmd  *exec.Cmd
	done chan struct{}
	once sync.Once
}

func terminalKey() ([]byte, error) {
	if b, err := os.ReadFile(terminalKeyFile); err == nil && len(b) == 32 {
		return b, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(terminalHostsDir, 0700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(terminalKeyFile, key, 0600); err != nil {
		return nil, err
	}
	return key, nil
}

func terminalSeal(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	key, err := terminalKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil)), nil
}

func terminalOpen(cipherText string) (string, error) {
	if cipherText == "" {
		return "", nil
	}
	key, err := terminalKey()
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(cipherText)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("无效的加密凭据")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func newTerminalHostStore() (*terminalHostStore, error) {
	s := &terminalHostStore{}
	b, err := os.ReadFile(terminalHostsFile)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		return s, nil
	}
	var items []terminalHost
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	s.items = items
	return s, nil
}

func (s *terminalHostStore) persist() error {
	b, err := json.MarshalIndent(s.items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(terminalHostsFile, b, 0600)
}

func (s *terminalHostStore) publicList() []terminalPublicHost {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]terminalPublicHost, 0, len(s.items))
	for _, h := range s.items {
		out = append(out, terminalPublicHost{
			ID: h.ID, Name: h.Name, Host: h.Host, Port: h.Port,
			Username: h.Username, Auth: h.Auth, Fingerprint: h.Fingerprint,
			Remark: h.Remark, UpdatedAt: h.UpdatedAt,
		})
	}
	return out
}

func (s *terminalHostStore) save(h terminalHost) (terminalPublicHost, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(h.Host) == "" || strings.TrimSpace(h.Username) == "" {
		return terminalPublicHost{}, errors.New("请填写主机地址和用户名")
	}
	if h.Port <= 0 || h.Port > 65535 {
		h.Port = 22
	}
	if h.Auth != "key" {
		h.Auth = "password"
	}
	if h.ID == "" {
		h.ID = strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	secret, err := terminalSeal(strings.TrimSpace(h.Secret))
	if err != nil {
		return terminalPublicHost{}, err
	}
	passphrase, err := terminalSeal(strings.TrimSpace(h.Passphrase))
	if err != nil {
		return terminalPublicHost{}, err
	}
	found := -1
	for i := range s.items {
		if s.items[i].ID == h.ID {
			found = i
			break
		}
	}
	if found >= 0 {
		old := s.items[found]
		if secret == "" {
			secret = old.Secret
		}
		if passphrase == "" {
			passphrase = old.Passphrase
		}
		h.Secret = secret
		h.Passphrase = passphrase
		s.items[found] = h
	} else {
		h.Secret = secret
		h.Passphrase = passphrase
		s.items = append(s.items, h)
	}
	h.UpdatedAt = time.Now().UnixMilli()
	if err := s.persist(); err != nil {
		return terminalPublicHost{}, err
	}
	return terminalPublicHost{
		ID: h.ID, Name: h.Name, Host: h.Host, Port: h.Port,
		Username: h.Username, Auth: h.Auth, Fingerprint: h.Fingerprint,
		Remark: h.Remark, UpdatedAt: h.UpdatedAt,
	}, nil
}

func (s *terminalHostStore) delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.items[:0]
	for _, h := range s.items {
		if h.ID != id {
			out = append(out, h)
		}
	}
	s.items = out
	return s.persist()
}

func (s *terminalHostStore) getSecrets(id string) (terminalHost, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.items {
		if h.ID == id {
			secret, err := terminalOpen(h.Secret)
			if err == nil {
				h.Secret = secret
			} else {
				h.Secret = ""
			}
			pp, err := terminalOpen(h.Passphrase)
			if err == nil {
				h.Passphrase = pp
			} else {
				h.Passphrase = ""
			}
			return h, true
		}
	}
	return terminalHost{}, false
}

func newTerminalRecordStore() (*terminalRecordStore, error) {
	s := &terminalRecordStore{}
	b, err := os.ReadFile(terminalRecordsFile)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		return s, nil
	}
	var items []terminalRecord
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	s.items = items
	return s, nil
}

func (s *terminalRecordStore) add(name string, output []byte) error {
	if len(output) == 0 {
		return nil
	}
	rec := terminalRecord{
		ID:     strconv.FormatInt(time.Now().UnixNano(), 10),
		Name:   name,
		At:     time.Now().UnixMilli(),
		Output: base64.StdEncoding.EncodeToString(output),
		Size:   len(output),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, rec)
	if len(s.items) > maxTermRecords {
		s.items = s.items[len(s.items)-maxTermRecords:]
	}
	b, err := json.Marshal(s.items)
	if err != nil {
		return err
	}
	return os.WriteFile(terminalRecordsFile, b, 0600)
}

func (s *terminalRecordStore) list() []terminalRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]terminalRecord{}, s.items...)
}

func probeSSHFingerprints(host string, port int) ([]string, error) {
	if port <= 0 {
		port = 22
	}
	if !isSafeSSHHost(host) {
		return nil, errors.New("主机地址不合法")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ssh-keyscan", "-T", "6", "-p", strconv.Itoa(port), host)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("无法读取主机指纹：%v", err)
	}
	lines := make([]string, 0)
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return nil, errors.New("主机未返回 SSH 公钥")
	}
	cmd2 := exec.CommandContext(ctx, "ssh-keygen", "-lf", "-")
	cmd2.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	info, err := cmd2.Output()
	if err != nil {
		return nil, fmt.Errorf("解析主机指纹失败：%v", err)
	}
	fps := make([]string, 0)
	preferred := ""
	for _, line := range strings.Split(string(info), "\n") {
		fields := strings.Fields(line)
		for i, f := range fields {
			if strings.HasPrefix(f, "SHA256:") {
				fps = append(fps, f)
				if strings.Contains(line, "(ED25519)") && i >= 1 {
					preferred = f
				}
				break
			}
		}
	}
	if len(fps) == 0 {
		return nil, errors.New("未获取到 SHA256 指纹")
	}
	if preferred != "" {
		ordered := []string{preferred}
		for _, f := range fps {
			if f != preferred {
				ordered = append(ordered, f)
			}
		}
		return ordered, nil
	}
	return fps, nil
}

func probeSSHFingerprint(host string, port int) (string, error) {
	fps, err := probeSSHFingerprints(host, port)
	if err != nil {
		return "", err
	}
	return fps[0], nil
}

func isSafeSSHHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" || len(host) > 255 {
		return false
	}
	if strings.ContainsAny(host, " \t\r\n$`;&|'\"\\") {
		return false
	}
	for _, r := range host {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == ':' || r == '_') {
			return false
		}
	}
	return true
}

func ioctlTerminal(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

func startPTY(cmd *exec.Cmd, cols, rows int) (*ptyProcess, error) {
	if cols < 20 {
		cols = 80
	}
	if rows < 5 {
		rows = 24
	}
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("打开伪终端失败：%v", err)
	}
	var unlock int32 = 0
	if err := ioctlTerminal(ptmx.Fd(), syscall.TIOCSPTLCK, unsafe.Pointer(&unlock)); err != nil {
		_ = ptmx.Close()
		return nil, fmt.Errorf("解锁伪终端失败：%v", err)
	}
	var ptn uint32
	if err := ioctlTerminal(ptmx.Fd(), syscall.TIOCGPTN, unsafe.Pointer(&ptn)); err != nil {
		_ = ptmx.Close()
		return nil, fmt.Errorf("获取伪终端编号失败：%v", err)
	}
	pts, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", ptn), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = ptmx.Close()
		return nil, fmt.Errorf("打开伪终端从设备失败：%v", err)
	}
	ws := terminalWinsize{Row: uint16(rows), Col: uint16(cols)}
	if err := ioctlTerminal(pts.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws)); err != nil {
		_ = pts.Close()
		_ = ptmx.Close()
		return nil, fmt.Errorf("设置终端尺寸失败：%v", err)
	}
	cmd.Stdin = pts
	cmd.Stdout = pts
	cmd.Stderr = pts
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		_ = pts.Close()
		_ = ptmx.Close()
		return nil, err
	}
	_ = pts.Close()
	p := &ptyProcess{ptmx: ptmx, cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		_ = ptmx.Close()
		close(p.done)
	}()
	return p, nil
}

func (p *ptyProcess) resize(cols, rows int) {
	if cols < 20 || rows < 5 {
		return
	}
	ws := terminalWinsize{Row: uint16(rows), Col: uint16(cols)}
	_ = ioctlTerminal(p.ptmx.Fd(), syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
}

func (p *ptyProcess) close() {
	p.once.Do(func() {
		_ = p.ptmx.Close()
		if p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
	})
}

func terminalAskpassScript() string {
	path := "/opt/panel-go/data/.ssh_askpass.sh"
	script := "#!/bin/sh\nprintf '%s' \"$PANEL_SSH_ASKPASS\"\n"
	if b, err := os.ReadFile(path); err != nil || string(b) != script {
		_ = os.MkdirAll(terminalHostsDir, 0700)
		_ = os.WriteFile(path, []byte(script), 0755)
	}
	return path
}

func terminalBuildCmd(auth terminalAuthMsg, hosts *terminalHostStore) (*exec.Cmd, string, func(), error) {
	env := append([]string{}, os.Environ()...)
	env = append(env,
		"TERM=xterm-256color",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
	)
	var cleanup func()
	var name string
	if auth.SSH != nil && auth.SSH.Host != "" {
		ssh := auth.SSH
		if ssh.HostID != "" {
			saved, found := hosts.getSecrets(ssh.HostID)
			if !found {
				return nil, "", nil, errors.New("保存的 SSH 连接不存在")
			}
			ssh.Host = saved.Host
			ssh.Port = saved.Port
			ssh.User = saved.Username
			if ssh.Fingerprint == "" {
				ssh.Fingerprint = saved.Fingerprint
			}
			if saved.Auth == "key" {
				if ssh.PrivateKey == "" {
					ssh.PrivateKey = saved.Secret
				}
				if ssh.Passphrase == "" {
					ssh.Passphrase = saved.Passphrase
				}
			} else if ssh.Password == "" {
				ssh.Password = saved.Secret
			}
		}
		port := ssh.Port
		if port <= 0 || port > 65535 {
			port = 22
		}
		if !isSafeSSHHost(ssh.Host) {
			return nil, "", nil, errors.New("主机地址不合法")
		}
		user := strings.TrimSpace(ssh.User)
		if user == "" || strings.ContainsAny(user, " \t\r\n") {
			return nil, "", nil, errors.New("SSH 用户名不合法")
		}
		_ = os.MkdirAll(terminalHostsDir, 0700)
		if ssh.Fingerprint != "" {
			fps, err := probeSSHFingerprints(ssh.Host, port)
			if err == nil && len(fps) > 0 {
				matched := false
				for _, f := range fps {
					if strings.EqualFold(f, ssh.Fingerprint) {
						matched = true
						break
					}
				}
				if !matched {
					return nil, "", nil, fmt.Errorf("主机指纹不匹配：期望 %s，实际 %s", ssh.Fingerprint, strings.Join(fps, ", "))
				}
			}
		}
		args := []string{
			"-tt", "-p", strconv.Itoa(port),
			"-o", "StrictHostKeyChecking=accept-new",
			"-o", "UserKnownHostsFile=" + terminalKnownHosts,
			"-o", "LogLevel=ERROR",
			"-o", "ConnectTimeout=15",
			"-o", "ServerAliveInterval=30",
		}
		var askpass string
		if strings.TrimSpace(ssh.PrivateKey) != "" {
			f, err := os.CreateTemp("", "panel-ssh-key-*")
			if err != nil {
				return nil, "", nil, err
			}
			_, _ = f.WriteString(strings.ReplaceAll(ssh.PrivateKey, "\r\n", "\n") + "\n")
			_ = f.Chmod(0600)
			_ = f.Close()
			tempKey := f.Name()
			cleanup = func() { _ = os.Remove(tempKey) }
			args = append(args, "-i", tempKey, "-o", "IdentitiesOnly=yes", "-o", "PreferredAuthentications=publickey")
			askpass = ssh.Passphrase
		} else {
			args = append(args, "-o", "NumberOfPasswordPrompts=1", "-o", "PreferredAuthentications=password,keyboard-interactive")
			askpass = ssh.Password
		}
		args = append(args, user+"@"+ssh.Host)
		cmd := exec.Command("ssh", args...)
		if askpass != "" {
			askpassBin := terminalAskpassScript()
			clean := make([]string, 0, len(env)+4)
			for _, e := range env {
				if !strings.HasPrefix(e, "PANEL_SSH_ASKPASS=") && !strings.HasPrefix(e, "SSH_ASKPASS=") && !strings.HasPrefix(e, "SSH_ASKPASS_REQUIRE=") {
					clean = append(clean, e)
				}
			}
			env = append(clean,
				"SSH_ASKPASS="+askpassBin,
				"SSH_ASKPASS_REQUIRE=force",
				"DISPLAY=:0",
				"PANEL_SSH_ASKPASS="+askpass,
			)
		}
		cmd.Env = env
		name = user + "@" + ssh.Host
		return cmd, name, cleanup, nil
	}
	cmd := exec.Command("/bin/bash", "-l")
	cmd.Env = env
	dir := strings.TrimSpace(auth.Directory)
	if dir != "" && filepath.IsAbs(dir) {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			if st, err := os.Stat(real); err == nil && st.IsDir() {
				cmd.Dir = real
			}
		}
	}
	name = "本机"
	return cmd, name, nil, nil
}

func handleTerminal(w http.ResponseWriter, r *http.Request, hosts *terminalHostStore, records *terminalRecordStore) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	seg := strings.Split(p, "/")
	method := r.Method

	switch {
	case p == "terminal/hosts" && method == http.MethodGet:
		ok(w, hosts.publicList())
	case p == "terminal/hosts" && method == http.MethodPost:
		var h terminalHost
		if err := decodeJSONBody(r, &h); err != nil {
			fail(w, "参数解析失败")
			return
		}
		pub, err := hosts.save(h)
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, pub)
	case len(seg) == 3 && seg[0] == "terminal" && seg[1] == "hosts" && method == http.MethodDelete:
		if err := hosts.delete(seg[2]); err != nil {
			fail(w, err.Error())
		} else {
			ok(w, true)
		}
	case p == "terminal/ssh/probe" && method == http.MethodGet:
		port, _ := strconv.Atoi(r.URL.Query().Get("port"))
		fp, err := probeSSHFingerprint(r.URL.Query().Get("host"), port)
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]string{"fingerprint": fp})
	case p == "terminal/recordings" && method == http.MethodGet:
		ok(w, records.list())
	case p == "terminal" && method == http.MethodGet:
		serveTerminalWS(w, r, hosts, records)
	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}

func serveTerminalWS(w http.ResponseWriter, r *http.Request, hosts *terminalHostStore, records *terminalRecordStore) {
	c, err := upgradeWS(w, r)
	if err != nil {
		return
	}
	defer func() { _ = c.conn.Close() }()

	op, data, err := readFrame(c.r)
	if err != nil || op != 0x1 {
		return
	}
	var auth terminalAuthMsg
	if err := json.Unmarshal(data, &auth); err != nil {
		_ = terminalSend(c, 0x81, []byte("认证参数无效"))
		return
	}
	if auth.Token != "" && os.Getenv("PANEL_REQUIRE_AUTH") == "1" && auth.Token != sessionToken.Load().(string) {
		_ = terminalSend(c, 0x81, []byte("终端连接失败，请确认已登录"))
		return
	}
	cmd, sessionName, cleanup, err := terminalBuildCmd(auth, hosts)
	if err != nil {
		_ = terminalSend(c, 0x81, []byte(err.Error()))
		return
	}
	if cleanup != nil {
		defer cleanup()
	}
	pty, err := startPTY(cmd, auth.Cols, auth.Rows)
	if err != nil {
		_ = terminalSend(c, 0x81, []byte(err.Error()))
		return
	}
	defer pty.close()

	recordName := sessionName
	if auth.SSH != nil && auth.SSH.Host != "" {
		recordName = "SSH " + sessionName
	} else {
		recordName = "本机终端"
	}
	var recMu sync.Mutex
	buf := make([]byte, 0, 4096)
	record := auth.Record
	saved := false
	saveRecord := func() {
		if !record {
			_ = terminalSend(c, 0x81, []byte("recording_failed"))
			return
		}
		recMu.Lock()
		out := append([]byte{}, buf...)
		recMu.Unlock()
		if err := records.add(recordName, out); err != nil {
			log.Printf("save terminal record: %v", err)
			_ = terminalSend(c, 0x81, []byte("recording_failed"))
			return
		}
		recMu.Lock()
		saved = true
		recMu.Unlock()
		_ = terminalSend(c, 0x81, []byte("recording_saved"))
	}
	defer func() {
		recMu.Lock()
		shouldSave := record && !saved && len(buf) > 0
		out := append([]byte{}, buf...)
		recMu.Unlock()
		if shouldSave {
			_ = records.add(recordName, out)
		}
	}()

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		b := make([]byte, 8192)
		for {
			n, err := pty.ptmx.Read(b)
			if n > 0 {
				if record {
					recMu.Lock()
					if len(buf) < maxTermRecordBytes {
						buf = append(buf, b[:n]...)
					}
					recMu.Unlock()
				}
				if werr := terminalSend(c, 0x82, b[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		select {
		case <-pty.done:
		case <-stop:
		}
		_ = terminalSend(c, 0x81, []byte("连接已关闭"))
		_ = c.conn.Close()
	}()

	for {
		op, data, err := readFrame(c.r)
		if err != nil {
			return
		}
		switch op {
		case 0x8:
			return
		case 0x9:
			_ = terminalSend(c, 0x8A, data)
		case 0x1, 0x2:
			if op == 0x1 && strings.HasPrefix(string(data), "{") {
				var msg terminalControlMsg
				if json.Unmarshal(data, &msg) == nil {
					switch msg.Type {
					case "resize":
						pty.resize(msg.Cols, msg.Rows)
						continue
					case "flush":
						saveRecord()
						continue
					}
				}
			}
			if _, err := pty.ptmx.Write(data); err != nil {
				return
			}
		}
	}
}

func terminalSend(c *wsConn, opcode byte, payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := writeFrame(c.w, opcode, payload); err != nil {
		return err
	}
	return c.w.Flush()
}
