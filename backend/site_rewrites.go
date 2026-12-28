package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// 昆仑内置伪静态规则库（30 种）
var rewriteRules = map[string]string{
	"none":         "",
	"wordpress":    "location / {\n  try_files $uri $uri/ /index.php?$args;\n}\nrewrite /wp-admin$ $scheme://$host$uri/ permanent;",
	"wp-multisite": "rewrite ^.*/files/(.*)$ /wp-includes/ms-files.php?file=$1 last;\nif (!-e $request_filename) {\n  rewrite ^.+?(/wp-.*) $1 last;\n  rewrite ^.+?(/.*\\.php)$ $1 last;\n  rewrite ^ /index.php last;\n}",
	"laravel":      "location / { try_files $uri $uri/ /index.php?$query_string; }",
	"thinkphp":     "location / {\n  if (!-e $request_filename) {\n    rewrite ^(.*)$ /index.php?s=$1 last;\n  }\n}",
	"crmeb":        "location / {\n  if (!-e $request_filename) {\n    rewrite ^(.*)$ /index.php?s=/$1 last;\n  }\n}",
	"pbootcms":     "location / {\n  if (!-e $request_filename) {\n    rewrite ^/index.php(.*)$ /index.php?p=$1 last;\n    rewrite ^(.*)$ /index.php?s=$1 last;\n  }\n}",
	"niushop":      "location / {\n  if (!-e $request_filename) {\n    rewrite ^(.*)$ /index.php?s=$1 last;\n  }\n}",
	"typecho":      "location / {\n  if (!-e $request_filename) {\n    rewrite ^(.*)$ /index.php$1 last;\n  }\n}",
	"typecho2":     "location /typecho/ {\n  if (!-e $request_filename) {\n    rewrite ^/typecho/(.*)$ /typecho/index.php/$1 last;\n  }\n}",
	"mvc":          "location / {\n  if (!-e $request_filename) {\n    rewrite ^(.*)$ /index.php/$1 last;\n  }\n}",
	"drupal":       "if (!-e $request_filename) {\n  rewrite ^/(.*)$ /index.php?q=$1 last;\n}",
	"dabr":         "if (!-e $request_filename) {\n  rewrite ^/(.*)$ /index.php?q=$1 last;\n}",
	"edusoho":      "location / {\n  index app.php;\n  try_files $uri @rewriteapp;\n}\nlocation @rewriteapp {\n  rewrite ^(.*)$ /app.php/$1 last;\n}",
	"shopwind":     "location / {\n  try_files $uri $uri/ /index.php$is_args$args;\n}\nlocation /admin {\n  try_files $uri $uri/ /admin/index.php$is_args$args;\n}",
	"dbshop":       "location / { try_files $uri $uri/ /index.php$is_args$args; }",
	"shopex":       "location / {\n  if (!-e $request_filename) {\n    rewrite ^/(.+\\.(html|xml|json|htm|php|jsp|asp|shtml))$ /index.php?$1 last;\n  }\n}",
	"sablog":       "location / {\n  rewrite ^/archives/([0-9]+)/?([0-9]+)?/?$ /index.php?action=show&id=$1&page=$2 last;\n  rewrite ^(.*)/([0-9a-zA-Z\\-\\_]+)/?([0-9]+)?/?$ $1/index.php?action=show&alias=$2&page=$3 last;\n}",
	"discuz":       "location / {\n  rewrite ^/archiver/((fid|tid)-[\\w\\-]+\\.html)$ /archiver/index.php?$1 last;\n  rewrite ^/forum-([0-9]+)-([0-9]+)\\.html$ /forumdisplay.php?fid=$1&page=$2 last;\n  rewrite ^/thread-([0-9]+)-([0-9]+)\\.html$ /viewthread.php?tid=$1&extra=page%3D$3&page=$2 last;\n  rewrite ^/space-(username|uid)-(.+)\\.html$ /space.php?$1=$2 last;\n  rewrite ^/tag-(.+)\\.html$ /tag.php?name=$1 last;\n}",
	"discuzx":      "rewrite ^([^\\.]*)/topic-(.+)\\.html$ $1/portal.php?mod=topic&topic=$2 last;\nrewrite ^([^\\.]*)/article-([0-9]+)-([0-9]+)\\.html$ $1/portal.php?mod=view&aid=$2&page=$3 last;\nrewrite ^([^\\.]*)/forum-(\\w+)-([0-9]+)\\.html$ $1/forum.php?mod=forumdisplay&fid=$2&page=$3 last;\nrewrite ^([^\\.]*)/thread-([0-9]+)-([0-9]+)\\.html$ $1/forum.php?mod=viewthread&tid=$2&extra=page%3D$4&page=$3 last;\nrewrite ^([^\\.]*)/group-([0-9]+)-([0-9]+)\\.html$ $1/forum.php?mod=group&fid=$2&page=$3 last;\nrewrite ^([^\\.]*)/space-(username|uid)-(.+)\\.html$ $1/home.php?mod=space&$2=$3 last;\nrewrite ^([^\\.]*)/blog-([0-9]+)-([0-9]+)\\.html$ $1/home.php?mod=space&uid=$2&do=blog&id=$3 last;\nrewrite ^([^\\.]*)/(fid|tid)-([0-9]+)\\.html$ $1/index.php?action=$2&value=$3 last;\nrewrite ^([^\\.]*)/([a-z]+[a-z0-9_]*)-([a-z0-9_\\-]+)\\.html$ $1/plugin.php?id=$2:$3 last;\nif (!-e $request_filename) { return 404; }",
	"dedecms":      "rewrite \"^/list-([0-9]+)\\.html$\" /plus/list.php?tid=$1 last;\nrewrite \"^/list-([0-9]+)-([0-9]+)-([0-9]+)\\.html$\" /plus/list.php?tid=$1&totalresult=$2&PageNo=$3 last;\nrewrite \"^/view-([0-9]+)-1\\.html$\" /plus/view.php?arcID=$1 last;\nrewrite \"^/view-([0-9]+)-([0-9]+)\\.html$\" /plus/view.php?aid=$1&pageno=$2 last;\nrewrite \"^/tags.html$\" /tags.php last;\nrewrite \"^/tag-([0-9]+)\\.html$\" /tags.php?/$1/ last;",
	"empire":       "rewrite ^([^\\.]*)/listinfo-(.+?)-(.+?)\\.html$ $1/e/action/ListInfo/index.php?classid=$2&page=$3 last;\nrewrite ^([^\\.]*)/showinfo-(.+?)-(.+?)-(.+?)\\.html$ $1/e/action/ShowInfo.php?classid=$2&id=$3&page=$4 last;\nrewrite ^([^\\.]*)/infotype-(.+?)-(.+?)\\.html$ $1/e/action/InfoType/index.php?ttid=$2&page=$3 last;\nrewrite ^([^\\.]*)/tags-(.+?)-(.+?)\\.html$ $1/e/tags/index.php?tagname=$2&page=$3 last;\nif (!-e $request_filename) { return 404; }",
	"phpwind":      "location / {\n  rewrite ^(.*)-htm-(.*)$ $1.php?$2 last;\n  rewrite ^(.*)/simple/([a-z0-9\\_]+)\\.html$ $1/simple/index.php?$2 last;\n}",
	"phpcms":       "location / {\n  rewrite ^(.*)show-([0-9]+)-([0-9]+)\\.html$ $1/show.php?itemid=$2&page=$3;\n  rewrite ^(.*)list-([0-9]+)-([0-9]+)\\.html$ $1/list.php?catid=$2&page=$3;\n  rewrite ^(.*)show-([0-9]+)\\.html$ $1/show.php?specialid=$2;\n  rewrite ^(.*)-htm-(.*)$ $1.php?$2 last;\n}",
	"maccms":       "rewrite ^/vod-(.*)$ /index.php?m=vod-$1 break;\nrewrite ^/art-(.*)$ /index.php?m=art-$1 break;\nrewrite ^/gbook-(.*)$ /index.php?m=gbook-$1 break;\nrewrite ^/label-(.*)$ /index.php?m=label-$1 break;\nrewrite ^/map-(.*)$ /index.php?m=map-$1 break;",
	"seacms":       "location / {\n  rewrite ^/frim/index(.+?)\\.html$ /list/index.php?$1 last;\n  rewrite ^/movie/index(.+?)\\.html$ /detail/index.php?$1 last;\n  rewrite ^/play/([0-9]+)-([0-9]+)-([0-9]+)\\.html$ /video/index.php?$1-$2-$3 last;\n  rewrite ^/topic/index(.+?)\\.html$ /topic/index.php?$1 last;\n  rewrite ^/news\\.html$ /news/ permanent;\n  rewrite ^/article/index(.+?)\\.html$ /article/index.php?$1 last;\n}",
	"ecshop":       "if (!-e $request_filename) {\n  rewrite \"^/index\\.html\" /index.php last;\n  rewrite \"^/category-([0-9]+)(.*)\\.html$\" /category.php?id=$1 last;\n  rewrite \"^/goods-([0-9]+)(.*)\\.html\" /goods.php?id=$1 last;\n  rewrite \"^/exchange-([0-9]+)-([0-9]+)-(.+)-([a-zA-Z]+)(.*)\\.html$\" /exchange.php?cat_id=$1&page=$2&sort=$3&order=$4 last;\n}",
	"emlog":        "location / {\n  if (!-e $request_filename) {\n    rewrite ^/(.*)$ /index.php last;\n  }\n}",
	"zblog":        "if (-f $request_filename/index.html) { rewrite (.*) $1/index.html break; }\nif (-f $request_filename/index.php) { rewrite (.*) $1/index.php; }\nif (!-f $request_filename) { rewrite (.*) /index.php; }",
	"nextjs":       "location / {\n  proxy_pass http://127.0.0.1:<项目端口>;\n  proxy_set_header Host $host;\n  proxy_set_header X-Real-IP $remote_addr;\n}",
}

