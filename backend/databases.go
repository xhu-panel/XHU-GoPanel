package main

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	dbDataDir    = "/opt/panel-go/data"
	dbBackupDir  = "/opt/panel-go/data/db_backups"
	dbTrashDir   = "/opt/panel-go/data/db_trash"
	dbRootFile   = "/opt/panel-go/data/db_root.json"
	dbConfigFile = "/opt/panel-go/data/db_meta.json"
)

var dbIdentRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
var dbSystemNames = map[string]bool{
	"information_schema": true, "mysql": true, "performance_schema": true, "sys": true,
}

type DBMeta struct {
	Remark    string `json:"remark"`
	User      string `json:"user"`
	Access    string `json:"access"`
	CreatedAt int64  `json:"createdAt"`
}

type RemoteDB struct {
	ID       int64  `json:"id"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Remark   string `json:"remark"`
}

type DBState struct {
	Meta        map[string]DBMeta            `json:"meta"`
	Remote      []RemoteDB                   `json:"remote"`
	EngineMeta  map[string]map[string]DBMeta `json:"engineMeta,omitempty"`
	SQLServerSA string                       `json:"sqlserverSA,omitempty"`
}

type DBStore struct {
	mu    sync.Mutex
	state DBState
	path  string
}

func NewDBStore(path string) (*DBStore, error) {
	s := &DBStore{path: path, state: DBState{Meta: map[string]DBMeta{}, Remote: []RemoteDB{}}}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &s.state)
	}
	if s.state.Meta == nil {
		s.state.Meta = map[string]DBMeta{}
	}
	if s.state.EngineMeta == nil {
		s.state.EngineMeta = map[string]map[string]DBMeta{}
	}
	for _, dir := range []string{dbDataDir, dbBackupDir, dbTrashDir} {
		_ = os.MkdirAll(dir, 0755)
	}
	return s, nil
}

func (s *DBStore) persist() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0644)
}

func (s *DBStore) getMeta(name string) DBMeta {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Meta[name]
}

func (s *DBStore) setMeta(name string, m DBMeta) error {
	s.mu.Lock()
	s.state.Meta[name] = m
	b, err := json.MarshalIndent(s.state, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0644)
}

func (s *DBStore) removeMeta(name string) error {
	s.mu.Lock()
	delete(s.state.Meta, name)
	b, err := json.MarshalIndent(s.state, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0644)
}

func (s *DBStore) remotes() []RemoteDB {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]RemoteDB, len(s.state.Remote))
	copy(out, s.state.Remote)
	return out
}

func dbRootPassword() string {
	b, err := os.ReadFile(dbRootFile)
	if err != nil {
		return ""
	}
	var v struct {
		Password string `json:"password"`
	}
	if json.Unmarshal(b, &v) != nil {
		return ""
	}
	return v.Password
}

func dbSaveRootPassword(pw string) error {
	b, _ := json.Marshal(map[string]string{"password": pw})
	if err := os.WriteFile(dbRootFile, b, 0600); err != nil {
		return err
	}
	line := "[client]\nuser=root\n"
	if pw != "" {
		line += "password=" + pw + "\n"
	}
	return os.WriteFile("/root/.my.cnf", []byte(line), 0600)
}

func dbMySQLArgs(sql string) []string {
	args := []string{"-uroot", "--batch", "--skip-column-names"}
	if pw := dbRootPassword(); pw != "" {
		args = append(args, "-p"+pw)
	}
	return append(args, "-e", sql)
}

func dbQuery(sql string) ([][]string, error) {
	cmd := exec.Command("mysql", dbMySQLArgs(sql)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %s", err.Error(), strings.TrimSpace(stderr.String()))
	}
	lines := strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n")
	rows := make([][]string, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			continue
		}
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows, nil
}

func dbExec(sql string) error {
	_, err := dbQuery(sql)
	return err
}

func dbImport(sql string, dbName string) error {
	args := []string{"-uroot"}
	if pw := dbRootPassword(); pw != "" {
		args = append(args, "-p"+pw)
	}
	if dbName != "" {
		args = append(args, dbName)
	}
	cmd := exec.Command("mysql", args...)
	cmd.Stdin = strings.NewReader(sql)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %s", err.Error(), strings.TrimSpace(stderr.String()))
	}
	return nil
}

func dbDump(name string, tables []string) (string, error) {
	args := []string{"-uroot"}
	if pw := dbRootPassword(); pw != "" {
		args = append(args, "-p"+pw)
	}
	args = append(args, "--single-transaction", "--routines", "--events", name)
	if len(tables) > 0 {
		args = append(args, tables...)
	}
	cmd := exec.Command("mysqldump", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s: %s", err.Error(), strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func dbQuoteIdent(s string) string {
	return "`" + strings.ReplaceAll(s, "`", "``") + "`"
}

func dbQuoteStr(s string) string {
	r := strings.NewReplacer("\\", "\\\\", "'", "\\'")
	return "'" + r.Replace(s) + "'"
}

func dbValidName(s string) bool {
	return dbIdentRe.MatchString(s) && !dbSystemNames[s]
}

