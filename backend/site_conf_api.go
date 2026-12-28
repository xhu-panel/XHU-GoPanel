package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 站点设置弹窗（昆仑 SiteConfModal）聚合接口：项目状态、模块、Composer、PHP 版本、映射、日志。

func handleSiteSettings(w http.ResponseWriter, r *http.Request, store *SiteStore, certs *CertStore, id string) {
	site, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	cfg, err := store.GetConfig(id)
	if err != nil {
		fail(w, err.Error())
		return
	}
	phpVersions := []map[string]string{}
	if out, err := exec.Command("bash", "-lc", "ls -1 /usr/bin/php*.[0-9] 2>/dev/null").Output(); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			ver := strings.TrimPrefix(filepath.Base(line), "php")
			phpVersions = append(phpVersions, map[string]string{"value": ver, "label": "PHP " + ver})
		}
	}
	if len(phpVersions) == 0 && runtimeInstalled("php") {
		phpVersions = append(phpVersions, map[string]string{"value": "8.2", "label": "PHP 8.2"})
	}
	ok(w, map[string]interface{}{
		"site":           site,
		"config":         cfg,
		"rewriteOptions": rewriteOptions(),
		"phpVersions":    phpVersions,
		"runtimes":       detectRuntimes(),
		"project":        siteProjectStatus(site),
		"modules":        siteProjectModules(site),
		"projectLogs":    readTailLines(fmt.Sprintf("/var/log/nginx/panel-site-%d.project.log", site.ID), 120),
		"certs":          certs.list(),
		"sslBrands":      sslBrands(),
	})
}

func readTailLines(path string, max int) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return []string{}
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > max {
		lines = lines[len(lines)-max:]
	}
	return lines
}

func siteProjectStatus(site *Site) map[string]interface{} {
	res := map[string]interface{}{
		"active": false, "pid": 0, "memory": "", "uptime": "", "port": site.ProjectPort,
	}
	unit := siteServiceName(site.ID)
	out, err := exec.Command("systemctl", "is-active", unit).Output()
	if err != nil {
		return res
	}
	res["active"] = strings.TrimSpace(string(out)) == "active"
	if !res["active"].(bool) {
		return res
	}
	if b, err := exec.Command("systemctl", "show", unit, "-p", "MainPID", "--value").Output(); err == nil {
		var pid int
		fmt.Sscanf(strings.TrimSpace(string(b)), "%d", &pid)
		if pid > 0 {
			res["pid"] = pid
			if ps, err := exec.Command("ps", "-p", fmt.Sprintf("%d", pid), "-o", "rss=,etime=").Output(); err == nil {
				fields := strings.Fields(string(ps))
				if len(fields) >= 2 {
					var kb int64
					fmt.Sscanf(fields[0], "%d", &kb)
					res["memory"] = fmt.Sprintf("%.1f MB", float64(kb)/1024)
					res["uptime"] = fields[1]
				}
			}
		}
	}
	return res
}

func siteProjectModules(site *Site) []map[string]string {
	items := []map[string]string{}
	root := strings.TrimRight(site.Root, "/")
	switch site.Runtime {
	case "node":
		b, err := os.ReadFile(filepath.Join(root, "package.json"))
		if err != nil {
			return items
		}
		var pkg struct {
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
		}
		if json.Unmarshal(b, &pkg) != nil {
			return items
		}
		for k, v := range pkg.Dependencies {
			items = append(items, map[string]string{"name": k, "version": v})
		}
		for k, v := range pkg.DevDependencies {
			items = append(items, map[string]string{"name": k, "version": v + " (dev)"})
		}
	case "python":
		b, err := os.ReadFile(filepath.Join(root, "requirements.txt"))
		if err != nil {
			return items
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "==", 2)
			item := map[string]string{"name": parts[0], "version": ""}
			if len(parts) > 1 {
				item["version"] = parts[1]
			}
			items = append(items, item)
		}
	case "go":
		b, err := os.ReadFile(filepath.Join(root, "go.mod"))
		if err != nil {
			return items
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "require ") {
				fields := strings.Fields(strings.TrimPrefix(line, "require "))
				if len(fields) >= 2 {
					items = append(items, map[string]string{"name": strings.Trim(fields[0], "\""), "version": fields[1]})
				}
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i]["name"] < items[j]["name"] })
	return items
}

