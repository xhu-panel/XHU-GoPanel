package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	dockerNameRe  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	dockerImageRe = regexp.MustCompile(`^[a-zA-Z0-9._/-]+(:[a-zA-Z0-9._-]+)?(@sha256:[a-f0-9]{64})?$`)
	dockerEnvRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	dockerMemRe   = regexp.MustCompile(`^[0-9]+[bkmgtBKMGT]?$`)
)

func dockerCmd(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, "docker", args...)
	out, err := c.CombinedOutput()
	res := strings.TrimSpace(string(out))
	if len(res) > 2000 {
		res = "...\n" + res[len(res)-2000:]
	}
	return res, err
}

func dockerJSONLines(out string) []map[string]interface{} {
	items := []map[string]interface{}{}
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(line), &m); err == nil {
			items = append(items, m)
		}
	}
	return items
}

func dockerInstalled() bool {
	_, err := exec.LookPath("docker")
	return err == nil
}

func dockerActive() bool {
	if !dockerInstalled() {
		return false
	}
	out, err := dockerCmd(5*time.Second, "info", "--format", "{{.ServerVersion}}")
	return err == nil && out != ""
}

func dockerStatus() map[string]interface{} {
	installed := dockerInstalled()
	active := false
	version := ""
	if installed {
		active = dockerActive()
		if active {
			version, _ = dockerCmd(5*time.Second, "info", "--format", "{{.ServerVersion}}")
		}
	}
	return map[string]interface{}{
		"installed": installed,
		"active":    active,
		"version":   version,
	}
}

func installDocker(s *AppStore, clientIP string) (AppTask, error) {
	if dockerInstalled() {
		return AppTask{}, fmt.Errorf("Docker 已安装，无需重复安装")
	}
	t, err := s.AddExternalTask("docker", "Docker", "install", clientIP)
	if err != nil {
		return AppTask{}, err
	}
	go installDockerAsync(s, t)
	return t, nil
}

func installDockerAsync(s *AppStore, t AppTask) {
	s.updateTask(t.ID, "running", "正在更新软件包索引…")
	opts, err := aptUpdateWithFallback(t.Key, false)
	if err != nil {
		s.updateTask(t.ID, "failed", err.Error())
		return
	}

	s.updateTask(t.ID, "running", "正在安装 docker.io（首次安装可能需要几分钟）…")
	out, err := runAppCmdLogged(t.Key, 600*time.Second,
		"DEBIAN_FRONTEND=noninteractive apt-get "+opts+" install -y -qq "+
			"-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold docker.io")
	if err != nil {
		s.updateTask(t.ID, "failed", cmdError("apt-get install docker.io", err, out))
		return
	}
	if !dockerInstalled() {
		s.updateTask(t.ID, "failed", "docker 命令未找到，请检查软件源")
		return
	}

	s.updateTask(t.ID, "running", "正在启动 Docker 服务…")
	if out, err := runAppCmdLogged(t.Key, 90*time.Second, "systemctl enable --now docker"); err != nil {
		s.updateTask(t.ID, "failed", cmdError("systemctl enable --now docker", err, out))
		return
	}
	ver, err := dockerCmd(20*time.Second, "info", "--format", "{{.ServerVersion}}")
	if err != nil || ver == "" {
		s.updateTask(t.ID, "failed", "Docker 服务未能就绪："+firstLine(ver+err.Error()))
		return
	}
	s.updateTask(t.ID, "success", fmt.Sprintf("Docker 安装完成（%s），服务已启动", firstLine(ver)))
}

func dockerOverview(fw *firewallManager) map[string]interface{} {
	res := map[string]interface{}{
		"containers": map[string]interface{}{"total": 0, "running": 0, "stopped": 0},
		"images":     map[string]interface{}{"total": 0, "size": "0B"},
		"networks":   0,
		"volumes":    0,
		"compose":    0,
		"registries": 0,
		"stats":      []map[string]interface{}{},
	}
	if !dockerActive() {
		return res
	}
	cs := dockerContainers()
	running := 0
	for _, c := range cs {
		if c["state"] == "running" {
			running++
		}
	}
	res["containers"] = map[string]interface{}{"total": len(cs), "running": running, "stopped": len(cs) - running}

	imgs := dockerImages()
	res["images"] = map[string]interface{}{"total": len(imgs)}
	if df, err := dockerCmd(10*time.Second, "system", "df", "--format", "{{json .}}"); err == nil {
		for _, row := range dockerJSONLines(df) {
			if row["Type"] == "Images" {
				res["images"].(map[string]interface{})["size"] = fmt.Sprint(row["Size"])
			}
		}
	}
	res["networks"] = len(dockerNetworks())
	res["volumes"] = len(dockerVolumes())

	if statsOut, err := dockerCmd(15*time.Second, "stats", "--no-stream", "--format", "{{json .}}"); err == nil {
		stats := []map[string]interface{}{}
		for _, row := range dockerJSONLines(statsOut) {
			stats = append(stats, map[string]interface{}{
				"name":     row["Name"],
				"cpu":      row["CPUPerc"],
				"memUsage": row["MemUsage"],
				"memPerc":  row["MemPerc"],
				"netIO":    row["NetIO"],
				"pids":     row["PIDs"],
			})
		}
		res["stats"] = stats
	}
	return res
}