func dbServiceStatus() (installed bool, running bool, version string) {
	if _, err := exec.LookPath("mysqld"); err != nil {
		if _, err2 := exec.LookPath("mariadbd"); err2 != nil {
			return false, false, ""
		}
	}
	out, _ := exec.Command("mysql", "--version").Output()
	version = strings.TrimSpace(string(out))
	if i := strings.Index(version, " for "); i > 0 {
		version = version[:i]
	}
	o, _ := exec.Command("systemctl", "is-active", "mysql").Output()
	running = strings.TrimSpace(string(o)) == "active"
	if !running {
		o, _ = exec.Command("systemctl", "is-active", "mariadb").Output()
		running = strings.TrimSpace(string(o)) == "active"
	}
	return true, running, version
}

func redisServiceStatus() (installed bool, running bool, version string) {
	if _, err := exec.LookPath("redis-server"); err != nil {
		return false, false, ""
	}
	out, _ := exec.Command("redis-server", "--version").Output()
	version = strings.TrimSpace(string(out))
	if i := strings.Index(version, "="); i > 0 {
		version = strings.TrimPrefix(version[i+1:], " ")
	}
	o, _ := exec.Command("systemctl", "is-active", "redis-server").Output()
	running = strings.TrimSpace(string(o)) == "active"
	return true, running, version
}

type DBItem struct {
	Name      string  `json:"name"`
	User      string  `json:"user"`
	Charset   string  `json:"charset"`
	SizeMB    float64 `json:"size"`
	Tables    int     `json:"tables"`
	Remark    string  `json:"remark"`
	Backups   int     `json:"backups"`
	Access    string  `json:"access"`
	CreatedAt int64   `json:"createdAt"`
}

