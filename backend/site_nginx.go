package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// 生成并应用站点 Nginx 配置：PHP-FPM、伪静态、SSL、静态缓存、项目端口反代，
// 以及昆仑网站设置中的域名/confs/访问限制/流量限制/重定向/反向代理/防盗链/子目录绑定等。

func siteCertFiles(id int64) (string, string) {
	dir := filepath.Join(siteCertDir, fmt.Sprintf("site-%d", id))
	return filepath.Join(dir, "fullchain.pem"), filepath.Join(dir, "privkey.pem")
}

func ensureSiteCert(site *Site) (bool, error) {
	if strings.TrimSpace(site.CertPEM) == "" || strings.TrimSpace(site.KeyPEM) == "" {
		return false, nil
	}
	cert, key := siteCertFiles(site.ID)
	if err := os.MkdirAll(filepath.Dir(cert), 0700); err != nil {
		return false, err
	}
	if err := os.WriteFile(cert, []byte(site.CertPEM), 0644); err != nil {
		return false, err
	}
	if err := os.WriteFile(key, []byte(site.KeyPEM), 0600); err != nil {
		return false, err
	}
	return true, nil
}

func siteHtpasswdPath(id int64) string {
	return filepath.Join(siteRewriteDir, fmt.Sprintf("site-%d.htpasswd", id))
}

func writeSiteHtpasswd(site *Site, cfg SiteConfig) error {
	path := siteHtpasswdPath(site.ID)
	users := map[string]string{}
	for _, a := range cfg.Auths {
		if a.User != "" && a.Pass != "" {
			users[a.User] = a.Pass
		}
	}
	if len(users) == 0 {
		_ = os.Remove(path)
		return nil
	}
	names := make([]string, 0, len(users))
	for u := range users {
		names = append(names, u)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, u := range names {
		out, err := exec.Command("openssl", "passwd", "-apr1", users[u]).Output()
		if err != nil {
			return fmt.Errorf("生成密码访问文件失败（需要 openssl）: %v", err)
		}
		b.WriteString(u + ":" + strings.TrimSpace(string(out)) + "\n")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(b.String()), 0640)
}

func acmeChallengeLocation() string {
	return "    location ^~ /.well-known/acme-challenge/ {\n" +
		"        alias " + acmeChallengeDir + "/;\n" +
		"        default_type text/plain;\n" +
		"        try_files $uri =404;\n" +
		"    }\n"
}

func ensureLimitZones() error {
	_ = os.MkdirAll(acmeChallengeDir, 0755)
	path := "/etc/nginx/conf.d/00-panel-limits.conf"
	content := "limit_conn_zone $server_name zone=panel_site_conn:10m;\nlimit_conn_zone $binary_remote_addr zone=panel_ip_conn:10m;\n"
	old, _ := os.ReadFile(path)
	if string(old) == content {
		return nil
	}
	return os.WriteFile(path, []byte(content), 0644)
}

var nginxIdentRe = regexp.MustCompile(`^[A-Za-z0-9._:\-/]+$`)

func safeNginxPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") || strings.Contains(p, "..") || strings.ContainsAny(p, " \t\r\n{};") {
		return "/"
	}
	return p
}

func safeUpstream(target string) string {
	t := strings.TrimSpace(target)
	if t == "" {
		return ""
	}
	if strings.ContainsAny(t, " \t\r\n{};") {
		return ""
	}
	return t
}

func siteRootWithRunPath(site *Site, cfg SiteConfig) string {
	root := strings.TrimRight(site.Root, "/")
	run := strings.TrimSpace(cfg.RunPath)
	if run == "" || run == "/" {
		return root
	}
	if !strings.HasPrefix(run, "/") || strings.Contains(run, "..") {
		return root
	}
	return root + run
}