func dockerContainers() []map[string]interface{} {
	out, err := dockerCmd(15*time.Second, "ps", "-a", "--format", "{{json .}}")
	if err != nil {
		return []map[string]interface{}{}
	}
	items := []map[string]interface{}{}
	for _, row := range dockerJSONLines(out) {
		id := fmt.Sprint(row["ID"])
		if len(id) > 12 {
			id = id[:12]
		}
		items = append(items, map[string]interface{}{
			"id":        id,
			"name":      row["Names"],
			"image":     row["Image"],
			"state":     row["State"],
			"status":    row["Status"],
			"ports":     row["Ports"],
			"createdAt": row["CreatedAt"],
			"size":      row["Size"],
		})
	}
	return items
}

func dockerImages() []map[string]interface{} {
	out, err := dockerCmd(15*time.Second, "images", "--format", "{{json .}}")
	if err != nil {
		return []map[string]interface{}{}
	}
	items := []map[string]interface{}{}
	for _, row := range dockerJSONLines(out) {
		items = append(items, map[string]interface{}{
			"id":        row["ID"],
			"repository": row["Repository"],
			"tag":       row["Tag"],
			"size":      row["Size"],
			"createdAt": row["CreatedAt"],
			"createdSince": row["CreatedSince"],
		})
	}
	return items
}

func dockerNetworks() []map[string]interface{} {
	out, err := dockerCmd(10*time.Second, "network", "ls", "--format", "{{json .}}")
	if err != nil {
		return []map[string]interface{}{}
	}
	items := []map[string]interface{}{}
	for _, row := range dockerJSONLines(out) {
		items = append(items, map[string]interface{}{
			"id":      row["ID"],
			"name":    row["Name"],
			"driver":  row["Driver"],
			"scope":   row["Scope"],
			"created": row["CreatedAt"],
		})
	}
	return items
}

func dockerVolumes() []map[string]interface{} {
	out, err := dockerCmd(10*time.Second, "volume", "ls", "--format", "{{json .}}")
	if err != nil {
		return []map[string]interface{}{}
	}
	items := []map[string]interface{}{}
	for _, row := range dockerJSONLines(out) {
		items = append(items, map[string]interface{}{
			"name":    row["Name"],
			"driver":  row["Driver"],
			"size":    row["Size"],
			"created": row["CreatedAt"],
		})
	}
	return items
}

type dockerPortReq struct {
	HostPort      string `json:"hostPort"`
	ContainerPort string `json:"containerPort"`
	Protocol      string `json:"protocol"`
}