func (s *DBStore) listItems() ([]DBItem, error) {
	rows, err := dbQuery("SELECT SCHEMA_NAME, DEFAULT_CHARACTER_SET_NAME FROM information_schema.SCHEMATA")
	if err != nil {
		return nil, err
	}
	items := []DBItem{}
	for _, r := range rows {
		if len(r) < 2 || dbSystemNames[r[0]] {
			continue
		}
		name := r[0]
		meta := s.getMeta(name)
		statRows, _ := dbQuery(fmt.Sprintf("SELECT COUNT(*), COALESCE(SUM(DATA_LENGTH+INDEX_LENGTH),0) FROM information_schema.TABLES WHERE TABLE_SCHEMA=%s", dbQuoteStr(name)))
		tables, sizeBytes := 0, int64(0)
		if len(statRows) >= 2 && len(statRows[0]) >= 1 {
			tables, _ = strconv.Atoi(statRows[0][0])
		}
		if len(statRows) >= 2 && len(statRows[1]) >= 1 {
			sizeBytes, _ = strconv.ParseInt(statRows[1][0], 10, 64)
		}
		user := meta.User
		if user == "" {
			user = name
		}
		access := meta.Access
		if access == "" {
			access = "localhost"
		}
		backups := 0
		if entries, err := os.ReadDir(filepath.Join(dbBackupDir, name)); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					backups++
				}
			}
		}
		items = append(items, DBItem{
			Name: name, User: user, Charset: r[1],
			SizeMB:    float64(sizeBytes) / 1024 / 1024,
			Tables:    tables,
			Remark:    meta.Remark,
			Backups:   backups,
			Access:    access,
			CreatedAt: meta.CreatedAt,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, nil
}

func decodeJSONBody(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(v)
}

func handleDatabases(w http.ResponseWriter, r *http.Request, store *DBStore) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	seg := strings.Split(p, "/")
	method := r.Method

	switch {
	case p == "databases/status" && method == http.MethodGet:
		mysqlOK, mysqlRun, mysqlVer := dbServiceStatus()
		redisOK, redisRun, redisVer := redisServiceStatus()
		ok(w, map[string]interface{}{
			"mysql": map[string]interface{}{"installed": mysqlOK, "running": mysqlRun, "version": mysqlVer},
			"redis": map[string]interface{}{"installed": redisOK, "running": redisRun, "version": redisVer},
		})
	case p == "databases" && method == http.MethodGet:
		items, err := store.listItems()
		if err != nil {
			fail(w, "无法读取数据库: "+err.Error())
			return
		}
		ok(w, map[string]interface{}{"items": items, "total": len(items)})
	case p == "databases" && method == http.MethodPost:
		handleDBCreate(w, r, store)
	case p == "databases/backups" && method == http.MethodGet:
		ok(w, listAllBackups())
	case p == "databases/backups" && method == http.MethodPost:
		handleDBBackupAll(w, r, store)
	case p == "databases/export" && method == http.MethodPost:
		handleDBExport(w, r, store)
	case p == "databases/import" && method == http.MethodPost:
		handleDBImport(w, r, "")
	case p == "databases/root-password" && method == http.MethodGet:
		pw := dbRootPassword()
		if r.URL.Query().Get("reveal") != "1" {
			pw = ""
		}
		ok(w, map[string]interface{}{"password": pw, "hasPassword": pw != ""})
	case p == "databases/root-password" && method == http.MethodPost:
		handleDBRootPassword(w, r)
	case p == "databases/remote" && method == http.MethodGet:
		ok(w, map[string]interface{}{"items": store.remotes()})
	case p == "databases/remote" && method == http.MethodPost:
		handleDBRemoteAdd(w, r, store)
	case len(seg) == 3 && seg[0] == "databases" && seg[1] == "remote" && method == http.MethodDelete:
		handleDBRemoteDelete(w, store, seg[2])
	case len(seg) == 4 && seg[0] == "databases" && seg[1] == "trash" && seg[3] == "restore" && method == http.MethodPost:
		handleDBTrashRestore(w, store, seg[2])
	case len(seg) == 3 && seg[0] == "databases" && seg[1] == "trash" && method == http.MethodDelete:
		if err := os.Remove(filepath.Join(dbTrashDir, filepath.Base(seg[2]))); err != nil {
			fail(w, err.Error())
		} else {
			ok(w, true)
		}
	case p == "databases/trash" && method == http.MethodGet:
		ok(w, map[string]interface{}{"items": listTrash()})
	case p == "databases/tuning" && method == http.MethodGet:
		ok(w, dbTuningParams())
	case p == "databases/tuning" && method == http.MethodPost:
		handleDBTuningApply(w, r)
	case strings.HasPrefix(p, "databases/redis/"):
		handleRedis(w, r)
	case len(seg) >= 5 && seg[0] == "databases" && seg[2] == "backups" && seg[4] == "restore" && method == http.MethodPost:
		handleDBBackupRestore(w, seg[1], seg[3])
	case len(seg) == 4 && seg[0] == "databases" && seg[2] == "backups" && method == http.MethodDelete:
		if !dbValidName(seg[1]) {
			fail(w, "数据库名不合法")
			return
		}
		path := filepath.Join(dbBackupDir, seg[1], filepath.Base(seg[3]))
		if err := os.Remove(path); err != nil {
			fail(w, err.Error())
		} else {
			ok(w, true)
		}
	case len(seg) == 3 && seg[0] == "databases" && seg[2] == "backups":
		if method == http.MethodGet {
			ok(w, map[string]interface{}{"items": listDBBackups(seg[1])})
		} else if method == http.MethodPost {
			handleDBBackupOne(w, r, seg[1])
		}
	case len(seg) == 3 && seg[0] == "databases" && seg[2] == "access" && method == http.MethodPost:
		handleDBAccess(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "databases" && seg[2] == "tables" && method == http.MethodGet:
		handleDBTables(w, seg[1])
	case len(seg) == 3 && seg[0] == "databases" && seg[2] == "tools" && method == http.MethodPost:
		handleDBTools(w, r, seg[1])
	case len(seg) == 3 && seg[0] == "databases" && seg[2] == "password" && method == http.MethodPost:
		handleDBPassword(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "databases" && seg[2] == "export" && method == http.MethodGet:
		handleDBExportGet(w, seg[1])
	case len(seg) == 3 && seg[0] == "databases" && seg[2] == "import" && method == http.MethodPost:
		handleDBImport(w, r, seg[1])
	case len(seg) == 2 && seg[0] == "databases" && method == http.MethodGet:
		items, err := store.listItems()
		if err != nil {
			fail(w, err.Error())
			return
		}
		for _, it := range items {
			if it.Name == seg[1] {
				ok(w, it)
				return
			}
		}
		fail(w, "数据库不存在")
	case len(seg) == 2 && seg[0] == "databases" && method == http.MethodDelete:
		handleDBDelete(w, store, seg[1])
	case len(seg) == 2 && seg[0] == "databases" && method == http.MethodPut:
		handleDBUpdate(w, r, store, seg[1])
	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}

func handleDBCreate(w http.ResponseWriter, r *http.Request, store *DBStore) {
	var payload struct {
		Name    string `json:"name"`
		User    string `json:"user"`
		Pass    string `json:"password"`
		Access  string `json:"access"`
		Charset string `json:"charset"`
		Remark  string `json:"remark"`
	}
	if err := decodeJSONBody(r, &payload); err != nil {
		fail(w, "参数错误")
		return
	}
	name := strings.TrimSpace(payload.Name)
	user := strings.TrimSpace(payload.User)
	if user == "" {
		user = name
	}
	if !dbValidName(name) || !dbValidName(user) {
		fail(w, "数据库名和用户名需为字母开头，只能包含字母、数字和下划线")
		return
	}
	if len(payload.Pass) < 8 || len(payload.Pass) > 128 || strings.ContainsAny(payload.Pass, "\r\n") {
		fail(w, "密码需为 8 到 128 位，且不能换行")
		return
	}
	host := "localhost"
	if payload.Access == "%" || payload.Access == "all" {
		host = "%"
	}
	charset := payload.Charset
	if charset == "" {
		charset = "utf8mb4"
	}
	sqls := []string{
		fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s DEFAULT CHARACTER SET %s", dbQuoteIdent(name), dbQuoteIdent(charset)),
		fmt.Sprintf("CREATE USER IF NOT EXISTS %s@%s IDENTIFIED BY %s", dbQuoteIdent(user), dbQuoteStr(host), dbQuoteStr(payload.Pass)),
		fmt.Sprintf("GRANT ALL PRIVILEGES ON %s.* TO %s@%s", dbQuoteIdent(name), dbQuoteIdent(user), dbQuoteStr(host)),
		"FLUSH PRIVILEGES",
	}
	for _, q := range sqls {
		if err := dbExec(q); err != nil {
			fail(w, "创建数据库失败: "+err.Error())
			return
		}
	}
	_ = store.setMeta(name, DBMeta{Remark: payload.Remark, User: user, Access: host, CreatedAt: time.Now().Unix()})
	ok(w, map[string]interface{}{"name": name, "user": user, "access": host})
}

func handleDBDelete(w http.ResponseWriter, store *DBStore, name string) {
	if !dbValidName(name) {
		fail(w, "数据库名不合法或不允许删除系统库")
		return
	}
	meta := store.getMeta(name)
	dump, err := dbDump(name, nil)
	if err == nil {
		_ = os.WriteFile(filepath.Join(dbTrashDir, fmt.Sprintf("%s-%d.sql", name, time.Now().Unix())), []byte(dump), 0644)
	}
	if err := dbExec(fmt.Sprintf("DROP DATABASE IF EXISTS %s", dbQuoteIdent(name))); err != nil {
		fail(w, err.Error())
		return
	}
	if meta.User != "" {
		_ = dbExec(fmt.Sprintf("DROP USER IF EXISTS %s@%s", dbQuoteIdent(meta.User), dbQuoteStr(meta.Access)))
	}
	_ = store.removeMeta(name)
	ok(w, true)
}

func handleDBUpdate(w http.ResponseWriter, r *http.Request, store *DBStore, name string) {
	if !dbValidName(name) {
		fail(w, "数据库名不合法")
		return
	}
	var payload struct {
		Remark string `json:"remark"`
	}
	if err := decodeJSONBody(r, &payload); err != nil {
		fail(w, "参数错误")
		return
	}
	meta := store.getMeta(name)
	meta.Remark = payload.Remark
	if err := store.setMeta(name, meta); err != nil {
		fail(w, err.Error())
		return
	}
	ok(w, meta)
}

func handleDBAccess(w http.ResponseWriter, r *http.Request, store *DBStore, name string) {
	if !dbValidName(name) {
		fail(w, "数据库名不合法")
		return
	}
	var payload struct {
		User   string `json:"user"`
		Access string `json:"access"` // all / readonly
		Host   string `json:"host"`
	}
	if err := decodeJSONBody(r, &payload); err != nil {
		fail(w, "参数错误")
		return
	}
	meta := store.getMeta(name)
	user := payload.User
	if user == "" {
		user = meta.User
	}
	if user == "" {
		user = name
	}
	if !dbValidName(user) {
		fail(w, "用户名不合法")
		return
	}
	host := payload.Host
	if host == "" {
		host = meta.Access
	}
	if host == "" {
		host = "localhost"
	}
	priv := "ALL PRIVILEGES"
	if payload.Access == "readonly" {
		priv = "SELECT, SHOW VIEW"
	}
	sqls := []string{
		fmt.Sprintf("CREATE USER IF NOT EXISTS %s@%s IDENTIFIED BY %s", dbQuoteIdent(user), dbQuoteStr(host), dbQuoteStr(randomPassword(16))),
		fmt.Sprintf("REVOKE ALL PRIVILEGES ON %s.* FROM %s@%s", dbQuoteIdent(name), dbQuoteIdent(user), dbQuoteStr(host)),
		fmt.Sprintf("GRANT %s ON %s.* TO %s@%s", priv, dbQuoteIdent(name), dbQuoteIdent(user), dbQuoteStr(host)),
		"FLUSH PRIVILEGES",
	}
	for _, q := range sqls {
		_ = dbExec(q)
	}
	meta.User = user
	meta.Access = host
	_ = store.setMeta(name, meta)
	ok(w, map[string]interface{}{"user": user, "access": payload.Access, "host": host})
}

func handleDBTables(w http.ResponseWriter, name string) {
	if !dbValidName(name) {
		fail(w, "数据库名不合法")
		return
	}
	rows, err := dbQuery(fmt.Sprintf("SELECT TABLE_NAME, ENGINE, TABLE_ROWS, DATA_LENGTH, INDEX_LENGTH, DATA_FREE FROM information_schema.TABLES WHERE TABLE_SCHEMA=%s ORDER BY TABLE_NAME", dbQuoteStr(name)))
	if err != nil {
		fail(w, "无法读取数据表: "+err.Error())
		return
	}
	items := []map[string]interface{}{}
	for _, r := range rows {
		if len(r) < 6 {
			continue
		}
		tr, _ := strconv.ParseInt(r[2], 10, 64)
		dl, _ := strconv.ParseInt(r[3], 10, 64)
		il, _ := strconv.ParseInt(r[4], 10, 64)
		df, _ := strconv.ParseInt(r[5], 10, 64)
		items = append(items, map[string]interface{}{
			"name": r[0], "engine": r[1], "rows": tr,
			"data": fmt.Sprintf("%.2f MB", float64(dl)/1024/1024),
			"index": fmt.Sprintf("%.2f MB", float64(il)/1024/1024),
			"total": fmt.Sprintf("%.2f MB", float64(dl+il)/1024/1024),
			"fragment": fmt.Sprintf("%.2f MB", float64(df)/1024/1024),
		})
	}
	ok(w, map[string]interface{}{"items": items, "total": len(items)})
}

func handleDBTools(w http.ResponseWriter, r *http.Request, name string) {
	if !dbValidName(name) {
		fail(w, "数据库名不合法")
		return
	}
	var payload struct {
		Action string   `json:"action"`
		Tables []string `json:"tables"`
	}
	if err := decodeJSONBody(r, &payload); err != nil {
		fail(w, "参数错误")
		return
	}
	verb := map[string]string{"check": "CHECK TABLE", "repair": "REPAIR TABLE", "optimize": "OPTIMIZE TABLE"}[payload.Action]
	if verb == "" {
		fail(w, "不支持的操作")
		return
	}
	rows, err := dbQuery(fmt.Sprintf("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA=%s", dbQuoteStr(name)))
	if err != nil {
		fail(w, err.Error())
		return
	}
	targets := payload.Tables
	if len(targets) == 0 {
		for _, r := range rows {
			if len(r) > 0 {
				targets = append(targets, r[0])
			}
		}
	}
	results := []map[string]string{}
	valid := map[string]bool{}
	for _, r := range rows {
		if len(r) > 0 {
			valid[r[0]] = true
		}
	}
	for _, t := range targets {
		if !valid[t] || !dbIdentRe.MatchString(t) {
			continue
		}
		out, err := dbQuery(fmt.Sprintf("%s %s.%s", verb, dbQuoteIdent(name), dbQuoteIdent(t)))
		msg := "OK"
		if err != nil {
			msg = err.Error()
		} else if len(out) > 0 && len(out[len(out)-1]) >= 4 {
			msg = out[len(out)-1][3]
		}
		results = append(results, map[string]string{"table": t, "result": msg})
	}
	ok(w, map[string]interface{}{"items": results})
}

func handleDBPassword(w http.ResponseWriter, r *http.Request, store *DBStore, name string) {
	if !dbValidName(name) {
		fail(w, "数据库名不合法")
		return
	}
	var payload struct {
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if err := decodeJSONBody(r, &payload); err != nil {
		fail(w, "参数错误")
		return
	}
	if len(payload.Password) < 8 || len(payload.Password) > 128 {
		fail(w, "密码需为 8 到 128 位")
		return
	}
	meta := store.getMeta(name)
	user := payload.User
	if user == "" {
		user = meta.User
	}
	if user == "" {
		user = name
	}
	if !dbValidName(user) {
		fail(w, "用户名不合法")
		return
	}
	host := meta.Access
	if host == "" {
		host = "localhost"
	}
	if err := dbExec(fmt.Sprintf("ALTER USER %s@%s IDENTIFIED BY %s", dbQuoteIdent(user), dbQuoteStr(host), dbQuoteStr(payload.Password))); err != nil {
		fail(w, err.Error())
		return
	}
	ok(w, true)
}

func handleDBRootPassword(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Password string `json:"password"`
		Confirm  string `json:"confirm"`
	}
	if err := decodeJSONBody(r, &payload); err != nil {
		fail(w, "参数错误")
		return
	}
	if payload.Password != payload.Confirm {
		fail(w, "两次输入的密码不一致")
		return
	}
	if len(payload.Password) < 8 || strings.ContainsAny(payload.Password, "\r\n") {
		fail(w, "密码需至少 8 位且不能换行")
		return
	}
	if err := dbExec(fmt.Sprintf("ALTER USER 'root'@'localhost' IDENTIFIED BY %s", dbQuoteStr(payload.Password))); err != nil {
		fail(w, "修改 root 密码失败: "+err.Error())
		return
	}
	_ = dbExec("FLUSH PRIVILEGES")
	if err := dbSaveRootPassword(payload.Password); err != nil {
		fail(w, "密码已修改，但保存凭据失败: "+err.Error())
		return
	}
	ok(w, true)
}

type BackupFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	Time int64  `json:"time"`
	Note string `json:"note"`
}

func listDBBackups(name string) []BackupFile {
	items := []BackupFile{}
	entries, err := os.ReadDir(filepath.Join(dbBackupDir, name))
	if err != nil {
		return items
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, _ := e.Info()
		typ := "全量"
		note := "全量备份导出整个数据库"
		if strings.Contains(e.Name(), "-inc-") {
			typ = "增量"
			note = "增量备份只导出有变化的表"
		}
		items = append(items, BackupFile{Name: e.Name(), Type: typ, Size: info.Size(), Time: info.ModTime().Unix(), Note: note})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Time > items[j].Time })
	return items
}

func listAllBackups() []map[string]interface{} {
	out := []map[string]interface{}{}
	dirs, err := os.ReadDir(dbBackupDir)
	if err != nil {
		return out
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		for _, b := range listDBBackups(d.Name()) {
			out = append(out, map[string]interface{}{"database": d.Name, "name": b.Name, "type": b.Type, "size": b.Size, "time": b.Time})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := out[i]["time"].(int64)
		b, _ := out[j]["time"].(int64)
		return a > b
	})
	return out
}

func handleDBBackupOne(w http.ResponseWriter, r *http.Request, name string) {
	if !dbValidName(name) {
		fail(w, "数据库名不合法")
		return
	}
	var payload struct {
		Incremental bool `json:"incremental"`
	}
	_ = decodeJSONBody(r, &payload)
	res, err := doDBBackupOne(name, payload.Incremental)
	if err != nil {
		fail(w, err.Error())
		return
	}
	ok(w, res)
}

func doDBBackupOne(name string, incremental bool) (map[string]interface{}, error) {
	dir := filepath.Join(dbBackupDir, name)
	_ = os.MkdirAll(dir, 0755)
	var tables []string
	prefix := fmt.Sprintf("%s-full-", name)
	if incremental {
		files, _ := os.ReadDir(dir)
		last := int64(0)
		for _, f := range files {
			if !strings.HasPrefix(f.Name(), name+"-") {
				continue
			}
			info, _ := f.Info()
			if info.ModTime().Unix() > last {
				last = info.ModTime().Unix()
			}
		}
		if last == 0 {
			return nil, fmt.Errorf("做增量备份前，需要已有一份全量备份")
		}
		rows, err := dbQuery(fmt.Sprintf("SELECT TABLE_NAME, UNIX_TIMESTAMP(UPDATE_TIME) FROM information_schema.TABLES WHERE TABLE_SCHEMA=%s", dbQuoteStr(name)))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if len(row) < 2 || row[1] == "NULL" {
				continue
			}
			ts, _ := strconv.ParseInt(row[1], 10, 64)
			if ts >= last {
				tables = append(tables, row[0])
			}
		}
		if len(tables) == 0 {
			return map[string]interface{}{"skipped": true, "message": "数据没有变化，未生成新备份"}, nil
		}
		prefix = fmt.Sprintf("%s-inc-", name)
	}
	dump, err := dbDump(name, tables)
	if err != nil {
		return nil, fmt.Errorf("备份失败: %s", err.Error())
	}
	fileName := fmt.Sprintf("%s%d.sql", prefix, time.Now().Unix())
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(dump), 0644); err != nil {
		return nil, err
	}
	if incremental {
		return map[string]interface{}{"file": fileName, "message": "增量备份已完成"}, nil
	}
	return map[string]interface{}{"file": fileName, "message": "全量备份已完成"}, nil
}

