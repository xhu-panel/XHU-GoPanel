package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Site struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	Domains        []string `json:"domains"`
	Root           string   `json:"root"`
	Port           int      `json:"port"`
	Runtime        string   `json:"runtime"`
	RuntimeVersion string   `json:"runtimeVersion"`
	ProxyTarget    string   `json:"proxyTarget"`
	SSL            bool     `json:"ssl"`
	SSLExpireAt    *int64   `json:"sslExpireAt"`
	SSLIssuer      string   `json:"sslIssuer,omitempty"`
	SSLAlgo        string   `json:"sslAlgo,omitempty"`
	SSLCertDomains []string `json:"sslCertDomains,omitempty"`
	Status         string   `json:"status"`
	Enabled        bool     `json:"enabled"`
	ExpireAt       *int64   `json:"expireAt"`
	CreatedAt      int64    `json:"createdAt"`
	Remark         string   `json:"remark"`
	Category       string   `json:"category"`
	ExpireText     string   `json:"expireText"`
	DBMode         string   `json:"dbMode"`
	DBVersion      string   `json:"dbVersion"`
	DBPort         int      `json:"dbPort"`
	DBName         string   `json:"dbName"`
	DBUser         string   `json:"dbUser"`
	DBPassword     string   `json:"dbPassword"`
	FTPUser        string   `json:"ftpUser"`
	FTPPassword    string   `json:"ftpPassword"`
	DeployMode     string   `json:"deployMode"`
	StartMode      string   `json:"startMode"`
	StartFile      string   `json:"startFile"`
	StartCommand   string   `json:"startCommand"`
	ProjectPort    int      `json:"projectPort"`
	RunUser        string   `json:"runUser"`
	PhpMode        string   `json:"phpMode"`
	Pkg            string   `json:"pkg"`
	PythonMode     string   `json:"pythonMode"`
	Rewrite        string   `json:"rewrite"`
	CertPEM        string   `json:"certPem,omitempty"`
	KeyPEM         string   `json:"keyPem,omitempty"`
	Warning        string   `json:"warning,omitempty"`
}

type AuthRule struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	User string `json:"user"`
	Pass string `json:"pass"`
}

type DenyRule struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Dir    string `json:"dir"`
	Suffix string `json:"suffix"`
}

type SubdirBind struct {
	ID      int64  `json:"id"`
	Domain  string `json:"domain"`
	Port    int    `json:"port"`
	Path    string `json:"path"`
	Rewrite string `json:"rewrite"`
}

type RedirectRule struct {
	ID      int64  `json:"id"`
	Type    string `json:"type"`
	Mode    string `json:"mode"`
	From    string `json:"from"`
	To      string `json:"to"`
	HoldURI bool   `json:"holdUri"`
	Enabled bool   `json:"enabled"`
}

type ProxyRule struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Dir     string `json:"dir"`
	Target  string `json:"target"`
	Host    string `json:"host"`
	Cache   bool   `json:"cache"`
	Enabled bool   `json:"enabled"`
}

type HotlinkConfig struct {
	Enabled      bool   `json:"enabled"`
	Suffix       string `json:"suffix"`
	Domains      string `json:"domains"`
	Response     string `json:"response"`
	EmptyReferer bool   `json:"emptyReferer"`
}

type TrafficConfig struct {
	On        bool `json:"on"`
	Plan      int  `json:"plan"`
	PerServer int  `json:"perServer"`
	PerIP     int  `json:"perIp"`
	LimitRate int  `json:"limitRate"`
}

type IPListConfig struct {
	Mode string   `json:"mode"`
	IPs  []string `json:"ips"`
}