type dockerMountReq struct {
	Type     string `json:"type"` // volume | bind
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"readOnly"`
}

type dockerCreateReq struct {
	Name        string           `json:"name"`
	Image       string           `json:"image"`
	Ports       []dockerPortReq  `json:"ports"`
	Restart     string           `json:"restart"`
	Network     string           `json:"network"`
	Mounts      []dockerMountReq `json:"mounts"`
	Env         []string         `json:"env"`
	Command     string           `json:"command"`
	Memory      string           `json:"memory"`
	Privileged  bool             `json:"privileged"`
	AutoRemove  bool             `json:"autoRemove"`
	OpenPorts   bool             `json:"openPorts"`
}

func validatePort(p string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(p))
	if err != nil || n < 1 || n > 65535 {
		return 0, fmt.Errorf("端口必须为 1-65535 的整数")
	}
	return n, nil
}

func createDockerContainer(req dockerCreateReq, fw *firewallManager) (string, []string, error) {
	name := strings.TrimSpace(req.Name)
	image := strings.TrimSpace(req.Image)
	if !dockerNameRe.MatchString(name) {
		return "", nil, fmt.Errorf("容器名称仅支持字母、数字、点、下划线和连字符，且以字母或数字开头")
	}
	if !dockerImageRe.MatchString(image) {
		return "", nil, fmt.Errorf("镜像名称格式无效")
	}
	restart := req.Restart
	if restart == "" {
		restart = "unless-stopped"
	}
	switch restart {
	case "no", "always", "unless-stopped", "on-failure", "on-failure:3", "on-failure:5":
	default:
		return "", nil, fmt.Errorf("不支持的重启策略")
	}

	args := []string{"run", "-d", "--name", name, "--restart", restart}
	exposed := []string{}
	protoSet := map[string]bool{}
	for _, p := range req.Ports {
		hostPort := strings.TrimSpace(p.HostPort)
		ctrPort := strings.TrimSpace(p.ContainerPort)
		proto := strings.TrimSpace(p.Protocol)
		if proto == "" {
			proto = "tcp"
		}
		if proto != "tcp" && proto != "udp" {
			return "", nil, fmt.Errorf("端口协议仅支持 tcp / udp")
		}
		if _, err := validatePort(ctrPort); err != nil {
			return "", nil, fmt.Errorf("容器端口无效: %s", ctrPort)
		}
		if hostPort != "" {
			if _, err := validatePort(hostPort); err != nil {
				return "", nil, fmt.Errorf("主机端口无效: %s", hostPort)
			}
			args = append(args, "-p", hostPort+":"+ctrPort+"/"+proto)
			exposed = append(exposed, hostPort)
			protoSet[hostPort+"/"+proto] = true
		} else {
			args = append(args, "-p", ctrPort+"/"+proto)
		}
	}
	if req.Network != "" && dockerNameRe.MatchString(req.Network) {
		args = append(args, "--network", req.Network)
	}
	for _, m := range req.Mounts {
		src := strings.TrimSpace(m.Source)
		dst := strings.TrimSpace(m.Target)
		if !strings.HasPrefix(dst, "/") || strings.Contains(dst, "..") {
			return "", nil, fmt.Errorf("容器挂载目录必须是以 / 开头的绝对路径")
		}
		switch m.Type {
		case "volume":
			if !dockerNameRe.MatchString(src) {
				return "", nil, fmt.Errorf("存储卷名称无效: %s", src)
			}
		case "bind":
			if !strings.HasPrefix(src, "/") || strings.Contains(src, "..") {
				return "", nil, fmt.Errorf("本机挂载目录必须为绝对路径")
			}
		default:
			return "", nil, fmt.Errorf("挂载类型仅支持 volume / bind")
		}
		binding := src + ":" + dst
		if m.ReadOnly {
			binding += ":ro"
		}
		args = append(args, "-v", binding)
	}
	for _, e := range req.Env {
		e = strings.TrimSpace(e)
		if !dockerEnvRe.MatchString(e) {
			return "", nil, fmt.Errorf("环境变量格式须为 KEY=VALUE: %s", e)
		}
		args = append(args, "-e", e)
	}
	if req.Memory != "" && dockerMemRe.MatchString(strings.TrimSpace(req.Memory)) {
		args = append(args, "--memory", strings.TrimSpace(req.Memory))
	}
	if req.Privileged {
		args = append(args, "--privileged")
	}
	if req.AutoRemove {
		args = append(args, "--rm")
	}
	args = append(args, image)
	if cmd := strings.TrimSpace(req.Command); cmd != "" {
		args = append(args, strings.Fields(cmd)...)
	}

	out, err := dockerCmd(300*time.Second, args...)
	if err != nil {
		return "", nil, fmt.Errorf("创建容器失败：%s", firstLine(out))
	}
	opened := []string{}
	if req.OpenPorts && fw != nil {
		for _, hp := range exposed {
			for proto := range protoSet {
				if !strings.HasPrefix(proto, hp+"/") {
					continue
				}
				added, ferr := fw.ensureAllowPort(hp, strings.TrimPrefix(proto, hp+"/"), "Docker 容器 "+name+" 端口放行")
				if ferr != nil {
					return out, opened, fmt.Errorf("容器已创建，但防火墙放行端口 %s 失败：%v", hp, ferr)
				}
				if added {
					opened = append(opened, hp+"/"+strings.TrimPrefix(proto, hp+"/"))
				}
			}
		}
	}
	return out, opened, nil
}

func handleDocker(w http.ResponseWriter, r *http.Request, apps *AppStore, fw *firewallManager) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	seg := strings.Split(p, "/")
	method := r.Method

	if !dockerActive() && !(p == "docker/status" || p == "docker/install") {
		fail(w, "Docker 未安装或未运行，请先安装并启动 Docker 服务")
		return
	}

	switch {
	case p == "docker/status" && method == http.MethodGet:
		ok(w, dockerStatus())
	case p == "docker/install" && method == http.MethodPost:
		t, err := installDocker(apps, authClientIP(r))
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, t)
	case p == "docker/overview" && method == http.MethodGet:
		ok(w, dockerOverview(fw))
	case p == "docker/containers" && method == http.MethodGet:
		ok(w, dockerContainers())
	case p == "docker/containers" && method == http.MethodPost:
		var req dockerCreateReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, "请求参数无效")
			return
		}
		id, opened, err := createDockerContainer(req, fw)
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"id": firstLine(id), "openedPorts": opened})
	case len(seg) == 4 && seg[0] == "docker" && seg[1] == "containers" && method == http.MethodGet && seg[3] == "logs":
		if !dockerNameRe.MatchString(seg[2]) {
			fail(w, "容器名称无效")
			return
		}
		out, err := dockerCmd(20*time.Second, "logs", "--tail", "300", "--timestamps", seg[2])
		if err != nil {
			fail(w, "读取容器日志失败："+firstLine(out))
			return
		}
		ok(w, map[string]interface{}{"logs": out})
	case len(seg) == 4 && seg[0] == "docker" && seg[1] == "containers" && method == http.MethodPost:
		name, act := seg[2], seg[3]
		if !dockerNameRe.MatchString(name) {
			fail(w, "容器名称无效")
			return
		}
		var body struct {
			Force bool `json:"force"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		var args []string
		switch act {
		case "start", "stop", "restart", "pause", "unpause":
			args = []string{act, name}
		case "delete":
			if body.Force {
				args = []string{"rm", "-f", name}
			} else {
				// 非强制删除时先检查运行状态
				out, _ := dockerCmd(10*time.Second, "inspect", "-f", "{{.State.Running}}", name)
				if strings.TrimSpace(out) == "true" {
					fail(w, "容器正在运行，请先停止或勾选强制删除")
					return
				}
				args = []string{"rm", name}
			}
		default:
			fail(w, "不支持的容器操作")
			return
		}
		out, err := dockerCmd(120*time.Second, args...)
		if err != nil {
			fail(w, firstLine(out))
			return
		}
		ok(w, true)
	case p == "docker/images" && method == http.MethodGet:
		ok(w, dockerImages())
	case p == "docker/images/pull" && method == http.MethodPost:
		var body struct {
			Image string `json:"image"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !dockerImageRe.MatchString(strings.TrimSpace(body.Image)) {
			fail(w, "镜像名称无效")
			return
		}
		out, err := dockerCmd(600*time.Second, "pull", strings.TrimSpace(body.Image))
		if err != nil {
			fail(w, firstLine(out))
			return
		}
		ok(w, map[string]interface{}{"output": firstLine(out)})
	case len(seg) == 3 && seg[0] == "docker" && seg[1] == "images" && method == http.MethodDelete:
		if !dockerImageRe.MatchString(seg[2]) {
			fail(w, "镜像 ID 无效")
			return
		}
		out, err := dockerCmd(120*time.Second, "rmi", seg[2])
		if err != nil {
			fail(w, firstLine(out))
			return
		}
		ok(w, true)
	case p == "docker/networks" && method == http.MethodGet:
		ok(w, dockerNetworks())
	case p == "docker/networks" && method == http.MethodPost:
		var body struct {
			Name   string `json:"name"`
			Driver string `json:"driver"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !dockerNameRe.MatchString(strings.TrimSpace(body.Name)) {
			fail(w, "网络名称无效")
			return
		}
		driver := body.Driver
		if driver == "" {
			driver = "bridge"
		}
		if driver != "bridge" {
			fail(w, "仅支持创建 bridge 网络")
			return
		}
		out, err := dockerCmd(60*time.Second, "network", "create", "-d", "bridge", strings.TrimSpace(body.Name))
		if err != nil {
			fail(w, firstLine(out))
			return
		}
		ok(w, true)
	case len(seg) == 3 && seg[0] == "docker" && seg[1] == "networks" && method == http.MethodDelete:
		if !dockerNameRe.MatchString(seg[2]) {
			fail(w, "网络名称无效")
			return
		}
		out, err := dockerCmd(60*time.Second, "network", "rm", seg[2])
		if err != nil {
			fail(w, firstLine(out))
			return
		}
		ok(w, true)
	case p == "docker/volumes" && method == http.MethodGet:
		ok(w, dockerVolumes())
	case p == "docker/volumes" && method == http.MethodPost:
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !dockerNameRe.MatchString(strings.TrimSpace(body.Name)) {
			fail(w, "存储卷名称无效")
			return
		}
		out, err := dockerCmd(60*time.Second, "volume", "create", strings.TrimSpace(body.Name))
		if err != nil {
			fail(w, firstLine(out))
			return
		}
		ok(w, true)
	case len(seg) == 3 && seg[0] == "docker" && seg[1] == "volumes" && method == http.MethodDelete:
		if !dockerNameRe.MatchString(seg[2]) {
			fail(w, "存储卷名称无效")
			return
		}
		out, err := dockerCmd(60*time.Second, "volume", "rm", seg[2])
		if err != nil {
			fail(w, firstLine(out))
			return
		}
		ok(w, true)
	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}