func handleDBBackupAll(w http.ResponseWriter, r *http.Request, store *DBStore) {
	var payload struct {
		Incremental bool `json:"incremental"`
	}
	_ = decodeJSONBody(r, &payload)
	items, err := store.listItems()
	if err != nil {
		fail(w, err.Error())
		return
	}
	count := 0
	for _, it := range items {
		if _, err := doDBBackupOne(it.Name, payload.Incremental); err == nil {
			count++
		}
	}
	msg := "全量备份已完成"
	if payload.Incremental {
		msg = "增量备份已完成"
	}
	ok(w, map[string]interface{}{"count": count, "message": msg})
}

func handleDBBackupRestore(w http.ResponseWriter, name, file string) {
	if !dbValidName(name) {
		fail(w, "数据库名不合法")
		return
	}
	path := filepath.Join(dbBackupDir, name, filepath.Base(file))
	b, err := os.ReadFile(path)
	if err != nil {
		fail(w, "备份文件不存在")
		return
	}
	if err := dbExec(fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s", dbQuoteIdent(name))); err != nil {
		fail(w, err.Error())
		return
	}
	if err := dbImport(string(b), name); err != nil {
		fail(w, "恢复失败: "+err.Error())
		return
	}
	ok(w, true)
}

type TrashItem struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Time int64  `json:"time"`
}

