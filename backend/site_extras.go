package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const backupDir = "/opt/panel-go/data/backups"

// SiteListItem 在站点基础信息上附加列表页需要的统计字段。
type SiteListItem struct {
	*Site
	RequestCount int64 `json:"requestCount"`
	BackupCount  int   `json:"backupCount"`
	WAFEnabled   bool  `json:"wafEnabled"`
}

var versionRe = regexp.MustCompile(`/([0-9][0-9A-Za-z.\-_]+)`)

func detectWebServer() map[string]interface{} {
	type probe struct {
		bin  string
		name string
	}
	for _, p := range []probe{{"nginx", "Nginx"}, {"apache2", "Apache"}, {"httpd", "Apache"}} {
		bin, err := exec.LookPath(p.bin)
		if err != nil {
			continue
		}
		out, _ := exec.Command(bin, "-v").CombinedOutput()
		version := ""
		if m := versionRe.FindStringSubmatch(strings.TrimSpace(string(out))); len(m) > 1 {
			version = m[1]
		}
		active := false
		if b, err := exec.Command("systemctl", "is-active", p.bin).Output(); err == nil {
			active = strings.TrimSpace(string(b)) == "active"
		}
		return map[string]interface{}{
			"installed": true,
			"name":      p.name,
			"version":   version,
			"active":    active,
		}
	}
	return map[string]interface{}{"installed": false, "name": "", "version": "", "active": false}
}

func handleWebServer(w http.ResponseWriter, r *http.Request) {
	ok(w, detectWebServer())
}

func countSiteRequests(site *Site) int64 {
	path := fmt.Sprintf("/var/log/nginx/panel-site-%d.access.log", site.ID)
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	var total int64
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		total++
	}
	return total
}

func listBackups(id int64) []map[string]interface{} {
	files, err := filepath.Glob(filepath.Join(backupDir, fmt.Sprintf("site-%d-*.tar.gz", id)))
	if err != nil {
		return []map[string]interface{}{}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(files)))
	res := make([]map[string]interface{}, 0, len(files))
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		res = append(res, map[string]interface{}{
			"file":    filepath.Base(f),
			"size":    st.Size(),
			"created": st.ModTime().UnixMilli(),
		})
	}
	return res
}

func handleSiteBackups(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	s, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	switch r.Method {
	case http.MethodGet:
		ok(w, map[string]interface{}{"items": listBackups(s.ID)})
	case http.MethodPost:
		if err := os.MkdirAll(backupDir, 0755); err != nil {
			fail(w, "创建备份目录失败: "+err.Error())
			return
		}
		name := fmt.Sprintf("site-%d-%s.tar.gz", s.ID, time.Now().Format("20060102-150405"))
		dest := filepath.Join(backupDir, name)
		args := []string{"-czf", dest}
		if s.Runtime != "proxy" {
			if strings.HasPrefix(s.Root, "/") {
				args = append(args, "-C", "/", strings.TrimPrefix(s.Root, "/"))
			}
		}
		conf := strings.TrimPrefix(siteConfPath(s.ID), "/")
		args = append(args, "-C", "/", conf)
		if out, err := exec.Command("tar", args...).CombinedOutput(); err != nil {
			fail(w, "备份失败: "+strings.TrimSpace(string(out)))
			return
		}
		ok(w, map[string]interface{}{"file": name, "created": time.Now().UnixMilli()})
	}
}

func handleSiteRestore(w http.ResponseWriter, r *http.Request, store *SiteStore, id string) {
	s, found := store.Get(id)
	if !found {
		fail(w, "站点不存在")
		return
	}
	var body struct {
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		fail(w, "参数错误")
		return
	}
	file := filepath.Base(body.File)
	if !strings.HasPrefix(file, fmt.Sprintf("site-%d-", s.ID)) || !strings.HasSuffix(file, ".tar.gz") {
		fail(w, "备份文件无效")
		return
	}
	path := filepath.Join(backupDir, file)
	if _, err := os.Stat(path); err != nil {
		fail(w, "备份文件不存在")
		return
	}
	if out, err := exec.Command("tar", "-xzf", path, "-C", "/").CombinedOutput(); err != nil {
		fail(w, "恢复失败: "+strings.TrimSpace(string(out)))
		return
	}
	if s.Enabled {
		if err := reloadNginx(); err != nil {
			fail(w, err.Error())
			return
		}
	}
	ok(w, map[string]interface{}{"restored": file})
}

func handleSiteBatch(w http.ResponseWriter, r *http.Request, store *SiteStore) {
	var body struct {
		Action string   `json:"action"`
		IDs    []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		fail(w, "参数错误")
		return
	}
	if len(body.IDs) == 0 {
		fail(w, "请先选择站点")
		return
	}
	done, failed := 0, 0
	var firstErr string
	for _, id := range body.IDs {
		var err error
		switch body.Action {
		case "start":
			_, err = store.Toggle(id, true)
		case "stop":
			_, err = store.Toggle(id, false)
		case "delete":
			err = store.Delete(id)
		default:
			fail(w, "不支持的批量操作")
			return
		}
		if err != nil {
			failed++
			if firstErr == "" {
				firstErr = err.Error()
			}
		} else {
			done++
		}
	}
	ok(w, map[string]interface{}{"done": done, "failed": failed, "error": firstErr})
}

func parseSiteID(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}
