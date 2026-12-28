package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func decodeJSON(r *http.Request, v interface{}) error {
	return json.NewDecoder(r.Body).Decode(v)
}

// 网站高级设置：默认页面、默认站点、默认文档、站点分类、运行环境与虚拟环境、容器端口、证书。

func handleSiteGlobals(w http.ResponseWriter, r *http.Request, store *SiteStore) {
	switch r.Method {
	case http.MethodGet:
		ok(w, map[string]interface{}{
			"globals":        loadSiteGlobals(),
			"runtimes":       detectRuntimes(),
			"rewriteOptions": rewriteOptions(),
			"categories":     loadSiteGlobals().Categories,
			"defaultSite":    loadSiteGlobals().DefaultSite,
		})
	case http.MethodPut:
		var g DefaultPageGlobals
		if err := decodeJSON(r, &g); err != nil {
			fail(w, "参数错误: "+err.Error())
			return
		}
		old := loadSiteGlobals()
		if len(g.Categories) == 0 {
			g.Categories = old.Categories
		}
		if len(g.DefaultIndex) == 0 {
			g.DefaultIndex = old.DefaultIndex
		}
		if g.DefaultHTML == "" {
			g.DefaultHTML = old.DefaultHTML
		}
		if len(g.Runtimes) == 0 {
			g.Runtimes = old.Runtimes
		}
		if len(g.Venvironments) == 0 {
			g.Venvironments = old.Venvironments
		}
		if g.DefaultSite == "" {
			g.DefaultSite = old.DefaultSite
		}
		if err := saveSiteGlobals(g); err != nil {
			fail(w, err.Error())
			return
		}
		if err := applyDefaultSite(g.DefaultSite); err != nil {
			fail(w, err.Error())
			return
		}
		// 同步已启用站点的默认文档
		store.SyncAllNginx()
		ok(w, g)
	default:
		fail(w, "不支持的请求方法")
	}
}

func applyDefaultSite(domain string) error {
	// 面板自身占用 80 default_server，默认站点仅做配置记录，避免与面板入口冲突。
	return nil
}

var venvNameRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_\-]{0,31}$`)

func handleSiteRuntimes(w http.ResponseWriter, r *http.Request) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	seg := strings.Split(p, "/")
	g := loadSiteGlobals()
	switch {
	case len(seg) == 2 && r.Method == http.MethodGet:
		ok(w, map[string]interface{}{"items": detectRuntimes(), "globals": g})
	case len(seg) == 3 && seg[2] == "default" && r.Method == http.MethodPost:
		var body struct {
			Kind    string `json:"kind"`
			Version string `json:"version"`
		}
		if err := decodeJSON(r, &body); err != nil {
			fail(w, "参数错误")
			return
		}
		found := false
		for i := range g.Runtimes {
			if g.Runtimes[i].Kind == body.Kind {
				g.Runtimes[i].Version = body.Version
				found = true
			}
		}
		if !found {
			g.Runtimes = append(g.Runtimes, struct {
				Kind    string `json:"kind"`
				Version string `json:"version"`
			}{Kind: body.Kind, Version: body.Version})
		}
		if err := saveSiteGlobals(g); err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, g.Runtimes)
	case len(seg) == 3 && seg[2] == "venv" && r.Method == http.MethodPost:
		var body struct {
			Name     string `json:"name"`
			Packages string `json:"packages"`
		}
		if err := decodeJSON(r, &body); err != nil {
			fail(w, "参数错误")
			return
		}
		name := strings.TrimSpace(body.Name)
		if !venvNameRe.MatchString(name) {
			fail(w, "虚拟环境名称需字母开头，最多 32 位")
			return
		}
		dir := filepath.Join("/opt/panel-go/venvs", name)
		if out, err := exec.Command("python3", "-m", "venv", dir).CombinedOutput(); err != nil {
			fail(w, "创建虚拟环境失败: "+strings.TrimSpace(string(out)))
			return
		}
		if pkgs := strings.TrimSpace(body.Packages); pkgs != "" {
			_ = exec.Command(filepath.Join(dir, "bin", "pip"), append([]string{"install"}, strings.Fields(pkgs)...)...).Run()
		}
		for i := range g.Venvironments {
			if g.Venvironments[i].Name == name {
				g.Venvironments[i].Packages = body.Packages
				_ = saveSiteGlobals(g)
				ok(w, g.Venvironments)
				return
			}
		}
		g.Venvironments = append(g.Venvironments, struct {
			Name     string `json:"name"`
			Runtime  string `json:"runtime"`
			Packages string `json:"packages"`
		}{Name: name, Runtime: "python", Packages: body.Packages})
		_ = saveSiteGlobals(g)
		ok(w, g.Venvironments)
	case len(seg) == 3 && seg[2] == "venv" && r.Method == http.MethodDelete:
		name := r.URL.Query().Get("name")
		if !venvNameRe.MatchString(name) {
			fail(w, "虚拟环境名称无效")
			return
		}
		_ = os.RemoveAll(filepath.Join("/opt/panel-go/venvs", name))
		rest := make([]struct {
			Name     string `json:"name"`
			Runtime  string `json:"runtime"`
			Packages string `json:"packages"`
		}, 0)
		for _, v := range g.Venvironments {
			if v.Name != name {
				rest = append(rest, v)
			}
		}
		g.Venvironments = rest
		_ = saveSiteGlobals(g)
		ok(w, g.Venvironments)
	default:
		fail(w, "接口不存在")
	}
}

func handleSiteContainers(w http.ResponseWriter, r *http.Request) {
	items := []map[string]string{}
	if _, err := exec.LookPath("docker"); err != nil {
		ok(w, map[string]interface{}{"items": items})
		return
	}
	out, err := exec.Command("docker", "ps", "--format", "{{.Names}}\t{{.Ports}}").Output()
	if err != nil {
		ok(w, map[string]interface{}{"items": items})
		return
	}
	portRe := regexp.MustCompile(`(?:0\.0\.0\.0|127\.0\.0\.1|::):([0-9]+)->[0-9]+/tcp`)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) < 2 {
			continue
		}
		for _, m := range portRe.FindAllStringSubmatch(parts[1], -1) {
			items = append(items, map[string]string{
				"label": fmt.Sprintf("%s :%s", parts[0], m[1]),
				"value": "http://127.0.0.1:" + m[1],
				"name":  parts[0],
				"port":  m[1],
			})
		}
	}
	ok(w, map[string]interface{}{"items": items})
}

func handleSiteCert(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	var body struct {
		CertPEM string `json:"certPem"`
		KeyPEM  string `json:"keyPem"`
		SSL     bool   `json:"ssl"`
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
	if body.CertPEM != "" || body.KeyPEM != "" {
		if !strings.Contains(body.CertPEM, "BEGIN CERTIFICATE") || !strings.Contains(body.KeyPEM, "PRIVATE KEY") {
			fail(w, "证书或私钥格式不正确")
			return
		}
		site.CertPEM = body.CertPEM
		site.KeyPEM = body.KeyPEM
		if _, err := ensureSiteCert(site); err != nil {
			fail(w, err.Error())
			return
		}
		if issuer, algo, _, expire, names, err := parseCertMeta(body.CertPEM); err == nil {
			site.SSLIssuer = issuer
			site.SSLAlgo = algo
			site.SSLCertDomains = names
			if t, err := time.Parse("2006-01-02", expire); err == nil {
				ms := t.AddDate(0, 0, 1).UnixMilli()
				site.SSLExpireAt = &ms
			}
		}
	}
	site.SSL = body.SSL
	if site.SSL {
		cert, _ := siteCertFiles(site.ID)
		if _, err := os.Stat(cert); err != nil {
			site.SSL = false
			fail(w, "尚未部署证书，请先上传证书与私钥")
			return
		}
		if site.SSLExpireAt == nil {
			t := time.Now().AddDate(0, 3, 0).UnixMilli()
			site.SSLExpireAt = &t
		}
	} else {
		site.SSLExpireAt = nil
		site.SSLIssuer = ""
		site.SSLAlgo = ""
		site.SSLCertDomains = nil
		if body.CertPEM == "" && body.KeyPEM == "" {
			site.CertPEM = ""
			site.KeyPEM = ""
			cert, key := siteCertFiles(site.ID)
			_ = os.Remove(cert)
			_ = os.Remove(key)
		}
	}
	if site.Enabled {
		if err := applyNginx(site, store.configs[site.ID]); err != nil {
			fail(w, err.Error())
			return
		}
	}
	if err := store.persist(); err != nil {
		fail(w, err.Error())
		return
	}
	ok(w, map[string]interface{}{"ssl": site.SSL, "sslExpireAt": site.SSLExpireAt})
}