type SiteConfig struct {
	Index            []string       `json:"index"`
	Rewrite          string         `json:"rewrite"`
	RewritePreset    string         `json:"rewritePreset"`
	DirectoryListing bool           `json:"directoryListing"`
	AntiHotlink      bool           `json:"antiHotlink"`
	Gzip             bool           `json:"gzip"`
	AccessLog        bool           `json:"accessLog"`
	ErrorLog         bool           `json:"errorLog"`
	MaxBodySize      string         `json:"maxBodySize"`
	RunPath          string         `json:"runPath"`
	OpenBasedir      bool           `json:"openBasedir"`
	PHPSession       bool           `json:"phpSession"`
	CustomFPM        string         `json:"customFpm"`
	Auths            []AuthRule     `json:"auths"`
	Denies           []DenyRule     `json:"denies"`
	Traffic          TrafficConfig  `json:"traffic"`
	Subdirs          []SubdirBind   `json:"subdirs"`
	Redirects        []RedirectRule `json:"redirects"`
	Proxies          []ProxyRule    `json:"proxies"`
	Hotlink          HotlinkConfig  `json:"hotlink"`
	ForceHTTPS       bool           `json:"forceHttps"`
	HSTS             bool           `json:"hsts"`
	IPList           IPListConfig   `json:"ipList"`
	Mapped           bool           `json:"mapped"`
}

func defaultSiteConfig() SiteConfig {
	return SiteConfig{
		Index:       []string{"index.html", "index.htm", "index.php", "default.html", "default.htm", "default.php"},
		Rewrite:     "try_files $uri $uri/ =404;",
		Gzip:        true,
		AccessLog:   true,
		ErrorLog:    true,
		MaxBodySize: "50m",
		OpenBasedir: true,
		Hotlink:     HotlinkConfig{Suffix: "jpg,jpeg,gif,png,js,css", Response: "404", EmptyReferer: true},
	}
}

type SiteStore struct {
	mu      sync.Mutex
	path    string
	sites   []*Site
	configs map[int64]SiteConfig
	nextID  int64
}

const nginxSiteDir = "/etc/nginx/conf.d"
const siteRootBase = "/www/wwwroot"

func NewSiteStore(path string) (*SiteStore, error) {
	s := &SiteStore{path: path, configs: map[int64]SiteConfig{}, sites: []*Site{}}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		var saved struct {
			Sites   []*Site               `json:"sites"`
			Configs map[string]SiteConfig `json:"configs"`
		}
		if err := json.Unmarshal(b, &saved); err != nil {
			return nil, fmt.Errorf("parse sites.json: %w", err)
		}
		s.sites = saved.Sites
		for k, v := range saved.Configs {
			var id int64
			fmt.Sscanf(k, "%d", &id)
			s.configs[id] = v
		}
		for _, item := range s.sites {
			if item.ID > s.nextID {
				s.nextID = item.ID
			}
			item.syncStatus()
		}
	}
	return s, nil
}

func (s *SiteStore) persist() error {
	cfg := map[string]SiteConfig{}
	for k, v := range s.configs {
		cfg[fmt.Sprintf("%d", k)] = v
	}
	b, err := json.MarshalIndent(map[string]interface{}{"sites": s.sites, "configs": cfg}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (site *Site) syncStatus() {
	if site.ExpireAt != nil && *site.ExpireAt > 0 && *site.ExpireAt < time.Now().UnixMilli() {
		site.Status = "expired"
		site.Enabled = false
	} else if site.Enabled {
		site.Status = "running"
	} else {
		site.Status = "stopped"
	}
}

func (s *SiteStore) find(id string) (*Site, int) {
	for i, item := range s.sites {
		if fmt.Sprintf("%d", item.ID) == id {
			return item, i
		}
	}
	return nil, -1
}

func copySiteMeta(dst, src *Site) {
	dst.Category = src.Category
	dst.ExpireText = src.ExpireText
	dst.DBMode = src.DBMode
	dst.DBVersion = src.DBVersion
	dst.DBPort = src.DBPort
	dst.DBName = src.DBName
	dst.DBUser = src.DBUser
	dst.DBPassword = src.DBPassword
	dst.FTPUser = src.FTPUser
	dst.FTPPassword = src.FTPPassword
	dst.DeployMode = src.DeployMode
	dst.StartMode = src.StartMode
	dst.StartFile = src.StartFile
	dst.StartCommand = src.StartCommand
	dst.ProjectPort = src.ProjectPort
	dst.RunUser = src.RunUser
	dst.PhpMode = src.PhpMode
	dst.Pkg = src.Pkg
	dst.PythonMode = src.PythonMode
	dst.Rewrite = src.Rewrite
	dst.CertPEM = src.CertPEM
	dst.KeyPEM = src.KeyPEM
}

func (s *SiteStore) List(q, status, runtime string) map[string]interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]SiteListItem, 0, len(s.sites))
	q = strings.ToLower(strings.TrimSpace(q))
	for _, item := range s.sites {
		item.syncStatus()
		if q != "" {
			hit := strings.Contains(strings.ToLower(item.Name), q)
			for _, d := range item.Domains {
				if strings.Contains(strings.ToLower(d), q) {
					hit = true
				}
			}
			if !hit {
				continue
			}
		}
		if status != "" && status != "all" && item.Status != status {
			continue
		}
		if runtime != "" && runtime != "all" && item.Runtime != runtime {
			continue
		}
		items = append(items, SiteListItem{
			Site:         item,
			RequestCount: countSiteRequests(item),
			BackupCount:  len(listBackups(item.ID)),
			WAFEnabled:   false,
		})
	}
	return map[string]interface{}{"items": items, "total": len(items)}
}

