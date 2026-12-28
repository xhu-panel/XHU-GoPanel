package main

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type dirBrowserItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// GET /api/sites/dir-browser?path=/www/wwwroot&scope=system&siteId=
// 默认从网站目录 /www/wwwroot 浏览；明确选择「系统根目录」时放开到 /；带 siteId 时限制在该站点根目录内。
func handleSiteDirBrowser(w http.ResponseWriter, r *http.Request, store *SiteStore) {
	if r.Method != http.MethodGet {
		fail(w, "仅支持 GET")
		return
	}
	root := fileScopeRoot(r)
	if siteID := strings.TrimSpace(r.URL.Query().Get("siteId")); siteID != "" {
		if s, found := store.Get(siteID); found && s.Root != "" {
			if real, err := resolveFilePath(s.Root, fileSystemRootDir); err == nil {
				root = real
			}
		}
	}
	req := strings.TrimSpace(r.URL.Query().Get("path"))
	if req == "" {
		req = root
	}
	p, err := resolveFilePath(req, root)
	if err != nil {
		fail(w, err.Error())
		return
	}
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		fail(w, "路径超出允许范围 "+root)
		return
	}
	info, err := os.Stat(p)
	if err != nil || !info.IsDir() {
		fail(w, "目录不存在")
		return
	}
	f, err := os.Open(p)
	if err != nil {
		fail(w, err.Error())
		return
	}
	infos, err := f.Readdir(-1)
	_ = f.Close()
	if err != nil {
		fail(w, err.Error())
		return
	}
	dirs := make([]dirBrowserItem, 0, len(infos))
	for _, it := range infos {
		if !it.IsDir() {
			continue
		}
		dirs = append(dirs, dirBrowserItem{Name: it.Name(), Path: filepath.Join(p, it.Name())})
	}
	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})
	parent := ""
	if p != root {
		parent = filepath.Dir(p)
	}
	ok(w, map[string]interface{}{
		"root":   root,
		"path":   p,
		"parent": parent,
		"scope":  scopeName(root),
		"dirs":   dirs,
	})
}