func listTrash() []TrashItem {
	out := []TrashItem{}
	entries, err := os.ReadDir(dbTrashDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		info, _ := e.Info()
		out = append(out, TrashItem{Name: e.Name(), Size: info.Size(), Time: info.ModTime().Unix()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}

func handleDBTrashRestore(w http.ResponseWriter, store *DBStore, file string) {
	clean := filepath.Base(file)
	if !strings.HasSuffix(clean, ".sql") {
		fail(w, "文件不合法")
		return
	}
	b, err := os.ReadFile(filepath.Join(dbTrashDir, clean))
	if err != nil {
		fail(w, "回收站文件不存在")
		return
	}
	name := strings.SplitN(clean, "-", 2)[0]
	if !dbValidName(name) {
		fail(w, "数据库名不合法")
		return
	}
	if err := dbExec(fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s", dbQuoteIdent(name))); err != nil {
		fail(w, err.Error())
		return
	}
	if err := dbImport(string(b), name); err != nil {
		fail(w, err.Error())
		return
	}
	_ = store.setMeta(name, DBMeta{User: name, Access: "localhost", CreatedAt: time.Now().Unix()})
	ok(w, map[string]interface{}{"name": name, "message": "数据库已从回收站恢复"})
}

func handleDBExport(w http.ResponseWriter, r *http.Request, store *DBStore) {
	var payload struct {
		Name   string `json:"name"`
		Format string `json:"format"`
		All    bool   `json:"all"`
	}
	if err := decodeJSONBody(r, &payload); err != nil {
		fail(w, "参数错误")
		return
	}
	if payload.Format == "" {
		payload.Format = "sql"
	}
	if payload.All || payload.Name == "" || payload.Name == "all" {
		items, _ := store.listItems()
		var buf strings.Builder
		for _, it := range items {
			dump, err := dbDump(it.Name, nil)
			if err == nil {
				buf.WriteString(fmt.Sprintf("-- Database: %s\nCREATE DATABASE IF NOT EXISTS %s;\nUSE %s;\n%s\n", it.Name, dbQuoteIdent(it.Name), dbQuoteIdent(it.Name), dump))
			}
		}
		sendDumpDownload(w, "all", payload.Format, buf.String())
		return
	}
	if !dbValidName(payload.Name) {
		fail(w, "数据库名不合法")
		return
	}
	dump, err := dbDump(payload.Name, nil)
	if err != nil {
		fail(w, "导出失败: "+err.Error())
		return
	}
	sendDumpDownload(w, payload.Name, payload.Format, dump)
}

func handleDBExportGet(w http.ResponseWriter, name string) {
	if !dbValidName(name) {
		fail(w, "数据库名不合法")
		return
	}
	dump, err := dbDump(name, nil)
	if err != nil {
		fail(w, "导出失败: "+err.Error())
		return
	}
	sendDumpDownload(w, name, "sql", dump)
}

func sendDumpDownload(w http.ResponseWriter, name, format, content string) {
	var body []byte
	ext := "sql"
	switch format {
	case "gz":
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write([]byte(content))
		_ = zw.Close()
		body = buf.Bytes()
		ext = "sql.gz"
	default:
		body = []byte(content)
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s.%s", name, ext))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func handleDBImport(w http.ResponseWriter, r *http.Request, dbName string) {
	if dbName != "" && !dbValidName(dbName) {
		fail(w, "数据库名不合法")
		return
	}
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		fail(w, "上传失败: "+err.Error())
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		fail(w, "请选择要导入的文件")
		return
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 256<<20))
	if err != nil {
		fail(w, err.Error())
		return
	}
	content := string(b)
	if len(content) > 2 && content[0] == 0x1f && content[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(b))
		if err == nil {
			dec, _ := io.ReadAll(zr)
			_ = zr.Close()
			content = string(dec)
		}
	}
	if err := dbImport(content, dbName); err != nil {
		fail(w, "导入失败: "+err.Error())
		return
	}
	ok(w, true)
}

func handleDBRemoteAdd(w http.ResponseWriter, r *http.Request, store *DBStore) {
	var payload RemoteDB
	if err := decodeJSONBody(r, &payload); err != nil {
		fail(w, "参数错误")
		return
	}
	if strings.TrimSpace(payload.Host) == "" || strings.TrimSpace(payload.User) == "" {
		fail(w, "请填写主机和用户名")
		return
	}
	if payload.Port <= 0 || payload.Port > 65535 {
		payload.Port = 3306
	}
	store.mu.Lock()
	payload.ID = time.Now().UnixMilli()
	store.state.Remote = append([]RemoteDB{payload}, store.state.Remote...)
	b, err := json.MarshalIndent(store.state, "", "  ")
	store.mu.Unlock()
	if err != nil {
		fail(w, err.Error())
		return
	}
	_ = os.WriteFile(store.path, b, 0644)
	ok(w, payload)
}

func handleDBRemoteDelete(w http.ResponseWriter, store *DBStore, id string) {
	store.mu.Lock()
	next := make([]RemoteDB, 0, len(store.state.Remote))
	for _, item := range store.state.Remote {
		if strconv.FormatInt(item.ID, 10) != id {
			next = append(next, item)
		}
	}
	store.state.Remote = next
	b, err := json.MarshalIndent(store.state, "", "  ")
	store.mu.Unlock()
	if err != nil {
		fail(w, err.Error())
		return
	}
	_ = os.WriteFile(store.path, b, 0644)
	ok(w, true)
}

type TuningParam struct {
	Name     string `json:"name"`
	Current  string `json:"current"`
	Suggested string `json:"suggested"`
}

func dbTuningParams() []TuningParam {
	rows, err := dbQuery("SHOW GLOBAL VARIABLES")
	vals := map[string]string{}
	if err == nil {
		for _, r := range rows {
			if len(r) >= 2 {
				vals[strings.ToLower(r[0])] = r[1]
			}
		}
	}
	mem := int64(1024 * 1024 * 1024)
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "MemTotal:") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					kb, _ := strconv.ParseInt(fields[1], 10, 64)
					mem = kb * 1024
				}
			}
		}
	}
	buf := mem / 2
	if buf > 2*1024*1024*1024 {
		buf = 2 * 1024 * 1024 * 1024
	}
	keys := []struct{ name, sug string }{
		{"innodb_buffer_pool_size", strconv.FormatInt(buf, 10)},
		{"max_connections", "200"},
		{"tmp_table_size", strconv.FormatInt(64*1024*1024, 10)},
		{"sort_buffer_size", strconv.FormatInt(2*1024*1024, 10)},
		{"wait_timeout", "600"},
		{"innodb_flush_log_at_trx_commit", "1"},
	}
	out := []TuningParam{}
	for _, k := range keys {
		if v, exists := vals[k.name]; exists {
			out = append(out, TuningParam{Name: k.name, Current: v, Suggested: k.sug})
		}
	}
	return out
}