func (s *SiteStore) Status() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := map[string]int{"total": len(s.sites), "running": 0, "stopped": 0, "expired": 0}
	for _, item := range s.sites {
		item.syncStatus()
		res[item.Status]++
	}
	return res
}

func (s *SiteStore) Get(id string) (*Site, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, _ := s.find(id)
	if item == nil {
		return nil, false
	}
	item.syncStatus()
	return item, true
}

func (s *SiteStore) GetConfig(id string) (SiteConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, _ := s.find(id)
	if item == nil {
		return SiteConfig{}, fmt.Errorf("站点不存在")
	}
	if c, ok := s.configs[item.ID]; ok {
		return c, nil
	}
	return defaultSiteConfig(), nil
}

func (s *SiteStore) SaveConfig(w http.ResponseWriter, r *http.Request, id string) (SiteConfig, error) {
	var cfg SiteConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("参数错误: %v", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item, _ := s.find(id)
	if item == nil {
		return cfg, fmt.Errorf("站点不存在")
	}
	s.configs[item.ID] = cfg
	if err := s.persist(); err != nil {
		return cfg, err
	}
	if err := writeSiteHtpasswd(item, cfg); err != nil {
		return cfg, err
	}
	if item.Enabled {
		if err := applyNginx(item, cfg); err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

func (s *SiteStore) SyncAllNginx() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, item := range s.sites {
		item.syncStatus()
		cfg := s.configs[item.ID]
		if err := applyNginx(item, cfg); err != nil {
			return err
		}
		changed = true
	}
	if changed {
		return reloadNginx()
	}
	return nil
}

func handleSiteCreate(w http.ResponseWriter, r *http.Request, store *SiteStore) {
	var payload Site
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		fail(w, "参数错误: "+err.Error())
		return
	}
	site, err := store.Create(payload)
	if err != nil {
		fail(w, err.Error())
		return
	}
	ok(w, site)
}

func (s *SiteStore) Create(payload Site) (*Site, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	domains := make([]string, 0, len(payload.Domains))
	for _, d := range payload.Domains {
		d = strings.TrimSpace(d)
		if d != "" {
			domains = append(domains, d)
		}
	}
	if len(domains) == 0 {
		return nil, fmt.Errorf("请至少填写一个域名")
	}
	root := strings.TrimSpace(payload.Root)
	if root == "" {
		root = filepath.Join(siteRootBase, domains[0])
	}
	site := &Site{
		ID: s.nextID, Name: payload.Name, Domains: domains, Root: root,
		Port:    sitePort(payload.Port),
		Runtime: payload.Runtime, RuntimeVersion: payload.RuntimeVersion,
		ProxyTarget: payload.ProxyTarget, SSL: payload.SSL,
		SSLExpireAt: payload.SSLExpireAt, Enabled: false,
		ExpireAt: payload.ExpireAt, CreatedAt: time.Now().UnixMilli(),
		Remark: payload.Remark,
	}
	if site.SSL && site.SSLExpireAt == nil {
		t := time.Now().AddDate(0, 3, 0).UnixMilli()
		site.SSLExpireAt = &t
	}
	site.syncStatus()
	copySiteMeta(site, &payload)
	if site.PhpMode == "" {
		site.PhpMode = "fpm"
	}
	if site.RunUser == "" {
		site.RunUser = "www-data"
	}
	// 1) 先建目录与默认页
	if site.Runtime != "proxy" {
		if err := prepareSiteRoot(site); err != nil {
			return nil, err
		}
	}
	// 2) 随建站创建数据库与 FTP 账号
	if err := provisionSiteDB(site); err != nil {
		return nil, err
	}
	if err := provisionSiteFTP(site); err != nil {
		return nil, err
	}
	// 3) 按运行环境决定启用状态并部署
	ready, reason := siteRuntimeReady(site)
	site.Enabled = ready
	if ready {
		if _, err := ensureSiteCert(site); err != nil {
			return nil, fmt.Errorf("保存 SSL 证书失败: %v", err)
		}
		if err := applyNginx(site, defaultSiteConfig()); err != nil {
			site.Enabled = false
			return nil, err
		}
		if isProjectRuntime(site) {
			if err := startProjectService(site); err != nil {
				ready = false
				site.Enabled = false
				site.Warning = "项目进程启动失败：" + err.Error() + "，站点已保存为停止状态"
				_ = removeNginx(site.ID)
			} else if site.ProjectPort > 0 && !waitProjectPort(site.ProjectPort, 20) {
				site.Warning = "项目服务已启动，首次编译或初始化较慢，请稍候访问"
			}
		}
	} else {
		site.Warning = reason
	}
	site.syncStatus()
	s.sites = append([]*Site{site}, s.sites...)
	s.configs[site.ID] = defaultSiteConfig()
	if err := s.persist(); err != nil {
		return nil, err
	}
	return site, nil
}

func isProjectRuntime(site *Site) bool {
	return site.Runtime == "node" || site.Runtime == "python" || site.Runtime == "go" ||
		site.Runtime == "java" || (site.Runtime == "php" && site.PhpMode == "cli")
}

func siteRuntimeReady(site *Site) (bool, string) {
	switch site.Runtime {
	case "proxy":
		if strings.TrimSpace(site.ProxyTarget) == "" {
			return false, "反向代理目标地址为空，站点已保存为停止状态"
		}
		return true, ""
	case "php":
		if site.PhpMode == "static" {
			return true, ""
		}
		if site.PhpMode == "cli" {
			if runtimeInstalled("php") {
				return true, ""
			}
			return false, "尚未安装 PHP，站点已保存为停止状态，安装后即可启动"
		}
		_, sock := detectPHPFPM()
		if sock != "" {
			return true, ""
		}
		return false, "尚未安装 PHP-FPM，站点已保存为停止状态，安装后即可启动"
	case "node", "python", "go", "java":
		if site.DeployMode == "binary" {
			return true, ""
		}
		if runtimeInstalled(site.Runtime) {
			return true, ""
		}
		return false, "尚未安装 " + strings.ToUpper(site.Runtime) + " 运行环境，站点已保存为停止状态，安装后即可启动"
	default:
		return true, ""
	}
}

func handleSiteUpdate(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	var payload Site
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		fail(w, "参数错误: "+err.Error())
		return
	}
	site, err := store.Update(id, payload)
	if err != nil {
		fail(w, err.Error())
		return
	}
	ok(w, site)
}