var rewriteLabels = map[string]string{
	"none": "不使用", "wordpress": "WordPress", "wp-multisite": "WordPress 多站点",
	"laravel": "Laravel", "thinkphp": "ThinkPHP", "crmeb": "CRMEB",
	"pbootcms": "PbootCMS", "niushop": "Niushop", "typecho": "Typecho",
	"typecho2": "Typecho 子目录", "mvc": "MVC / CodeIgniter", "drupal": "Drupal",
	"dabr": "Dabr", "edusoho": "EduSoho", "shopwind": "ShopWind",
	"dbshop": "DBShop", "shopex": "ShopEx", "sablog": "SaBlog",
	"discuz": "Discuz", "discuzx": "Discuz X", "dedecms": "DedeCMS",
	"empire": "EmpireCMS", "phpwind": "PHPWind", "phpcms": "PHPCMS",
	"maccms": "MacCMS", "seacms": "SeaCMS", "ecshop": "ECShop",
	"emlog": "Emlog", "zblog": "Z-Blog", "nextjs": "Next.js",
}

func rewriteOptions() []map[string]string {
	keys := make([]string, 0, len(rewriteRules))
	for k := range rewriteRules {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i] == "none" {
			return true
		}
		if keys[j] == "none" {
			return false
		}
		return rewriteLabels[keys[i]] < rewriteLabels[keys[j]]
	})
	res := make([]map[string]string, 0, len(keys))
	for _, k := range keys {
		res = append(res, map[string]string{
			"value":   k,
			"label":   rewriteLabels[k],
			"content": strings.ReplaceAll(rewriteRules[k], "<项目端口>", "3000"),
		})
	}
	return res
}

