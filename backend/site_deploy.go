package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 站点部署引擎：默认页、运行环境探测、项目进程托管与 Nginx 配置生成。

const (
	siteCertDir    = "/etc/nginx/panel-certs"
	siteRewriteDir = "/etc/nginx/panel-rewrites"
	siteUnitDir    = "/etc/systemd/system"
)

var phpVerRe = regexp.MustCompile(`PHP ([0-9]+\.[0-9]+)`)
var goVerRe = regexp.MustCompile(`go([0-9]+\.[0-9]+)`)
var nodeVerRe = regexp.MustCompile(`v([0-9]+\.[0-9]+)`)
var pyVerRe = regexp.MustCompile(`Python ([0-9]+\.[0-9]+)`)
var javaVerRe = regexp.MustCompile(`version "([0-9]+)`)

// RuntimeInfo 供前端运行环境选择与「环境管理」使用。
type RuntimeInfo struct {
	Kind      string `json:"kind"`
	Label     string `json:"label"`
	Version   string `json:"version"`
	Installed bool   `json:"installed"`
	Source    string `json:"source"`
	Path      string `json:"path"`
}

func runTrim(name string, args ...string) string {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func detectPHPFPM() (string, string) {
	socks, _ := filepath.Glob("/run/php/php*-fpm.sock")
	if len(socks) == 0 {
		return "", ""
	}
	sort.Sort(sort.Reverse(sort.StringSlice(socks)))
	for _, s := range socks {
		base := filepath.Base(s)
		m := regexp.MustCompile(`php([0-9.]+)-fpm\.sock`).FindStringSubmatch(base)
		if len(m) > 1 {
			return m[1], s
		}
	}
	return "", ""
}

func detectRuntimes() []RuntimeInfo {
	res := []RuntimeInfo{}
	phpVer, phpSock := detectPHPFPM()
	if out := runTrim("php", "-v"); out != "" {
		if m := phpVerRe.FindStringSubmatch(out); len(m) > 1 {
			phpVer = m[1]
		}
	}
	res = append(res, RuntimeInfo{
		Kind: "php", Label: "PHP", Version: phpVer,
		Installed: phpVer != "" && phpSock != "", Source: "system",
		Path: phpSock,
	})
	if out := runTrim("node", "-v"); out != "" {
		if m := nodeVerRe.FindStringSubmatch(out); len(m) > 1 {
			res = append(res, RuntimeInfo{Kind: "node", Label: "Node.js", Version: m[1], Installed: true, Source: "system", Path: runTrim("which", "node")})
		}
	} else {
		res = append(res, RuntimeInfo{Kind: "node", Label: "Node.js", Installed: false, Source: "system"})
	}
	if out := runTrim("python3", "-V"); out != "" {
		if m := pyVerRe.FindStringSubmatch(out); len(m) > 1 {
			res = append(res, RuntimeInfo{Kind: "python", Label: "Python", Version: m[1], Installed: true, Source: "system", Path: runTrim("which", "python3")})
		}
	} else {
		res = append(res, RuntimeInfo{Kind: "python", Label: "Python", Installed: false, Source: "system"})
	}
	if out := runTrim("go", "version"); out != "" {
		if m := goVerRe.FindStringSubmatch(out); len(m) > 1 {
			res = append(res, RuntimeInfo{Kind: "go", Label: "Go", Version: m[1], Installed: true, Source: "system", Path: runTrim("which", "go")})
		}
	} else {
		res = append(res, RuntimeInfo{Kind: "go", Label: "Go", Installed: false, Source: "system"})
	}
	if out := runTrim("java", "-version"); out != "" {
		if m := javaVerRe.FindStringSubmatch(out); len(m) > 1 {
			res = append(res, RuntimeInfo{Kind: "java", Label: "Java", Version: m[1], Installed: true, Source: "system", Path: runTrim("which", "java")})
		}
	} else {
		res = append(res, RuntimeInfo{Kind: "java", Label: "Java", Installed: false, Source: "system"})
	}
	return res
}

func runtimeInstalled(kind string) bool {
	for _, r := range detectRuntimes() {
		if r.Kind == kind {
			return r.Installed
		}
	}
	return false
}

// 默认页面模板
type DefaultPageGlobals struct {
	DefaultHTML  string   `json:"defaultHtml"`
	DefaultIndex []string `json:"defaultIndex"`
	DefaultSite  string   `json:"defaultSite"`
	Categories   []string `json:"categories"`
	Runtimes     []struct {
		Kind    string `json:"kind"`
		Version string `json:"version"`
	} `json:"runtimes"`
	Venvironments []struct {
		Name     string `json:"name"`
		Runtime  string `json:"runtime"`
		Packages string `json:"packages"`
	} `json:"venvironments"`
}

var globalsPath = "/opt/panel-go/data/site_globals.json"

func defaultGlobals() DefaultPageGlobals {
	return DefaultPageGlobals{
		DefaultHTML: "<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\"><title>{{name}}</title></head><body style=\"font-family:system-ui;text-align:center;padding:80px;color:#222\"><h1>{{name}}</h1><p>{{domain}} · 由面板创建</p></body></html>\n",
		DefaultIndex: []string{"index.html", "index.htm", "index.php", "default.html", "default.htm", "default.php"},
		Categories:   []string{"默认分类"},
	}
}

func loadSiteGlobals() DefaultPageGlobals {
	g := defaultGlobals()
	b, err := os.ReadFile(globalsPath)
	if err != nil {
		return g
	}
	if err := json.Unmarshal(b, &g); err != nil {
		return defaultGlobals()
	}
	if len(g.Categories) == 0 {
		g.Categories = []string{"默认分类"}
	}
	if len(g.DefaultIndex) == 0 {
		g.DefaultIndex = defaultGlobals().DefaultIndex
	}
	if g.DefaultHTML == "" {
		g.DefaultHTML = defaultGlobals().DefaultHTML
	}
	return g
}

func saveSiteGlobals(g DefaultPageGlobals) error {
	if err := os.MkdirAll(filepath.Dir(globalsPath), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(globalsPath, b, 0644)
}

func renderDefaultHTML(tpl, name, domain string) string {
	s := strings.ReplaceAll(tpl, "{{name}}", html.EscapeString(name))
	s = strings.ReplaceAll(s, "{{domain}}", html.EscapeString(domain))
	return s
}

// prepareSiteRoot 先建站点目录与对应项目类型的默认入口文件，再设置属主。
func prepareSiteRoot(site *Site) error {
	if site.Runtime == "proxy" {
		return nil
	}
	root := strings.TrimSpace(site.Root)
	if !filepath.IsAbs(root) || strings.Contains(root, "..") {
		return fmt.Errorf("网站目录必须为安全的绝对路径")
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return fmt.Errorf("创建站点目录失败: %v", err)
	}
	g := loadSiteGlobals()
	domain := ""
	if len(site.Domains) > 0 {
		domain = site.Domains[0]
	}
	html := renderDefaultHTML(g.DefaultHTML, site.Name, domain)
	files := map[string]string{}
	switch site.Runtime {
	case "php":
		if site.PhpMode == "fpm" || site.PhpMode == "cli" {
			files["index.php"] = fmt.Sprintf("<?php\n// %s · %s\nheader('Content-Type: text/html; charset=utf-8');\n?>\n%s",
				phpComment(site.Name), phpComment(domain), strings.TrimPrefix(html, "<!doctype html>"))
		} else {
			files["index.html"] = html
		}
	case "node":
		port := site.ProjectPort
		if port < 1 {
			port = 3000
		}
		files["app.js"] = fmt.Sprintf(`const http = require('http');
const port = Number(process.env.APP_PORT || process.env.PORT || %d);
http.createServer((req, res) => {
  res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
  res.end(%q);
}).listen(port, '0.0.0.0', () => console.log('listening on ' + port));
`, port, html)
		files["package.json"] = fmt.Sprintf("{\n  \"name\": \"panel-site-%d\",\n  \"version\": \"1.0.0\",\n  \"main\": \"app.js\",\n  \"scripts\": { \"start\": \"node app.js\" }\n}\n", site.ID)
	case "python":
		port := site.ProjectPort
		if port < 1 {
			port = 8000
		}
		files["app.py"] = fmt.Sprintf(`import os
from http.server import BaseHTTPRequestHandler, HTTPServer

HTML = %q
PORT = int(os.environ.get('APP_PORT') or os.environ.get('PORT') or %d)

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header('Content-Type', 'text/html; charset=utf-8')
        self.end_headers()
        self.wfile.write(HTML.encode('utf-8'))

if __name__ == '__main__':
    HTTPServer(('0.0.0.0', PORT), Handler).serve_forever()
`, html, port)
	case "go":
		port := site.ProjectPort
		if port < 1 {
			port = 8080
		}
		files["go.mod"] = fmt.Sprintf("module panel/site%d\n\ngo 1.19\n", site.ID)
		files["main.go"] = fmt.Sprintf(`package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	port := os.Getenv("APP_PORT")
	if port == "" { port = "%d" }
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, %q)
	})
	http.ListenAndServe("0.0.0.0:"+port, nil)
}
`, port, html)
	case "java":
		port := site.ProjectPort
		if port < 1 {
			port = 8090
		}
		files["index.html"] = html
		files["README.txt"] = fmt.Sprintf("Java 项目目录\n\n部署方式=运行环境：放入可执行的 app.jar 或编译 Main.java 后启动\n部署方式=二进制：放入可执行文件并配置启动命令\n默认项目端口：%d\n", port)
		files["Main.java"] = fmt.Sprintf(`import com.sun.net.httpserver.*;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;

public class Main {
  public static void main(String[] args) throws Exception {
    int port = Integer.parseInt(System.getenv().getOrDefault("APP_PORT", "%d"));
    HttpServer s = HttpServer.create(new InetSocketAddress("0.0.0.0", port), 0);
    s.createContext("/", ex -> {
      byte[] body = %q.getBytes(StandardCharsets.UTF_8);
      ex.getResponseHeaders().set("Content-Type", "text/html; charset=utf-8");
      ex.sendResponseHeaders(200, body.length);
      ex.getResponseBody().write(body);
      ex.close();
    });
    s.start();
  }
}
`, port, html)
	default:
		files["index.html"] = html
	}
	for name, content := range files {
		p := filepath.Join(root, name)
		if _, err := os.Stat(p); os.IsNotExist(err) {
			if err := os.WriteFile(p, []byte(content), 0644); err != nil {
				return fmt.Errorf("写入默认页 %s 失败: %v", name, err)
			}
		}
	}
	if _, ok := files["Main.java"]; ok {
		buildDefaultJavaJar(root)
	}
	applySiteOwner(root, site.RunUser)
	return nil
}

// 将默认 Main.java 编译并打包为 app.jar，匹配表单默认启动命令 java -jar app.jar
func buildDefaultJavaJar(root string) {
	if _, err := exec.LookPath("javac"); err != nil {
		return
	}
	if _, err := exec.LookPath("jar"); err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(root, "app.jar")); err == nil {
		return
	}
	src, err := os.ReadFile(filepath.Join(root, "Main.java"))
	if err != nil {
		return
	}
	tmp, err := os.MkdirTemp("", "panel-java-*")
	if err != nil {
		return
	}
	defer os.RemoveAll(tmp)
	if err := os.WriteFile(filepath.Join(tmp, "Main.java"), src, 0644); err != nil {
		return
	}
	jc := exec.Command("javac", "-encoding", "UTF-8", "Main.java")
	jc.Dir = tmp
	if out, err := jc.CombinedOutput(); err != nil {
		_ = out
		return
	}
	jarCmd := exec.Command("jar", "cfe", filepath.Join(root, "app.jar"), "Main", "Main.class")
	jarCmd.Dir = tmp
	if out, err := jarCmd.CombinedOutput(); err != nil {
		_ = out
		return
	}
	_ = os.Chmod(filepath.Join(root, "app.jar"), 0644)
}

func phpComment(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "*/", ""), "\n", " ")
}