func (s *SiteStore) Update(id string, payload Site) (*Site, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, _ := s.find(id)
	if item == nil {
		return nil, fmt.Errorf("站点不存在")
	}
	domains := make([]string, 0, len(payload.Domains))
	for _, d := range payload.Domains {
		d = strings.TrimSpace(d)
		if d != "" {
			domains = append(domains, d)
		}
	}
	if len(domains) == 0 {
		return nil, fmt.Errorf("请至少填写一个域名")
	}
	item.Name = payload.Name
	item.Domains = domains
	if payload.Port > 0 && payload.Port <= 65535 {
		item.Port = payload.Port
	}
	item.Runtime = payload.Runtime
	item.RuntimeVersion = payload.RuntimeVersion
	item.ProxyTarget = payload.ProxyTarget
	item.SSL = payload.SSL
	item.SSLExpireAt = payload.SSLExpireAt
	item.ExpireAt = payload.ExpireAt
	item.Remark = payload.Remark
	copySiteMeta(item, &payload)
	if strings.TrimSpace(payload.Root) != "" {
		item.Root = strings.TrimSpace(payload.Root)
	}
	if item.SSL && item.SSLExpireAt == nil {
		t := time.Now().AddDate(0, 3, 0).UnixMilli()
		item.SSLExpireAt = &t
	}
	item.syncStatus()
	if _, err := ensureSiteCert(item); err != nil {
		return nil, fmt.Errorf("保存 SSL 证书失败: %v", err)
	}
	if item.Enabled {
		if isProjectRuntime(item) {
			if err := startProjectService(item); err != nil {
				item.Warning = "项目进程重启失败：" + err.Error()
			}
		}
		if err := applyNginx(item, s.configs[item.ID]); err != nil {
			return nil, err
		}
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *SiteStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, idx := s.find(id)
	if item == nil {
		return fmt.Errorf("站点不存在")
	}
	if item.Enabled {
		if err := removeNginx(item.ID); err != nil {
			return err
		}
	}
	stopProjectService(item.ID)
	_ = os.Remove(fmt.Sprintf("/var/log/nginx/panel-site-%d.project.log", item.ID))
	_ = os.Remove(filepath.Join(siteRewriteDir, fmt.Sprintf("site-%d.conf", item.ID)))
	_ = os.Remove(siteHtpasswdPath(item.ID))
	_ = os.RemoveAll(filepath.Join(siteCertDir, fmt.Sprintf("site-%d", item.ID)))
	s.sites = append(s.sites[:idx], s.sites[idx+1:]...)
	delete(s.configs, item.ID)
	return s.persist()
}

func handleSiteToggle(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	var payload struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		fail(w, "参数错误: "+err.Error())
		return
	}
	site, err := store.Toggle(id, payload.Enabled)
	if err != nil {
		fail(w, err.Error())
		return
	}
	ok(w, site)
}

