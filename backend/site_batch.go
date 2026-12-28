package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// 后端批量建站：每行 域名|根目录|PHP版本|备注，不创建 FTP / 数据库。
var batchDomainRe = regexp.MustCompile(`^(\*\.)?([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}$`)
var batchIPRe = regexp.MustCompile(`^(\d{1,3}\.){3}\d{1,3}$`)

func handleSiteBatchCreate(w http.ResponseWriter, r *http.Request, store *SiteStore) {
	var body struct {
		Text    string `json:"text"`
		Rewrite string `json:"rewrite"`
	}
	if err := decodeJSON(r, &body); err != nil {
		fail(w, "参数错误")
		return
	}
	lines := strings.Split(body.Text, "\n")
	created, failed := 0, 0
	errs := []string{}
	seen := map[string]bool{}
	g := loadSiteGlobals()
	defaultPHP := ""
	for _, rt := range g.Runtimes {
		if rt.Kind == "php" && rt.Version != "" {
			defaultPHP = rt.Version
		}
	}
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		domain := strings.TrimSpace(parts[0])
		if !batchDomainRe.MatchString(domain) && !batchIPRe.MatchString(domain) {
			failed++
			errs = append(errs, fmt.Sprintf("%s：域名或 IP 格式不正确", domain))
			continue
		}
		if seen[strings.ToLower(domain)] {
			failed++
			errs = append(errs, fmt.Sprintf("%s：域名重复", domain))
			continue
		}
		seen[strings.ToLower(domain)] = true
		root := siteRootBase + "/" + domain
		if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
			root = strings.TrimSpace(parts[1])
		}
		ver := defaultPHP
		if len(parts) > 2 && strings.TrimSpace(parts[2]) != "" {
			ver = strings.TrimSpace(parts[2])
			ver = strings.Replace(ver, "php@", "", 1)
			ver = strings.Replace(ver, "php-", "", 1)
		}
		remark := ""
		if len(parts) > 3 {
			remark = strings.TrimSpace(parts[3])
		}
		site, err := store.Create(Site{
			Name: domain, Domains: []string{domain}, Root: root,
			Runtime: "php", RuntimeVersion: ver, PhpMode: "fpm",
			Remark: remark, Category: "默认分类",
			DBMode: "none", FTPUser: "", FTPPassword: "",
		})
		if err != nil {
			failed++
			errs = append(errs, fmt.Sprintf("%s：%s", domain, err.Error()))
			continue
		}
		if body.Rewrite != "" && body.Rewrite != "none" {
			site.Rewrite = body.Rewrite
			if site.Enabled {
				if err := applyNginx(site, store.configs[site.ID]); err != nil {
					errs = append(errs, fmt.Sprintf("%s：伪静态保存失败 %s", domain, err.Error()))
				}
			}
		}
		created++
	}
	_ = store.persist()
	ok(w, map[string]interface{}{"created": created, "failed": failed, "errors": errs})
}