func phpLocation(site *Site, cfg SiteConfig, phpSock string) string {
	if site.Runtime != "php" || site.PhpMode == "static" || phpSock == "" {
		return ""
	}
	if custom := strings.TrimSpace(cfg.CustomFPM); custom != "" && !strings.ContainsAny(custom, " \t\r\n{};") {
		phpSock = custom
	}
	var b strings.Builder
	b.WriteString("    location ~ \\.php$ {\n")
	b.WriteString("        include fastcgi_params;\n")
	if strings.HasPrefix(phpSock, "unix:") || strings.HasPrefix(phpSock, "/") {
		b.WriteString(fmt.Sprintf("        fastcgi_pass unix:%s;\n", strings.TrimPrefix(phpSock, "unix:")))
	} else {
		b.WriteString(fmt.Sprintf("        fastcgi_pass %s;\n", phpSock))
	}
	b.WriteString("        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;\n")
	b.WriteString("        fastcgi_index index.php;\n")
	var admin []string
	if cfg.OpenBasedir {
		admin = append(admin, "open_basedir=$document_root/:/tmp/:/proc/")
	}
	if cfg.PHPSession {
		admin = append(admin, "session.save_path=/tmp")
	}
	if len(admin) > 0 {
		b.WriteString(fmt.Sprintf("        fastcgi_param PHP_ADMIN_VALUE \"%s\";\n", strings.Join(admin, ";")))
	}
	b.WriteString("        try_files $uri =404;\n")
	b.WriteString("    }\n")
	return b.String()
}

func commonHiddenLocation() string {
	return "    location ~ ^/(\\.user.ini|\\.htaccess|\\.git|\\.svn|\\.project|LICENSE|README.md) { return 404; }\n"
}

func staticCacheLocations() string {
	return "    location ~* \\.(gif|jpg|jpeg|png|bmp|swf|ico|webp)$ { expires 30d; access_log off; }\n" +
		"    location ~* \\.(js|css)$ { expires 12h; access_log off; }\n"
}

func proxyLocationBlock(dir, target, host string, cache bool) string {
	var b strings.Builder
	dir = safeNginxPath(dir)
	if dir == "" {
		dir = "/"
	}
	b.WriteString(fmt.Sprintf("    location %s {\n", dir))
	b.WriteString(fmt.Sprintf("        proxy_pass %s;\n", target))
	if host == "" {
		host = "$http_host"
	}
	b.WriteString(fmt.Sprintf("        proxy_set_header Host %s;\n", host))
	b.WriteString("        proxy_set_header X-Real-IP $remote_addr;\n")
	b.WriteString("        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
	b.WriteString("        proxy_set_header X-Forwarded-Proto $scheme;\n")
	if cache {
		b.WriteString("        proxy_cache_valid 200 304 10m;\n")
	}
	b.WriteString("    }\n")
	return b.String()
}

func renderHotlink(cfg SiteConfig) string {
	hot := cfg.Hotlink
	if !hot.Enabled && !cfg.AntiHotlink {
		return ""
	}
	suffix := strings.TrimSpace(hot.Suffix)
	if suffix == "" {
		suffix = "jpg,jpeg,gif,png,js,css"
	}
	parts := strings.Split(suffix, ",")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.Trim(strings.TrimSpace(p), ".")
		if p != "" && nginxIdentRe.MatchString(p) {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return ""
	}
	response := strings.TrimSpace(hot.Response)
	if response != "403" && response != "404" {
		response = "404"
	}
	allow := []string{"blocked", "server_names"}
	if hot.EmptyReferer || hot.Domains == "" {
		allow = append(allow, "none")
	}
	for _, line := range strings.Split(hot.Domains, "\n") {
		d := strings.TrimSpace(line)
		if d != "" && nginxIdentRe.MatchString(d) {
			allow = append(allow, d)
		}
	}
	return fmt.Sprintf("    location ~* \\.(%s)$ {\n        valid_referers %s;\n        if ($invalid_referer) { return %s; }\n    }\n",
		strings.Join(clean, "|"), strings.Join(allow, " "), response)
}

func renderAccessRestrictions(cfg SiteConfig, htpasswd string) string {
	var b strings.Builder
	hasHtpasswd := htpasswd != "" && func() bool { _, err := os.Stat(htpasswd); return err == nil }()
	for _, a := range cfg.Auths {
		if !hasHtpasswd || a.Path == "" || a.User == "" {
			continue
		}
		path := safeNginxPath(a.Path)
		b.WriteString(fmt.Sprintf("    location %s {\n", path))
		b.WriteString("        auth_basic \"" + strings.ReplaceAll(a.Name, "\"", "") + "\";\n")
		b.WriteString(fmt.Sprintf("        auth_basic_user_file %s;\n", htpasswd))
		b.WriteString("        try_files $uri $uri/ =404;\n    }\n")
	}
	for _, d := range cfg.Denies {
		dir := safeNginxPath(d.Dir)
		suffix := strings.TrimSpace(d.Suffix)
		if suffix == "" {
			continue
		}
		parts := strings.Split(suffix, "|")
		clean := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.Trim(strings.TrimSpace(p), ".")
			if p != "" && nginxIdentRe.MatchString(p) {
				clean = append(clean, p)
			}
		}
		if len(clean) == 0 {
			continue
		}
		pattern := "^" + strings.TrimRight(dir, "/") + "/.*\\.(" + strings.Join(clean, "|") + ")$"
		if dir == "/" {
			pattern = "^/.*\\.(" + strings.Join(clean, "|") + ")$"
		}
		b.WriteString(fmt.Sprintf("    location ~ %s { deny all; }\n", pattern))
	}
	return b.String()
}