func (s *SiteStore) Toggle(id string, enabled bool) (*Site, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, _ := s.find(id)
	if item == nil {
		return nil, fmt.Errorf("站点不存在")
	}
	if item.ExpireAt != nil && *item.ExpireAt > 0 && *item.ExpireAt < time.Now().UnixMilli() {
		return nil, fmt.Errorf("站点已到期，无法启动")
	}
	item.Enabled = enabled
	item.syncStatus()
	cfg := s.configs[item.ID]
	if enabled {
		ready, reason := siteRuntimeReady(item)
		if !ready {
			item.Enabled = false
			item.syncStatus()
			return nil, fmt.Errorf("%s", reason)
		}
		if item.Runtime != "proxy" {
			if err := prepareSiteRoot(item); err != nil {
				item.Enabled = !enabled
				item.syncStatus()
				return nil, err
			}
		}
		if _, err := ensureSiteCert(item); err != nil {
			item.Enabled = !enabled
			item.syncStatus()
			return nil, err
		}
		if isProjectRuntime(item) {
			if err := startProjectService(item); err != nil {
				item.Enabled = false
				item.syncStatus()
				return nil, err
			}
			if item.ProjectPort > 0 && !waitProjectPort(item.ProjectPort, 20) {
				item.Warning = "项目服务已启动，首次编译或初始化较慢，请稍候访问"
			}
		}
	} else {
		stopProjectService(item.ID)
	}
	if err := applyNginx(item, cfg); err != nil {
		item.Enabled = !enabled
		item.syncStatus()
		if !enabled {
			// 恢复失败时尝试重新拉起项目服务
			if isProjectRuntime(item) {
				_ = startProjectService(item)
			}
		}
		return nil, err
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return item, nil
}

func siteConfPath(id int64) string {
	return filepath.Join(nginxSiteDir, fmt.Sprintf("panel-site-%d.conf", id))
}

func prepareRoot(root, name, domain string) error {
	if !filepath.IsAbs(root) || strings.Contains(root, "..") {
		return fmt.Errorf("网站目录必须为安全的绝对路径")
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return fmt.Errorf("创建站点目录失败: %v", err)
	}
	index := filepath.Join(root, "index.html")
	if _, err := os.Stat(index); os.IsNotExist(err) {
		content := fmt.Sprintf("<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\"><title>%s</title></head><body><h1>%s</h1><p>%s ·由面板管理</p></body></html>\n",
			escapeHTML(name), escapeHTML(name), escapeHTML(domain))
		if err := os.WriteFile(index, []byte(content), 0644); err != nil {
			return err
		}
	}
	return nil
}

func escapeHTML(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;")
	return r.Replace(s)
}

func removeNginx(id int64) error {
	path := siteConfPath(id)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return reloadNginx()
}

func reloadNginx() error {
	if out, err := exec.Command("nginx", "-t").CombinedOutput(); err != nil {
		return fmt.Errorf("Nginx 配置校验失败: %s", strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("systemctl", "reload", "nginx").CombinedOutput(); err != nil {
		return fmt.Errorf("Nginx 重载失败: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func handleSiteNginx(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	s, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	path := siteConfPath(s.ID)
	switch r.Method {
	case http.MethodGet:
		b, err := os.ReadFile(path)
		if err != nil {
			// 站点尚未启用时，展示按当前配置生成的预览，避免配置文件页签空白
			cfg, cerr := store.GetConfig(id)
			if cerr == nil {
				if preview, perr := renderSiteNginx(s, cfg); perr == nil {
					ok(w, map[string]interface{}{"content": preview, "exists": false})
					return
				}
			}
			ok(w, map[string]interface{}{"content": "", "exists": false})
			return
		}
		ok(w, map[string]interface{}{"content": string(b), "exists": true})
	case http.MethodPut:
		var body struct {
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			fail(w, "参数错误")
			return
		}
		old, _ := os.ReadFile(path)
		if err := os.WriteFile(path, []byte(body.Content), 0644); err != nil {
			fail(w, "写入配置文件失败: "+err.Error())
			return
		}
		if err := reloadNginx(); err != nil {
			if len(old) > 0 {
				_ = os.WriteFile(path, old, 0644)
			} else {
				_ = os.Remove(path)
			}
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"saved": true})
	}
}

func handleSiteRestart(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	s, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	if !s.Enabled {
		if _, err := store.Toggle(id, true); err != nil {
			fail(w, err.Error())
			return
		}
	} else if err := reloadNginx(); err != nil {
		fail(w, err.Error())
		return
	}
	updated, _ := store.Get(id)
	ok(w, updated)
}

func handleSiteLogs(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	s, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	name := "access.log"
	if r.URL.Query().Get("type") == "error" {
		name = "error.log"
	}
	paths := []string{
		fmt.Sprintf("/var/log/nginx/panel-site-%d.%s", s.ID, name),
	}
	for _, d := range s.Domains {
		paths = append(paths, "/var/log/nginx/"+d+"."+name)
	}
	paths = append(paths, "/var/log/nginx/"+name)
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
		if len(lines) > 200 {
			lines = lines[len(lines)-200:]
		}
		ok(w, map[string]interface{}{"lines": lines, "file": path})
		return
	}
	ok(w, map[string]interface{}{"lines": []string{}, "file": ""})
}

func sitePort(p int) int {
	if p < 1 || p > 65535 {
		return 80
	}
	return p
}

func orDefault(v, def string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return def
	}
	return v
}
