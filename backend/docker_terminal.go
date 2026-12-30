package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

type dockerTerminalAuthMsg struct {
	Type  string `json:"type"`
	Token string `json:"token"`
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`
}

// serveDockerTerminalWS 为运行中容器提供 Web 终端（复用 /dev/ptmx 与 WebSocket 帧协议）。
// 流程：中间件鉴权 -> 容器名白名单 -> Docker/容器状态检查 -> WS 升级 -> 首帧尺寸 -> docker exec PTY。
func serveDockerTerminalWS(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if !dockerNameRe.MatchString(name) {
		fail(w, "容器名称不合法")
		return
	}
	if !dockerActive() {
		fail(w, "Docker 未安装或未运行，请先安装并启动 Docker 服务")
		return
	}
	out, err := dockerCmd(5*time.Second, "inspect", "-f", "{{.State.Running}}", name)
	if err != nil {
		fail(w, "容器不存在或无法读取状态："+name)
		return
	}
	if strings.TrimSpace(out) != "true" {
		fail(w, "容器未运行，请先启动容器再打开终端")
		return
	}
	shell := ""
	for _, sh := range []string{"/bin/bash", "/bin/sh", "/bin/ash"} {
		if probe, perr := dockerCmd(5*time.Second, "exec", name, "test", "-x", sh); perr == nil && strings.TrimSpace(probe) == "" {
			shell = sh
			break
		}
	}
	if shell == "" {
		fail(w, "容器内未找到可用 Shell（bash / sh / ash）")
		return
	}

	c, err := upgradeWS(w, r)
	if err != nil {
		return
	}
	defer func() { _ = c.conn.Close() }()

	op, data, err := readFrame(c.r)
	if err != nil || op != 0x1 {
		return
	}
	var auth dockerTerminalAuthMsg
	if err := json.Unmarshal(data, &auth); err != nil {
		_ = terminalSend(c, 0x81, []byte("认证参数无效"))
		return
	}
	if authEnabled() {
		_, authed := authCheckRequest(r)
		if !authed && !authSessionValid(auth.Token) {
			_ = terminalSend(c, 0x81, []byte("终端连接失败，请确认已登录"))
			return
		}
	}

	cmd := exec.Command("docker", "exec", "-it", name, shell)
	pty, err := startPTY(cmd, auth.Cols, auth.Rows)
	if err != nil {
		log.Printf("docker terminal startPTY %s (%s): %v", name, shell, err)
		_ = terminalSend(c, 0x81, []byte("无法启动容器终端："+firstLine(err.Error())))
		return
	}
	defer pty.close()

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		b := make([]byte, 8192)
		for {
			n, rerr := pty.ptmx.Read(b)
			if n > 0 {
				if werr := terminalSend(c, 0x82, b[:n]); werr != nil {
					return
				}
			}
			if rerr != nil {
				return
			}
		}
	}()
	go func() {
		select {
		case <-pty.done:
		case <-stop:
		}
		_ = terminalSend(c, 0x81, []byte(fmt.Sprintf("容器 %s 终端已关闭（%s）", name, shell)))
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
				if json.Unmarshal(data, &msg) == nil && msg.Type == "resize" {
					pty.resize(msg.Cols, msg.Rows)
					continue
				}
			}
			if _, err := pty.ptmx.Write(data); err != nil {
				return
			}
		}
	}
}