func resolveRewrite(site *Site, cfg SiteConfig) string {
	if site.Rewrite != "" {
		if body, ok := rewriteRules[site.Rewrite]; ok {
			port := site.ProjectPort
			if port < 1 {
				port = 3000
			}
			return strings.ReplaceAll(body, "<项目端口>", strconv.Itoa(port))
		}
		// 自定义重写规则
		return site.Rewrite
	}
	return strings.TrimSpace(cfg.Rewrite)
}

func writeRewriteFile(site *Site, cfg SiteConfig) (string, error) {
	if err := os.MkdirAll(siteRewriteDir, 0755); err != nil {
		return "", err
	}
	path := filepath.Join(siteRewriteDir, fmt.Sprintf("site-%d.conf", site.ID))
	port := site.ProjectPort
	if port < 1 {
		port = 3000
	}
	body := ""
	if preset := strings.TrimSpace(cfg.RewritePreset); preset != "" {
		if rules, ok := rewriteRules[preset]; ok && rules != "" {
			body = strings.ReplaceAll(rules, "<项目端口>", strconv.Itoa(port))
		}
	} else if site.Rewrite != "" {
		if preset, ok := rewriteRules[site.Rewrite]; ok {
			body = strings.ReplaceAll(preset, "<项目端口>", strconv.Itoa(port))
		} else {
			body = strings.TrimSpace(site.Rewrite)
		}
	} else if rw := strings.TrimSpace(cfg.Rewrite); rw != "" && rw != "try_files $uri $uri/ =404;" {
		// 旧配置抽屉中的自定义规则作为 location / 内容写入
		if !strings.Contains(rw, "location ") && !strings.Contains(rw, "rewrite ") {
			rw = "location / {\n    " + rw + "\n}"
		}
		body = rw
	}
	if body == "" {
		_ = os.Remove(path)
		return "", nil
	}
	if err := os.WriteFile(path, []byte(body+"\n"), 0644); err != nil {
		return "", err
	}
	return path, nil
}