func applySiteOwner(root, runUser string) {
	user := strings.TrimSpace(runUser)
	if user == "" || user == "www" {
		user = "www-data"
	}
	if _, err := exec.LookPath("chown"); err != nil {
		return
	}
	_ = exec.Command("chown", "-R", user+":"+user, root).Run()
}

// 项目进程托管（systemd）
func siteServiceName(id int64) string {
	return fmt.Sprintf("panel-site-%d.service", id)
}

func siteUnitPath(id int64) string {
	return filepath.Join(siteUnitDir, siteServiceName(id))
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func siteLaunchCommand(site *Site) string {
	cmd := strings.TrimSpace(site.StartCommand)
	if cmd != "" {
		return cmd
	}
	switch site.Runtime {
	case "node":
		pkg := site.Pkg
		switch pkg {
		case "yarn":
			return "yarn start"
		case "pnpm":
			return "pnpm start"
		default:
			f := site.StartFile
			if f == "" {
				f = "app.js"
			}
			return "npm start || node " + f
		}
	case "python":
		f := site.StartFile
		if f == "" {
			f = "app.py"
		}
		switch site.PythonMode {
		case "gunicorn":
			return fmt.Sprintf("gunicorn -b 0.0.0.0:%d app:app", site.ProjectPort)
		case "uwsgi":
			return fmt.Sprintf("uwsgi --http 0.0.0.0:%d --wsgi-file %s", site.ProjectPort, f)
		default:
			return "python3 " + f
		}
	case "go":
		if site.DeployMode == "binary" {
			f := site.StartFile
			if f == "" {
				f = "main"
			}
			return "./" + strings.TrimPrefix(f, "./")
		}
		return "go run ."
	case "java":
		if site.DeployMode == "binary" {
			f := site.StartFile
			if f == "" {
				f = "app"
			}
			return "./" + strings.TrimPrefix(f, "./")
		}
		f := site.StartFile
		if f == "" || !strings.HasSuffix(f, ".jar") {
			f = "app.jar"
		}
		return "java -jar " + f
	case "php":
		if site.PhpMode == "cli" {
			f := site.StartFile
			if f == "" {
				f = "index.php"
			}
			return "php -S 0.0.0.0:" + strconv.Itoa(site.ProjectPort) + " " + f
		}
	}
	return ""
}

func writeProjectUnit(site *Site) (string, error) {
	cmd := siteLaunchCommand(site)
	if cmd == "" {
		return "", nil
	}
	user := strings.TrimSpace(site.RunUser)
	if user == "" || user == "www" {
		user = "www-data"
	}
	if err := exec.Command("id", user).Run(); err != nil {
		user = "www-data"
	}
	port := site.ProjectPort
	if port < 1 {
		port = 3000
	}
	envPath := "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	if site.Runtime == "go" {
		envPath = "/usr/local/go/bin:" + envPath
	}
	homeDir := filepath.Join("/opt/panel-go/data/homes", user)
	cacheDir := "/opt/panel-go/data/go-build-cache"
	_ = os.MkdirAll(homeDir, 0755)
	_ = exec.Command("chown", user+":"+user, homeDir).Run()
	_ = os.MkdirAll(cacheDir, 0755)
	_ = exec.Command("chown", user+":"+user, cacheDir).Run()
	content := fmt.Sprintf(`[Unit]
Description=Panel site %d (%s)
After=network.target

[Service]
Type=simple
WorkingDirectory=%s
User=%s
Environment=PATH=%s
Environment=HOME=%s
Environment=GOCACHE=%s
Environment=APP_PORT=%d
Environment=PORT=%d
ExecStart=/bin/bash -lc %s
Restart=always
RestartSec=3
StandardOutput=append:/var/log/nginx/panel-site-%d.project.log
StandardError=append:/var/log/nginx/panel-site-%d.project.log

[Install]
WantedBy=multi-user.target
`, site.ID, site.Runtime, site.Root, user, envPath, homeDir, cacheDir, port, port, shellQuote(cmd), site.ID, site.ID)
	if err := os.WriteFile(siteUnitPath(site.ID), []byte(content), 0644); err != nil {
		return "", err
	}
	return siteServiceName(site.ID), nil
}