func renderTraffic(cfg SiteConfig) string {
	t := cfg.Traffic
	if !t.On {
		return ""
	}
	var b strings.Builder
	if t.PerServer > 0 {
		b.WriteString(fmt.Sprintf("    limit_conn panel_site_conn %d;\n", t.PerServer))
	}
	if t.PerIP > 0 {
		b.WriteString(fmt.Sprintf("    limit_conn panel_ip_conn %d;\n", t.PerIP))
	}
	if t.LimitRate > 0 {
		b.WriteString(fmt.Sprintf("    limit_rate %dk;\n", t.LimitRate))
	}
	return b.String()
}

func renderIPList(cfg SiteConfig) string {
	if cfg.IPList.Mode == "" || len(cfg.IPList.IPs) == 0 {
		return ""
	}
	var b strings.Builder
	for _, ip := range cfg.IPList.IPs {
		ip = strings.TrimSpace(ip)
		if ip == "" || !nginxIdentRe.MatchString(ip) {
			continue
		}
		if cfg.IPList.Mode == "white" {
			b.WriteString("    allow " + ip + ";\n")
		} else {
			b.WriteString("    deny " + ip + ";\n")
		}
	}
	if cfg.IPList.Mode == "white" {
		b.WriteString("    deny all;\n")
	}
	return b.String()
}

func renderExtraServers(site *Site, cfg SiteConfig, indexes []string, phpSock string) string {
	var b strings.Builder
	// 子目录绑定：独立域名指向站点子目录
	for _, s := range cfg.Subdirs {
		domain := strings.TrimSpace(s.Domain)
		if domain == "" || !nginxIdentRe.MatchString(domain) {
			continue
		}
		port := s.Port
		if port < 1 || port > 65535 {
			port = 80
		}
		root := strings.TrimRight(site.Root, "/") + safeNginxPath(s.Path)
		b.WriteString(fmt.Sprintf("\nserver {\n    listen %d;\n    server_name %s;\n", port, domain))
		b.WriteString(acmeChallengeLocation())
		b.WriteString(fmt.Sprintf("    root %s;\n    index %s;\n", root, strings.Join(indexes, " ")))
		b.WriteString("    client_max_body_size " + orDefault(cfg.MaxBodySize, "50m") + ";\n")
		if s.Rewrite != "" {
			if rules, ok := rewriteRules[s.Rewrite]; ok {
				b.WriteString("    " + strings.ReplaceAll(strings.TrimSpace(rules), "\n", "\n    ") + "\n")
			}
		}
		b.WriteString(phpLocation(site, cfg, phpSock))
		b.WriteString(commonHiddenLocation())
		b.WriteString(staticCacheLocations())
		b.WriteString("}\n")
	}
	// 按域名重定向
	for _, r := range cfg.Redirects {
		if !r.Enabled || r.Mode != "domain" || r.From == "" || r.To == "" {
			continue
		}
		from := strings.TrimSpace(r.From)
		to := strings.TrimSpace(r.To)
		if !nginxIdentRe.MatchString(from) || strings.ContainsAny(to, " \t\r\n{};") {
			continue
		}
		code := "301"
		if r.Type == "302" {
			code = "302"
		}
		uri := ""
		if r.HoldURI {
			uri = "$request_uri"
		}
		b.WriteString(fmt.Sprintf("\nserver {\n    listen %d;\n    server_name %s;\n", sitePort(site.Port), from))
		b.WriteString(acmeChallengeLocation())
		b.WriteString(fmt.Sprintf("    return %s %s%s;\n}\n", code, to, uri))
	}
	return b.String()
}

