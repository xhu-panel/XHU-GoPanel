package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	fileRootDir       = "/www/wwwroot"
	fileSystemRootDir = "/"
	fileTrashDir      = "/opt/panel-go/data/file_trash"
	fileTrashDB       = "/opt/panel-go/data/file_trash.json"
)

type FileEntry struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Size   int64  `json:"size"`
	Mode   string `json:"mode"`
	Owner  string `json:"owner"`
	Group  string `json:"group"`
	Mtime  int64  `json:"mtime"`
	IsLink bool   `json:"isLink"`
}

type FileTrashItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Directory bool   `json:"directory"`
	DeletedAt int64  `json:"deletedAt"`
}

type FileTrashState struct {
	Items []FileTrashItem `json:"items"`
}

var fileModeRe = regexp.MustCompile(`^[0-7]{3,4}$`)

func loadFileTrash() FileTrashState {
	st := FileTrashState{Items: []FileTrashItem{}}
	if b, err := os.ReadFile(fileTrashDB); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.Items == nil {
		st.Items = []FileTrashItem{}
	}
	return st
}

func saveFileTrash(st FileTrashState) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(fileTrashDB, b, 0644)
}

// 默认固定在网站目录（/www/wwwroot）；前端主动选择「系统根目录」时才放开到 /
func fileScopeRoot(r *http.Request) string {
	scope := r.Header.Get("X-File-Scope")
	if scope == "" {
		scope = r.URL.Query().Get("scope")
	}
	if scope == "system" {
		return fileSystemRootDir
	}
	return fileRootDir
}

func scopeName(root string) string {
	if root == "/" || root == fileSystemRootDir {
		return "system"
	}
	return "site"
}

func fileRootReal(root string) string {
	if root == "" {
		root = fileRootDir
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return root
	}
	return real
}

func resolveFilePath(input, root string) (string, error) {
	root = fileRootReal(root)
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	if input == "" || input == "." || input == "~" {
		input = root
	}
	if !filepath.IsAbs(input) {
		input = filepath.Join(root, strings.TrimPrefix(input, "/"))
	}
	p := filepath.Clean(input)
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("路径超出工作目录 %s", root)
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		rel2, err2 := filepath.Rel(root, real)
		if err2 != nil || rel2 == ".." || strings.HasPrefix(rel2, ".."+string(os.PathSeparator)) {
			return "", fmt.Errorf("路径超出工作目录 %s", root)
		}
		return real, nil
	}
	return p, nil
}

func fileEntryFrom(path string, info os.FileInfo) FileEntry {
	if info == nil {
		return FileEntry{Name: filepath.Base(path), Path: path, Kind: "file", Mode: "644", Owner: "-", Group: "-"}
	}
	kind := "file"
	if info.IsDir() {
		kind = "dir"
	}
	mode := info.Mode().Perm()
	owner, group := fileOwnership(info)
	return FileEntry{
		Name: info.Name(), Path: path, Kind: kind,
		Size: info.Size(), Mode: fmt.Sprintf("%03o", mode),
		Owner: owner, Group: group, Mtime: info.ModTime().Unix(),
		IsLink: info.Mode()&os.ModeSymlink != 0,
	}
}