func systemctl(args ...string) (string, error) {
	out, err := exec.Command("systemctl", args...).CombinedOutput()
	if err != nil {
		return strings.TrimSpace(string(out)), err
	}
	return strings.TrimSpace(string(out)), nil
}

func startProjectService(site *Site) error {
	name, err := writeProjectUnit(site)
	if err != nil || name == "" {
		return err
	}
	if _, err := systemctl("daemon-reload"); err != nil {
		return fmt.Errorf("systemd 重载失败: %v", err)
	}
	if out, err := systemctl("enable", name); err != nil {
		return fmt.Errorf("启用项目服务失败: %s", out)
	}
	if out, err := systemctl("restart", name); err != nil {
		return fmt.Errorf("启动项目服务失败: %s", out)
	}
	return nil
}

func stopProjectService(id int64) {
	name := siteServiceName(id)
	if _, err := os.Stat(siteUnitPath(id)); err != nil {
		return
	}
	_, _ = systemctl("disable", name)
	_, _ = systemctl("stop", name)
	_ = os.Remove(siteUnitPath(id))
	_, _ = systemctl("daemon-reload")
}

func siteProjectActive(id int64) bool {
	name := siteServiceName(id)
	out, err := exec.Command("systemctl", "is-active", name).Output()
	return err == nil && strings.TrimSpace(string(out)) == "active"
}

// 等待项目端口就绪（Go 首次编译等场景），超时不阻塞建站，仅返回提示。
func waitProjectPort(port int, seconds int) bool {
	if port < 1 || port > 65535 {
		return true
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(400 * time.Millisecond)
	}
	return false
}