func renderSiteNginx(site *Site, cfg SiteConfig) (string, error) {
	if len(site.Domains) == 0 {
		return "", fmt.Errorf("站点缺少域名")
	}
	serverNames := strings.Join(site.Domains, " ")
	cert, key := siteCertFiles(site.ID)
	hasSSL := site.SSL
	if hasSSL {
		if _, err := os.Stat(cert); err != nil {
			hasSSL = false
		}
	}
	rewritePath, err := writeRewriteFile(site, cfg)
	if err != nil {
		return "", err
	}
	rewriteBody := ""
	if rewritePath != "" {
		if b, err := os.ReadFile(rewritePath); err == nil {
			rewriteBody = string(b)
		}
	}
	g := loadSiteGlobals()
	indexes := cfg.Index
	if len(indexes) == 0 {
		indexes = g.DefaultIndex
	}
	if len(indexes) == 0 {
		indexes = []string{"index.html", "index.htm", "index.php"}
	}
	_, phpSock := detectPHPFPM()
	effectiveRoot := siteRootWithRunPath(site, cfg)
	htpasswd := siteHtpasswdPath(site.ID)

	var b strings.Builder
	if hasSSL {
		b.WriteString("server {\n    listen 80;\n")
		b.WriteString(fmt.Sprintf("    server_name %s;\n", serverNames))
		b.WriteString(acmeChallengeLocation())
		b.WriteString("    return 301 https://$host$request_uri;\n}\n\n")
		b.WriteString("server {\n    listen 443 ssl http2;\n")
		b.WriteString(fmt.Sprintf("    ssl_certificate %s;\n", cert))
		b.WriteString(fmt.Sprintf("    ssl_certificate_key %s;\n", key))
		b.WriteString("    ssl_protocols TLSv1.2 TLSv1.3;\n")
		if cfg.HSTS {
			b.WriteString("    add_header Strict-Transport-Security \"max-age=31536000\" always;\n")
		}
	} else {
		b.WriteString(fmt.Sprintf("server {\n    listen %d;\n", sitePort(site.Port)))
	}
	b.WriteString(fmt.Sprintf("    server_name %s;\n", serverNames))
	b.WriteString(acmeChallengeLocation())
	b.WriteString(fmt.Sprintf("    client_max_body_size %s;\n", orDefault(cfg.MaxBodySize, "50m")))
	if cfg.Gzip {
		b.WriteString("    gzip on;\n    gzip_min_length 1024;\n    gzip_types text/plain text/css application/javascript application/json image/svg+xml;\n")
	}
	if !cfg.AccessLog {
		b.WriteString("    access_log off;\n")
	} else {
		b.WriteString(fmt.Sprintf("    access_log /var/log/nginx/panel-site-%d.access.log;\n", site.ID))
	}
	if cfg.ErrorLog {
		b.WriteString(fmt.Sprintf("    error_log /var/log/nginx/panel-site-%d.error.log;\n", site.ID))
	}
	b.WriteString(renderTraffic(cfg))
	b.WriteString(renderIPList(cfg))
	b.WriteString(renderAccessRestrictions(cfg, htpasswd))

	// 反向代理站点
	if site.Runtime == "proxy" {
		target := safeUpstream(site.ProxyTarget)
		if target == "" {
			return "", fmt.Errorf("反向代理站点缺少目标地址")
		}
		b.WriteString(proxyLocationBlock("/", target, "$http_host", false))
		for _, p := range cfg.Proxies {
			if !p.Enabled || p.Target == "" {
				continue
			}
			if t := safeUpstream(p.Target); t != "" {
				b.WriteString(proxyLocationBlock(p.Dir, t, p.Host, p.Cache))
			}
		}
		b.WriteString(renderExtraServers(site, cfg, indexes, phpSock))
		b.WriteString("}\n")
		return b.String(), nil
	}

	projectPort := site.ProjectPort
	if projectPort > 65535 {
		projectPort = 0
	}
	useProxy := projectPort > 0 && (site.Runtime == "node" || site.Runtime == "python" || site.Runtime == "go" || site.Runtime == "java" || (site.Runtime == "php" && site.PhpMode == "cli"))
	if rewritePath != "" {
		b.WriteString(fmt.Sprintf("    include %s;\n", rewritePath))
	}
	if !useProxy {
		if site.Runtime == "php" && site.PhpMode != "static" && phpSock != "" {
			hasPHP := false
			for _, idx := range indexes {
				if idx == "index.php" {
					hasPHP = true
				}
			}
			if !hasPHP {
				indexes = append([]string{"index.php"}, indexes...)
			}
		}
		b.WriteString(fmt.Sprintf("    root %s;\n", effectiveRoot))
		b.WriteString(fmt.Sprintf("    index %s;\n", strings.Join(indexes, " ")))
	}
	if !strings.Contains(rewriteBody, "location /") {
		b.WriteString("    location / {\n")
		if useProxy {
			b.WriteString(fmt.Sprintf("        proxy_pass http://127.0.0.1:%d;\n", projectPort))
			b.WriteString("        proxy_set_header Host $host;\n")
			b.WriteString("        proxy_set_header X-Real-IP $remote_addr;\n")
			b.WriteString("        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
			b.WriteString("        proxy_set_header X-Forwarded-Proto $scheme;\n")
		} else {
			b.WriteString("        try_files $uri $uri/ =404;\n")
			if cfg.DirectoryListing {
				b.WriteString("        autoindex on;\n")
			}
		}
		b.WriteString("    }\n")
	}
	for _, p := range cfg.Proxies {
		if !p.Enabled || p.Target == "" {
			continue
		}
		if t := safeUpstream(p.Target); t != "" {
			b.WriteString(proxyLocationBlock(p.Dir, t, p.Host, p.Cache))
		}
	}
	for _, r := range cfg.Redirects {
		if !r.Enabled || r.Mode != "path" || r.From == "" || r.To == "" {
			continue
		}
		code := "301"
		if r.Type == "302" {
			code = "302"
		}
		from := safeNginxPath(r.From)
		to := strings.TrimSpace(r.To)
		if strings.ContainsAny(to, " \t\r\n{};") {
			continue
		}
		if r.HoldURI {
			b.WriteString(fmt.Sprintf("    rewrite ^%s(.*)$ %s$1 %s;\n", strings.TrimRight(from, "/"), to, code))
		} else {
			b.WriteString(fmt.Sprintf("    location = %s { return %s %s; }\n", from, code, to))
		}
	}
	b.WriteString(renderHotlink(cfg))
	if !useProxy {
		b.WriteString(phpLocation(site, cfg, phpSock))
		b.WriteString(commonHiddenLocation())
		b.WriteString(staticCacheLocations())
	}
	b.WriteString("}\n")
	b.WriteString(renderExtraServers(site, cfg, indexes, phpSock))
	return b.String(), nil
}

func applyNginx(site *Site, cfg SiteConfig) error {
	path := siteConfPath(site.ID)
	if !site.Enabled {
		return removeNginx(site.ID)
	}
	if err := ensureLimitZones(); err != nil {
		return err
	}
	content, err := renderSiteNginx(site, cfg)
	if err != nil {
		return err
	}
	old, _ := os.ReadFile(path)
	if string(old) == content {
		return nil
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return fmt.Errorf("写入站点配置失败: %v", err)
	}
	if err := reloadNginx(); err != nil {
		if len(old) > 0 {
			_ = os.WriteFile(path, old, 0644)
		} else {
			_ = os.Remove(path)
		}
		return err
	}
	return nil
}