func handleSiteComposer(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	site, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	var body struct {
		Version string `json:"version"`
		Args    string `json:"args"`
		Cmd     string `json:"cmd"`
		Repo    string `json:"repo"`
		Dir     string `json:"dir"`
	}
	if err := decodeJSON(r, &body); err != nil {
		fail(w, "参数错误")
		return
	}
	composer, err := exec.LookPath("composer")
	if err != nil {
		fail(w, "尚未安装 Composer，请先到软件商店安装")
		return
	}
	args := strings.TrimSpace(body.Args)
	if args != "install" && args != "update" {
		args = "install"
	}
	cmdArgs := []string{composer, args, "--no-interaction"}
	if strings.TrimSpace(body.Cmd) != "" {
		cmdArgs = []string{composer, strings.TrimSpace(body.Cmd)}
	}
	dir := strings.TrimSpace(body.Dir)
	if dir == "" || !filepath.IsAbs(dir) || strings.Contains(dir, "..") {
		dir = site.Root
	}
	if body.Repo == "packagist" {
		cmdArgs = append(cmdArgs, "--working-dir="+dir)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmdArgs = append([]string{"runuser", "-u", "www-data", "--", "env", "HOME=/tmp", "php"}, cmdArgs...)
	cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		fail(w, "Composer 执行失败: "+strings.TrimSpace(string(out))[:minLen(len(out), 600)])
		return
	}
	ok(w, map[string]interface{}{"output": strings.TrimSpace(string(out)), "dir": dir})
}

func minLen(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func handleSiteProjectAction(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	site, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &body); err != nil {
		fail(w, "参数错误")
		return
	}
	unit := siteServiceName(site.ID)
	switch body.Action {
	case "start":
		if _, err := store.Toggle(id, true); err != nil {
			fail(w, err.Error())
			return
		}
	case "stop":
		if _, err := store.Toggle(id, false); err != nil {
			fail(w, err.Error())
			return
		}
	case "restart":
		if err := exec.Command("systemctl", "restart", unit).Run(); err != nil {
			fail(w, "重启失败: "+err.Error())
			return
		}
	default:
		fail(w, "不支持的操作")
		return
	}
	updated, _ := store.Get(id)
	ok(w, map[string]interface{}{"site": updated, "project": siteProjectStatus(updated)})
}

func handleSiteProjectDeps(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	site, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	var cmdArgs []string
	switch site.Runtime {
	case "node":
		bin := "npm"
		if site.Pkg == "yarn" {
			bin = "yarn"
		} else if site.Pkg == "pnpm" {
			bin = "pnpm"
		}
		cmdArgs = []string{bin, "install", "--no-audit", "--no-fund"}
	case "python":
		cmdArgs = []string{"pip3", "install", "-r", "requirements.txt"}
	case "go":
		cmdArgs = []string{"go", "mod", "download"}
	default:
		fail(w, "当前项目类型无需安装依赖")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	args := append([]string{"runuser", "-u", "www-data", "--", "env", "HOME=/tmp", "GOCACHE=/tmp/go-build"}, cmdArgs...)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = site.Root
	out, err := cmd.CombinedOutput()
	if err != nil {
		fail(w, "安装依赖失败: "+strings.TrimSpace(string(out))[:minLen(len(out), 600)])
		return
	}
	ok(w, map[string]interface{}{"output": strings.TrimSpace(string(out)), "modules": siteProjectModules(site)})
}

func handleSitePHPVersion(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	var body struct {
		Version    string `json:"version"`
		PHPSession bool   `json:"phpSession"`
		CustomFPM  string `json:"customFpm"`
	}
	if err := decodeJSON(r, &body); err != nil {
		fail(w, "参数错误")
		return
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	site, _ := store.find(id)
	if site == nil {
		fail(w, "站点不存在")
		return
	}
	if site.Runtime != "php" {
		fail(w, "仅 PHP 站点可切换 PHP 版本")
		return
	}
	cfg := store.configs[site.ID]
	switch body.Version {
	case "static":
		site.PhpMode = "static"
		site.RuntimeVersion = ""
		cfg.CustomFPM = ""
	case "custom":
		if strings.TrimSpace(body.CustomFPM) == "" {
			fail(w, "请填写自定义 FPM 地址")
			return
		}
		site.PhpMode = "fpm"
		site.RuntimeVersion = "custom"
		cfg.CustomFPM = strings.TrimSpace(body.CustomFPM)
	default:
		site.PhpMode = "fpm"
		site.RuntimeVersion = strings.TrimSpace(body.Version)
		cfg.CustomFPM = ""
	}
	cfg.PHPSession = body.PHPSession
	store.configs[site.ID] = cfg
	if site.Enabled {
		if err := applyNginx(site, cfg); err != nil {
			fail(w, err.Error())
			return
		}
	}
	if err := store.persist(); err != nil {
		fail(w, err.Error())
		return
	}
	ok(w, map[string]interface{}{"site": site, "config": cfg})
}