func handleDBTuningApply(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Params map[string]string `json:"params"`
	}
	if err := decodeJSONBody(r, &payload); err != nil {
		fail(w, "参数错误")
		return
	}
	allowed := map[string]bool{}
	for _, p := range dbTuningParams() {
		allowed[p.Name] = true
	}
	for k, v := range payload.Params {
		if !allowed[strings.ToLower(k)] {
			continue
		}
		if !regexp.MustCompile(`^[0-9.]+$`).MatchString(v) {
			fail(w, "参数值不合法: "+k)
			return
		}
		if err := dbExec(fmt.Sprintf("SET GLOBAL %s = %s", dbQuoteIdent(k), v)); err != nil {
			fail(w, "应用失败: "+err.Error())
			return
		}
	}
	ok(w, map[string]interface{}{"message": "已应用建议参数（当前会话全局变量）"})
}

func handleRedis(w http.ResponseWriter, r *http.Request) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	method := r.Method
	installed, running, version := redisServiceStatus()
	redisArgs := func(args ...string) (string, error) {
		b, err := exec.Command("redis-cli", args...).CombinedOutput()
		return strings.TrimSpace(string(b)), err
	}
	switch {
	case p == "databases/redis/status" && method == http.MethodGet:
		ok(w, map[string]interface{}{"installed": installed, "running": running, "version": version})
	case p == "databases/redis/keys" && method == http.MethodGet:
		if !installed || !running {
			ok(w, map[string]interface{}{"items": []interface{}{}, "total": 0})
			return
		}
		dbIdx := r.URL.Query().Get("db")
		if dbIdx == "" {
			dbIdx = "0"
		}
		keys, err := redisArgs("-n", dbIdx, "--scan", "--pattern", "*")
		if err != nil {
			fail(w, "无法读取 Redis 键: "+err.Error())
			return
		}
		items := []map[string]interface{}{}
		for _, k := range strings.Split(keys, "\n") {
			if k == "" {
				continue
			}
			t, _ := redisArgs("-n", dbIdx, "TYPE", k)
			v, _ := redisArgs("-n", dbIdx, "GET", k)
			ttl, _ := redisArgs("-n", dbIdx, "TTL", k)
			items = append(items, map[string]interface{}{"key": k, "value": v, "type": t, "length": len(v), "ttl": ttl})
			if len(items) >= 5000 {
				break
			}
		}
		ok(w, map[string]interface{}{"items": items, "total": len(items)})
	case p == "databases/redis/keys" && method == http.MethodPost:
		var payload struct {
			DB    string `json:"db"`
			Key   string `json:"key"`
			Value string `json:"value"`
			TTL   int    `json:"ttl"`
		}
		if err := decodeJSONBody(r, &payload); err != nil || payload.Key == "" {
			fail(w, "请填写键")
			return
		}
		dbIdx := payload.DB
		if dbIdx == "" {
			dbIdx = "0"
		}
		args := []string{"-n", dbIdx, "SET", payload.Key, payload.Value}
		if payload.TTL > 0 {
			args = append(args, "EX", strconv.Itoa(payload.TTL))
		}
		if _, err := redisArgs(args...); err != nil {
			fail(w, "保存键失败")
			return
		}
		ok(w, true)
	case p == "databases/redis/keys" && method == http.MethodDelete:
		var payload struct {
			DB   string   `json:"db"`
			Keys []string `json:"keys"`
		}
		if err := decodeJSONBody(r, &payload); err != nil || len(payload.Keys) == 0 {
			fail(w, "请选择要删除的键")
			return
		}
		dbIdx := payload.DB
		if dbIdx == "" {
			dbIdx = "0"
		}
		args := append([]string{"-n", dbIdx, "DEL"}, payload.Keys...)
		_, _ = redisArgs(args...)
		ok(w, true)
	case p == "databases/redis/flush" && method == http.MethodPost:
		var payload struct {
			DB string `json:"db"`
		}
		_ = decodeJSONBody(r, &payload)
		if payload.DB == "" {
			fail(w, "请选择要清空的库")
			return
		}
		_, _ = redisArgs("-n", payload.DB, "FLUSHDB")
		ok(w, true)
	case p == "databases/redis/backups" && method == http.MethodGet:
		items := []map[string]interface{}{}
		entries, _ := os.ReadDir(filepath.Join(dbBackupDir, "redis"))
		for _, e := range entries {
			info, _ := e.Info()
			items = append(items, map[string]interface{}{"name": e.Name(), "size": info.Size(), "time": info.ModTime().Unix()})
		}
		ok(w, map[string]interface{}{"items": items})
	case p == "databases/redis/backups" && method == http.MethodPost:
		src := "/var/lib/redis/dump.rdb"
		if _, err := os.Stat(src); err != nil {
			fail(w, "未找到 dump.rdb")
			return
		}
		dir := filepath.Join(dbBackupDir, "redis")
		_ = os.MkdirAll(dir, 0755)
		name := fmt.Sprintf("redis-%d.rdb", time.Now().Unix())
		b, err := os.ReadFile(src)
		if err != nil {
			fail(w, err.Error())
			return
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0644); err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"name": name, "message": "备份已完成"})
	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}

func randomPassword(n int) string {
	const chars = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}