func listDirEntries(dir string) ([]FileEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	infos, err := f.Readdir(-1)
	if err != nil {
		return nil, err
	}
	entries := make([]FileEntry, 0, len(infos))
	for _, info := range infos {
		entries = append(entries, fileEntryFrom(filepath.Join(dir, info.Name()), info))
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Kind != entries[j].Kind {
			return entries[i].Kind == "dir"
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries, nil
}

func uniqueFilePath(target string) string {
	if _, err := os.Lstat(target); err != nil {
		return target
	}
	ext := filepath.Ext(target)
	base := strings.TrimSuffix(target, ext)
	for i := 1; i < 1000; i++ {
		cand := fmt.Sprintf("%s_copy%d%s", base, i, ext)
		if _, err := os.Lstat(cand); err != nil {
			return cand
		}
	}
	return fmt.Sprintf("%s_%d%s", base, time.Now().UnixNano(), ext)
}

func copyFileOrDir(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
			return err
		}
		entries, err := listDirEntries(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyFileOrDir(e.Path, filepath.Join(dst, e.Name)); err != nil {
				return err
			}
		}
		return nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(link, dst)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func collectPaths(paths []string, root string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		abs, err := resolveFilePath(p, root)
		if err == nil {
			if _, err := os.Lstat(abs); err == nil {
				out = append(out, abs)
			}
		}
	}
	return out
}

func requestPaths(r *http.Request) []string {
	var payload struct {
		Path  string   `json:"path"`
		Paths []string `json:"paths"`
	}
	_ = decodeJSONBody(r, &payload)
	if len(payload.Paths) > 0 {
		return payload.Paths
	}
	if payload.Path != "" {
		return []string{payload.Path}
	}
	return nil
}

func moveToTrash(paths []string, root string) error {
	st := loadFileTrash()
	_ = os.MkdirAll(fileTrashDir, 0755)
	for _, p := range paths {
		abs, err := resolveFilePath(p, root)
		if err != nil {
			return err
		}
		if abs == fileRootReal(root) {
			return fmt.Errorf("不能删除工作目录本身")
		}
		info, err := os.Lstat(abs)
		if err != nil {
			return err
		}
		id := strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + randomPassword(6)
		storage := filepath.Join(fileTrashDir, id, info.Name())
		if err := os.MkdirAll(filepath.Dir(storage), 0755); err != nil {
			return err
		}
		if err := os.Rename(abs, storage); err != nil {
			return err
		}
		st.Items = append([]FileTrashItem{{
			ID: id, Name: info.Name(), Path: abs, Size: info.Size(),
			Directory: info.IsDir(), DeletedAt: time.Now().Unix(),
		}}, st.Items...)
	}
	return saveFileTrash(st)
}

func createZipArchive(dst string, sources []string, compress bool) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	zw := zip.NewWriter(out)
	defer zw.Close()
	method := uint16(zip.Store)
	if compress {
		method = zip.Deflate
	}
	for _, src := range sources {
		info, err := os.Stat(src)
		if err != nil {
			continue
		}
		base := filepath.Base(src)
		if info.IsDir() {
			err = filepath.Walk(src, func(p string, fi os.FileInfo, werr error) error {
				if werr != nil || p == src {
					return werr
				}
				rel, err := filepath.Rel(src, p)
				if err != nil {
					return err
				}
				name := filepath.ToSlash(filepath.Join(base, rel))
				return writeZipEntry(zw, p, name, fi, method)
			})
			if err != nil {
				return err
			}
		} else {
			if err := writeZipEntry(zw, src, base, info, method); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeZipEntry(zw *zip.Writer, path, name string, info os.FileInfo, method uint16) error {
	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	hdr.Name = name
	if info.IsDir() {
		hdr.Name += "/"
		hdr.Method = zip.Store
	} else {
		hdr.Method = method
	}
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return nil
	}
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	_, err = io.Copy(w, in)
	return err
}

func extractZipArchive(src, dst string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	root, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		target := filepath.Join(root, filepath.FromSlash(f.Name))
		abs, err := filepath.Abs(target)
		if err != nil || abs != root && !strings.HasPrefix(abs, root+string(os.PathSeparator)) {
			return fmt.Errorf("压缩包包含越界路径: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(abs, f.Mode().Perm()); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(abs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode().Perm())
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func createTarGz(dst string, sources []string) error {
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	gw := gzip.NewWriter(out)
	defer gw.Close()
	tw := tar.NewWriter(gw)
	defer tw.Close()
	for _, src := range sources {
		info, err := os.Stat(src)
		if err != nil {
			continue
		}
		base := filepath.Base(src)
		if info.IsDir() {
			err = filepath.Walk(src, func(p string, fi os.FileInfo, werr error) error {
				if werr != nil || p == src {
					return werr
				}
				rel, _ := filepath.Rel(src, p)
				return writeTarEntry(tw, p, filepath.ToSlash(filepath.Join(base, rel)), fi)
			})
			if err != nil {
				return err
			}
		} else {
			if err := writeTarEntry(tw, src, base, info); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeTarEntry(tw *tar.Writer, path, name string, info os.FileInfo) error {
	hdr, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	hdr.Name = name
	if info.IsDir() {
		hdr.Name += "/"
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	if info.IsDir() {
		return nil
	}
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	_, err = io.Copy(tw, in)
	return err
}

func extractTarGz(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gr.Close()
	tr := tar.NewReader(gr)
	root, _ := filepath.Abs(dst)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		abs, err := filepath.Abs(filepath.Join(root, filepath.FromSlash(hdr.Name)))
		if err != nil || abs != root && !strings.HasPrefix(abs, root+string(os.PathSeparator)) {
			return fmt.Errorf("压缩包包含越界路径: %s", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(abs, os.FileMode(hdr.Mode)&0755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
				return err
			}
			out, err := os.OpenFile(abs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0755)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, tr)
			out.Close()
			if err != nil {
				return err
			}
		}
	}
}

func isTextFile(b []byte) bool {
	if len(b) > 0 && bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	return true
}

func handleFiles(w http.ResponseWriter, r *http.Request) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	method := r.Method
	q := r.URL.Query()
	root := fileScopeRoot(r)

	switch {
	case p == "files" && method == http.MethodGet:
		path := q.Get("path")
		abs, err := resolveFilePath(path, root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			abs = filepath.Dir(abs)
		}
		entries, err := listDirEntries(abs)
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"absolutePath": abs, "root": fileRootReal(root), "scope": scopeName(root), "entries": entries})

	case p == "files/directory" && method == http.MethodGet:
		path := q.Get("path")
		if addr := q.Get("address"); addr != "" {
			path = addr
		}
		abs, err := resolveFilePath(path, root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			abs = filepath.Dir(abs)
		}
		entries, err := listDirEntries(abs)
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"absolutePath": abs, "root": fileRootReal(root), "scope": scopeName(root), "entries": entries})

	case p == "files" && method == http.MethodPost:
		var payload struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
		}
		if err := decodeJSONBody(r, &payload); err != nil {
			fail(w, "参数错误")
			return
		}
		raw := strings.TrimRight(payload.Path, "/")
		parent := ""
		name := raw
		if i := strings.LastIndex(raw, "/"); i >= 0 {
			parent = raw[:i]
			name = raw[i+1:]
		}
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "\\") {
			fail(w, "请填写合法的目录或文件名")
			return
		}
		absParent, err := resolveFilePath(parent, root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		target := filepath.Join(absParent, name)
		if payload.Kind == "dir" {
			err = os.MkdirAll(target, 0755)
		} else {
			var f *os.File
			f, err = os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if f != nil {
				f.Close()
			}
		}
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, fileEntryFrom(target, mustStat(target)))

	case p == "files" && method == http.MethodDelete:
		paths := requestPaths(r)
		if len(paths) == 0 {
			paths = []string{q.Get("path")}
		}
		targets := collectPaths(paths, root)
		if len(targets) == 0 {
			fail(w, "请选择要删除的文件")
			return
		}
		if err := moveToTrash(targets, root); err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, true)

	case p == "files/transfer" && method == http.MethodPost:
		var payload struct {
			Path      string   `json:"path"`
			Paths     []string `json:"paths"`
			Directory string   `json:"directory"`
			Move      bool     `json:"move"`
		}
		if err := decodeJSONBody(r, &payload); err != nil {
			fail(w, "参数错误")
			return
		}
		sources := payload.Paths
		if len(sources) == 0 && payload.Path != "" {
			sources = []string{payload.Path}
		}
		targetDir, err := resolveFilePath(payload.Directory, root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		if info, err := os.Stat(targetDir); err != nil || !info.IsDir() {
			fail(w, "目标目录不存在")
			return
		}
		count := 0
		for _, src := range collectPaths(sources, root) {
			if filepath.Dir(src) == targetDir && payload.Move {
				continue
			}
			dst := uniqueFilePath(filepath.Join(targetDir, filepath.Base(src)))
			if payload.Move {
				err = os.Rename(src, dst)
			} else {
				err = copyFileOrDir(src, dst)
			}
			if err == nil {
				count++
			}
		}
		ok(w, map[string]interface{}{"count": count})

	case p == "files/rename" && method == http.MethodPost:
		var payload struct {
			Path string `json:"path"`
			Name string `json:"name"`
		}
		if err := decodeJSONBody(r, &payload); err != nil {
			fail(w, "参数错误")
			return
		}
		name := strings.TrimSpace(payload.Name)
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "\\/") {
			fail(w, "名称不能包含路径")
			return
		}
		abs, err := resolveFilePath(payload.Path, root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		target := filepath.Join(filepath.Dir(abs), name)
		if _, err := os.Lstat(target); err == nil {
			fail(w, "同名文件或目录已存在")
			return
		}
		if err := os.Rename(abs, target); err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, true)

	case p == "files/permissions" && method == http.MethodPut:
		var payload struct {
			Path      string `json:"path"`
			Mode      string `json:"mode"`
			Recursive bool   `json:"recursive"`
			Owner     string `json:"owner"`
			Group     string `json:"group"`
		}
		if err := decodeJSONBody(r, &payload); err != nil {
			fail(w, "参数错误")
			return
		}
		abs, err := resolveFilePath(payload.Path, root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		args := []string{}
		if payload.Recursive {
			args = append(args, "-R")
		}
		if payload.Mode != "" {
			if !fileModeRe.MatchString(payload.Mode) {
				fail(w, "权限格式不合法，请输入 3~4 位八进制数字，如 755")
				return
			}
			args = append(args, payload.Mode)
		}
		if payload.Owner != "" || payload.Group != "" {
			owner := payload.Owner
			if owner == "" {
				owner = ":"
			}
			if payload.Group != "" {
				owner += ":" + payload.Group
			}
			cmdArgs := append([]string{"-R"}, owner)
			if !payload.Recursive {
				cmdArgs = []string{owner}
			}
			cmdArgs = append(cmdArgs, abs)
			out, err := engCmd("chown", cmdArgs...)
			if err != nil {
				fail(w, "修改所有者失败: "+out)
				return
			}
			_ = out
		}
		if len(args) > 0 {
			args = append(args, abs)
			out, err := engCmd("chmod", args...)
			if err != nil {
				fail(w, "修改权限失败: "+out)
				return
			}
			_ = out
		}
		ok(w, true)

	case p == "files/content" && method == http.MethodGet:
		abs, err := resolveFilePath(q.Get("path"), root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		info, err := os.Stat(abs)
		if err != nil {
			fail(w, "文件不存在")
			return
		}
		if info.IsDir() {
			fail(w, "不能读取目录内容")
			return
		}
		if info.Size() > 4<<20 {
			fail(w, "文件超过 4MB，无法在线编辑")
			return
		}
		b, err := os.ReadFile(abs)
		if err != nil {
			fail(w, err.Error())
			return
		}
		if !isTextFile(b) {
			fail(w, "二进制文件无法用文本编辑器打开")
			return
		}
		ok(w, map[string]interface{}{
			"content": string(b), "revision": strconv.FormatInt(info.ModTime().UnixNano(), 10),
			"size": info.Size(), "mode": fmt.Sprintf("%03o", info.Mode().Perm()),
		})

	case p == "files/content" && method == http.MethodPut:
		var payload struct {
			Path     string `json:"path"`
			Revision string `json:"revision"`
			Content  string `json:"content"`
		}
		if err := decodeJSONBody(r, &payload); err != nil {
			fail(w, "参数错误")
			return
		}
		abs, err := resolveFilePath(payload.Path, root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			fail(w, "文件不存在")
			return
		}
		if payload.Revision != "" && payload.Revision != strconv.FormatInt(info.ModTime().UnixNano(), 10) {
			fail(w, "文件已被其他程序修改，请刷新后重试")
			return
		}
		if err := os.WriteFile(abs, []byte(payload.Content), info.Mode().Perm()); err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, true)

	case p == "files/download" && method == http.MethodGet:
		abs, err := resolveFilePath(q.Get("path"), root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			fail(w, "文件不存在")
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", urlPathEscape(info.Name())))
		http.ServeFile(w, r, abs)

	case p == "files/download-archive" && method == http.MethodPost:
		paths := collectPaths(requestPaths(r), root)
		if len(paths) == 0 {
			fail(w, "请选择要下载的文件")
			return
		}
		tmp := filepath.Join(os.TempDir(), fmt.Sprintf("panel-download-%d.zip", time.Now().UnixNano()))
		if err := createZipArchive(tmp, paths, true); err != nil {
			fail(w, err.Error())
			return
		}
		defer os.Remove(tmp)
		b, err := os.ReadFile(tmp)
		if err != nil {
			fail(w, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename=files.zip")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)

	case p == "files/upload" && method == http.MethodPost:
		if err := r.ParseMultipartForm(512 << 20); err != nil {
			fail(w, "上传失败: "+err.Error())
			return
		}
		dir, err := resolveFilePath(r.FormValue("path"), root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			fail(w, "目标目录不存在")
			return
		}
		f, header, err := r.FormFile("file")
		if err != nil {
			fail(w, "请选择要上传的文件")
			return
		}
		defer f.Close()
		target := uniqueFilePath(filepath.Join(dir, filepath.Base(header.Filename)))
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			fail(w, err.Error())
			return
		}
		_, err = io.Copy(out, io.LimitReader(f, 512<<20))
		out.Close()
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, fileEntryFrom(target, mustStat(target)))

	case p == "files/compress" && method == http.MethodPost:
		var payload struct {
			Path  string   `json:"path"`
			Name  string   `json:"name"`
			Level string   `json:"level"`
			Paths []string `json:"paths"`
		}
		if err := decodeJSONBody(r, &payload); err != nil {
			fail(w, "参数错误")
			return
		}
		dir, err := resolveFilePath(payload.Path, root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			fail(w, "目标目录不存在")
			return
		}
		sources := collectPaths(payload.Paths, root)
		if len(sources) == 0 {
			entries, _ := listDirEntries(dir)
			for _, e := range entries {
				sources = append(sources, e.Path)
			}
		}
		name := strings.TrimSpace(payload.Name)
		if name == "" {
			name = "files.zip"
		}
		if name == "." || name == ".." || strings.ContainsAny(name, "\\/") {
			fail(w, "压缩包名称不合法")
			return
		}
		if !strings.HasSuffix(strings.ToLower(name), ".zip") && !strings.HasSuffix(strings.ToLower(name), ".tar.gz") {
			name += ".zip"
		}
		dst := uniqueFilePath(filepath.Join(dir, name))
		if strings.HasSuffix(strings.ToLower(dst), ".tar.gz") {
			err = createTarGz(dst, sources)
		} else {
			err = createZipArchive(dst, sources, payload.Level != "store")
		}
		if err != nil {
			fail(w, "压缩失败: "+err.Error())
			return
		}
		ok(w, fileEntryFrom(dst, mustStat(dst)))

	case p == "files/extract" && method == http.MethodPost:
		var payload struct {
			Path string `json:"path"`
			Name string `json:"name"`
		}
		if err := decodeJSONBody(r, &payload); err != nil {
			fail(w, "参数错误")
			return
		}
		src := payload.Path
		if src == "" && payload.Name != "" {
			src = payload.Name
		}
		abs, err := resolveFilePath(src, root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		dstDir := filepath.Dir(abs)
		lower := strings.ToLower(abs)
		if strings.HasSuffix(lower, ".zip") {
			err = extractZipArchive(abs, dstDir)
		} else if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
			err = extractTarGz(abs, dstDir)
		} else {
			err = fmt.Errorf("仅支持 zip 和 tar.gz 压缩包")
		}
		if err != nil {
			fail(w, "解压失败: "+err.Error())
			return
		}
		ok(w, true)

	case p == "files/search" && method == http.MethodGet:
		base, err := resolveFilePath(q.Get("path"), root)
		if err != nil {
			fail(w, err.Error())
			return
		}
		keyword := strings.ToLower(strings.TrimSpace(q.Get("keyword")))
		if keyword == "" {
			ok(w, map[string]interface{}{"entries": []FileEntry{}})
			return
		}
		recursive := q.Get("recursive") != "false"
		searchContent := q.Get("content") == "true"
		results := []FileEntry{}
		limited := false
		var walk func(dir string) error
		walk = func(dir string) error {
			if limited {
				return nil
			}
			entries, err := listDirEntries(dir)
			if err != nil {
				return nil
			}
			for _, e := range entries {
				if limited {
					return nil
				}
				match := strings.Contains(strings.ToLower(e.Name), keyword)
				if !match && searchContent && e.Kind == "file" && e.Size <= 2<<20 {
					if b, err := os.ReadFile(e.Path); err == nil && isTextFile(b) && strings.Contains(strings.ToLower(string(b)), keyword) {
						match = true
					}
				}
				if match {
					results = append(results, e)
					if len(results) >= 500 {
						limited = true
						return nil
					}
				}
				if recursive && e.Kind == "dir" {
					_ = walk(e.Path)
				}
			}
			return nil
		}
		_ = walk(base)
		ok(w, map[string]interface{}{"entries": results, "limited": limited})

	case p == "files/trash" && method == http.MethodGet:
		ok(w, map[string]interface{}{"items": loadFileTrash().Items})

	case p == "files/trash/restore" && method == http.MethodPost:
		st := loadFileTrash()
		id := q.Get("id")
		found := -1
		for i, it := range st.Items {
			if it.ID == id {
				found = i
				break
			}
		}
		if found < 0 {
			fail(w, "回收站记录不存在")
			return
		}
		it := st.Items[found]
		storage := filepath.Join(fileTrashDir, it.ID, it.Name)
		target := uniqueFilePath(it.Path)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			fail(w, err.Error())
			return
		}
		if err := os.Rename(storage, target); err != nil {
			fail(w, err.Error())
			return
		}
		_ = os.RemoveAll(filepath.Dir(storage))
		st.Items = append(st.Items[:found], st.Items[found+1:]...)
		_ = saveFileTrash(st)
		ok(w, true)

	case p == "files/trash" && method == http.MethodDelete:
		st := loadFileTrash()
		id := q.Get("id")
		next := make([]FileTrashItem, 0, len(st.Items))
		removed := false
		for _, it := range st.Items {
			if it.ID == id {
				_ = os.RemoveAll(filepath.Join(fileTrashDir, it.ID))
				removed = true
			} else {
				next = append(next, it)
			}
		}
		if !removed {
			fail(w, "回收站记录不存在")
			return
		}
		st.Items = next
		_ = saveFileTrash(st)
		ok(w, true)

	case p == "files/trash/clear" && method == http.MethodPost:
		st := loadFileTrash()
		for _, it := range st.Items {
			_ = os.RemoveAll(filepath.Join(fileTrashDir, it.ID))
		}
		st.Items = []FileTrashItem{}
		_ = saveFileTrash(st)
		ok(w, true)

	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}

func mustStat(path string) os.FileInfo {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	return info
}

func urlPathEscape(s string) string {
	var buf strings.Builder
	for _, b := range []byte(s) {
		if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '-' || b == '_' || b == '.' || b == '~' {
			buf.WriteByte(b)
		} else {
			fmt.Fprintf(&buf, "%%%02X", b)
		}
	}
	return buf.String()
}
