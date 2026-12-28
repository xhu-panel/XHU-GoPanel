package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const sqliteDir = "/opt/panel-go/data/sqlite"

var dbEngineKeys = []string{"sqlserver", "mongodb", "pgsql", "sqlite"}
var dbEngineLabels = map[string]string{
	"mysql":     "MySQL",
	"sqlserver": "SQLServer",
	"mongodb":   "MongoDB",
	"redis":     "Redis",
	"pgsql":     "PgSQL",
	"sqlite":    "SQLite",
}
var dbEngineNotes = map[string]string{
	"sqlserver": "Microsoft SQL Server for Linux，需要 sqlcmd 命令行工具",
	"mongodb":   "MongoDB 社区版，需要 mongod 与 mongosh",
	"pgsql":     "PostgreSQL，本地通过 postgres 系统用户执行管理命令",
	"sqlite":    "本地文件型数据库，文件保存在 /opt/panel-go/data/sqlite",
}

type EngineStatus struct {
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Version   string `json:"version"`
	Label     string `json:"label"`
	Note      string `json:"note"`
}

func (s *DBStore) getEngineMeta(engine, name string) DBMeta {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.state.EngineMeta[engine]; ok {
		return m[name]
	}
	return DBMeta{}
}

func (s *DBStore) putEngineMeta(engine, name string, m DBMeta) error {
	s.mu.Lock()
	if s.state.EngineMeta == nil {
		s.state.EngineMeta = map[string]map[string]DBMeta{}
	}
	if s.state.EngineMeta[engine] == nil {
		s.state.EngineMeta[engine] = map[string]DBMeta{}
	}
	s.state.EngineMeta[engine][name] = m
	b, err := json.MarshalIndent(s.state, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0644)
}

func (s *DBStore) delEngineMeta(engine, name string) error {
	s.mu.Lock()
	if m, ok := s.state.EngineMeta[engine]; ok {
		delete(m, name)
	}
	b, err := json.MarshalIndent(s.state, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0644)
}

func (s *DBStore) getSQLServerSA() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.SQLServerSA
}

func (s *DBStore) setSQLServerSA(pw string) error {
	s.mu.Lock()
	s.state.SQLServerSA = pw
	b, err := json.MarshalIndent(s.state, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0600)
}

func systemctlActive(units ...string) bool {
	for _, u := range units {
		if u == "" {
			continue
		}
		out, _ := exec.Command("systemctl", "is-active", u).Output()
		if strings.TrimSpace(string(out)) == "active" {
			return true
		}
	}
	return false
}

func firstVersionLine(cmds ...[]string) string {
	for _, c := range cmds {
		if len(c) == 0 {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		out, err := exec.CommandContext(ctx, c[0], c[1:]...).CombinedOutput()
		cancel()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				return line
			}
		}
	}
	return ""
}

func engCmd(name string, args ...string) (string, error) {
	return engCmdStdin("", name, args...)
}

func engCmdStdin(stdin string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func sqlQuoteStr(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func pgQuoteIdent(s string) string {
	return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
}

func msQuoteIdent(s string) string {
	return "[" + strings.ReplaceAll(s, "]", "]]") + "]"
}

func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func mongoBin() string {
	if _, err := exec.LookPath("mongosh"); err == nil {
		return "mongosh"
	}
	return "mongo"
}

func mongoEval(js string) (string, error) {
	return engCmd(mongoBin(), "--quiet", "--eval", js)
}

func mongoJSON(raw string) string {
	if i := strings.IndexAny(raw, "[{"); i >= 0 {
		return raw[i:]
	}
	return ""
}

func pgsqlQueryDB(dbName, sql string) ([][]string, error) {
	out, err := engCmd("runuser", "-u", "postgres", "--", "psql", "-At", "-F", "\t", "-d", dbName, "-c", sql)
	if err != nil {
		return nil, err
	}
	return parseTabLines(out), nil
}

func pgsqlQuery(sql string) ([][]string, error) {
	return pgsqlQueryDB("", sql)
}

func pgsqlExec(sql string) error {
	_, err := pgsqlQuery(sql)
	return err
}

func sqlserverQuery(sa, sql string) ([][]string, error) {
	if sa == "" {
		return nil, fmt.Errorf("请先在 SQLServer 页签设置 SA 密码")
	}
	out, err := engCmd("sqlcmd", "-S", "localhost", "-U", "sa", "-P", sa, "-C", "-b", "-h", "-1", "-W", "-s", "\t", "-Q", sql)
	if err != nil {
		return nil, err
	}
	return parseTabLines(out), nil
}

func sqlserverExec(sa, sql string) error {
	_, err := sqlserverQuery(sa, sql)
	return err
}

func sqlitePath(name string) string {
	if !dbIdentRe.MatchString(name) {
		return ""
	}
	_ = os.MkdirAll(sqliteDir, 0755)
	return filepath.Join(sqliteDir, name+".db")
}

func sqliteQuery(path, sql string) ([][]string, error) {
	out, err := engCmd("sqlite3", "-separator", "\t", path, sql)
	if err != nil {
		return nil, err
	}
	return parseTabLines(out), nil
}

func sqliteExec(path, sql string) error {
	_, err := sqliteQuery(path, sql)
	return err
}

func parseTabLines(out string) [][]string {
	rows := [][]string{}
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.Trim(strings.ReplaceAll(line, "-", ""), " ") == "" {
			continue
		}
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}

func engineBackupDir(engine string) string {
	return filepath.Join(dbBackupDir, engine)
}

func engineTrashDir(engine string) string {
	return filepath.Join(dbTrashDir, engine)
}

func engineDBBackupDir(engine, name string) string {
	return filepath.Join(engineBackupDir(engine), name)
}

func engineBackupExt(engine string) string {
	switch engine {
	case "mongodb":
		return "archive"
	case "sqlserver":
		return "bak"
	default:
		return "sql"
	}
}

func allEngineStatus() map[string]EngineStatus {
	out := map[string]EngineStatus{}
	for _, e := range dbEngineKeys {
		out[e] = engineStatus(e)
	}
	return out
}

func engineStatus(engine string) EngineStatus {
	st := EngineStatus{Label: dbEngineLabels[engine], Note: dbEngineNotes[engine]}
	switch engine {
	case "sqlserver":
		_, errBin := os.Stat("/opt/mssql/bin/sqlservr")
		_, errCLI := exec.LookPath("sqlcmd")
		st.Installed = errBin == nil && errCLI == nil
		st.Running = systemctlActive("mssql-server")
		if st.Installed {
			for _, cmd := range [][]string{
				{"dpkg-query", "-f", "${Version}", "-W", "mssql-server"},
				{"rpm", "-q", "mssql-server", "--qf", "%{VERSION}"},
			} {
				if v := firstVersionLine(cmd); v != "" {
					st.Version = "SQL Server " + v
					break
				}
			}
		}
	case "mongodb":
		_, e1 := exec.LookPath("mongod")
		_, e2 := exec.LookPath("mongosh")
		_, e3 := exec.LookPath("mongo")
		st.Installed = e1 == nil || e2 == nil || e3 == nil
		st.Running = systemctlActive("mongod")
		ver := firstVersionLine([]string{"mongod", "--version"}, []string{"mongosh", "--version"})
		for _, line := range strings.Split(ver, "\n") {
			if strings.Contains(line, "db version") || strings.Contains(line, "MongoDB") {
				st.Version = strings.TrimSpace(line)
				break
			}
		}
		if st.Version == "" {
			st.Version = ver
		}
	case "pgsql":
		_, e1 := exec.LookPath("psql")
		_, e2 := exec.LookPath("postgres")
		st.Installed = e1 == nil || e2 == nil
		st.Running = systemctlActive("postgresql")
		st.Version = firstVersionLine([]string{"psql", "--version"})
	case "sqlite":
		_, e1 := exec.LookPath("sqlite3")
		st.Installed = e1 == nil
		st.Running = st.Installed
		st.Version = firstVersionLine([]string{"sqlite3", "--version"})
	}
	return st
}

func engineReady(engine string) (EngineStatus, bool) {
	st := engineStatus(engine)
	if !st.Installed {
		return st, false
	}
	if engine == "sqlite" || st.Running {
		return st, true
	}
	return st, false
}

func engineListBackups(engine, name string) []BackupFile {
	items := []BackupFile{}
	entries, err := os.ReadDir(engineDBBackupDir(engine, name))
	if err != nil {
		return items
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, _ := e.Info()
		typ := "全量"
		note := "全量备份"
		items = append(items, BackupFile{Name: e.Name(), Type: typ, Size: info.Size(), Time: info.ModTime().Unix(), Note: note})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Time > items[j].Time })
	return items
}

func engineCountBackups(engine, name string) int {
	entries, err := os.ReadDir(engineDBBackupDir(engine, name))
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			n++
		}
	}
	return n
}

func (s *DBStore) engineListItems(engine string) ([]DBItem, error) {
	items := []DBItem{}
	switch engine {
	case "pgsql":
		rows, err := pgsqlQuery("SELECT datname, pg_encoding_to_char(encoding), pg_database_size(datname) FROM pg_database WHERE datistemplate = false AND datname <> 'postgres'")
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if len(r) < 3 {
				continue
			}
			sz, _ := strconv.ParseFloat(r[2], 64)
			meta := s.getEngineMeta(engine, r[0])
			user := meta.User
			if user == "" {
				user = "postgres"
			}
			tables, _ := strconv.Atoi(firstCell(pgsqlQueryDB(r[0], "SELECT count(*) FROM pg_tables WHERE schemaname='public'")))
			items = append(items, DBItem{
				Name: r[0], User: user, Charset: r[1], SizeMB: sz / 1024 / 1024,
				Tables: tables, Remark: meta.Remark, Backups: engineCountBackups(engine, r[0]),
				Access: meta.Access, CreatedAt: meta.CreatedAt,
			})
		}
	case "mongodb":
		raw, err := mongoEval("JSON.stringify(db.adminCommand({listDatabases:1}).databases)")
		if err != nil {
			return nil, err
		}
		var dbs []struct {
			Name       string  `json:"name"`
			SizeOnDisk float64 `json:"sizeOnDisk"`
		}
		if err := json.Unmarshal([]byte(mongoJSON(raw)), &dbs); err != nil {
			return nil, fmt.Errorf("解析 MongoDB 数据库列表失败: %s", err.Error())
		}
		for _, d := range dbs {
			if d.Name == "admin" || d.Name == "local" || d.Name == "config" {
				continue
			}
			meta := s.getEngineMeta(engine, d.Name)
			user := meta.User
			if user == "" {
				user = "-"
			}
			items = append(items, DBItem{
				Name: d.Name, User: user, Charset: "BSON", SizeMB: d.SizeOnDisk / 1024 / 1024,
				Remark: meta.Remark, Backups: engineCountBackups(engine, d.Name),
				Access: meta.Access, CreatedAt: meta.CreatedAt,
			})
		}
	case "sqlserver":
		sa := s.getSQLServerSA()
		rows, err := sqlserverQuery(sa, "SET NOCOUNT ON; SELECT name, collation_name FROM sys.databases WHERE database_id > 4")
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if len(r) < 1 {
				continue
			}
			charset := ""
			if len(r) > 1 {
				charset = r[1]
			}
			meta := s.getEngineMeta(engine, r[0])
			user := meta.User
			if user == "" {
				user = "sa"
			}
			items = append(items, DBItem{
				Name: r[0], User: user, Charset: charset,
				Remark: meta.Remark, Backups: engineCountBackups(engine, r[0]),
				Access: meta.Access, CreatedAt: meta.CreatedAt,
			})
		}
	case "sqlite":
		if err := os.MkdirAll(sqliteDir, 0755); err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(sqliteDir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
				continue
			}
			name := strings.TrimSuffix(e.Name(), ".db")
			if !dbIdentRe.MatchString(name) {
				continue
			}
			path := filepath.Join(sqliteDir, e.Name())
			info, _ := e.Info()
			size := float64(0)
			if info != nil {
				size = float64(info.Size()) / 1024 / 1024
			}
			tables, _ := strconv.Atoi(firstCell(sqliteQuery(path, "SELECT count(*) FROM sqlite_master WHERE type='table'")))
			meta := s.getEngineMeta(engine, name)
			items = append(items, DBItem{
				Name: name, User: "本地文件", Charset: "UTF-8", SizeMB: size,
				Tables: tables, Remark: meta.Remark, Backups: engineCountBackups(engine, name),
				Access: "file", CreatedAt: meta.CreatedAt,
			})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, nil
}

func firstCell(rows [][]string, _ error) string {
	if len(rows) > 0 && len(rows[0]) > 0 {
		return rows[0][0]
	}
	return "0"
}

func (s *DBStore) engineCreate(engine, name, user, password, access, charset, remark string) error {
	if !dbValidName(name) || !dbValidName(user) {
		return fmt.Errorf("数据库名和用户名需为字母开头，只能包含字母、数字和下划线")
	}
	if len(password) < 8 || len(password) > 128 || strings.ContainsAny(password, "\r\n") {
		return fmt.Errorf("密码需为 8 到 128 位，且不能换行")
	}
	switch engine {
	case "pgsql":
		sqls := []string{
			fmt.Sprintf("CREATE DATABASE %s", pgQuoteIdent(name)),
			fmt.Sprintf("CREATE USER %s WITH PASSWORD %s", pgQuoteIdent(user), sqlQuoteStr(password)),
			fmt.Sprintf("GRANT ALL PRIVILEGES ON DATABASE %s TO %s", pgQuoteIdent(name), pgQuoteIdent(user)),
		}
		for _, q := range sqls {
			if err := pgsqlExec(q); err != nil {
				return err
			}
		}
	case "mongodb":
		js := fmt.Sprintf("db.getSiblingDB(%s).createCollection('_panel_init'); db.getSiblingDB(%s).createUser({user:%s,pwd:%s,roles:[{role:'readWrite',db:%s}]}); 'ok'",
			jsString(name), jsString(name), jsString(user), jsString(password), jsString(name))
		if _, err := mongoEval(js); err != nil {
			return err
		}
	case "sqlserver":
		sa := s.getSQLServerSA()
		sqls := []string{
			fmt.Sprintf("CREATE DATABASE %s", msQuoteIdent(name)),
			fmt.Sprintf("CREATE LOGIN %s WITH PASSWORD = %s", msQuoteIdent(user), sqlQuoteStr(password)),
			fmt.Sprintf("USE %s; CREATE USER %s FOR LOGIN %s; ALTER ROLE db_owner ADD MEMBER %s",
				msQuoteIdent(name), msQuoteIdent(user), msQuoteIdent(user), msQuoteIdent(user)),
		}
		for _, q := range sqls {
			if err := sqlserverExec(sa, q); err != nil {
				return err
			}
		}
	case "sqlite":
		path := sqlitePath(name)
		if path == "" {
			return fmt.Errorf("数据库名不合法")
		}
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("数据库已存在")
		}
		if err := sqliteExec(path, "VACUUM;"); err != nil {
			return err
		}
	}
	host := access
	if host == "" {
		host = "localhost"
	}
	if charset == "" {
		charset = "utf8mb4"
	}
	return s.putEngineMeta(engine, name, DBMeta{Remark: remark, User: user, Access: host, CreatedAt: time.Now().Unix()})
}

func (s *DBStore) engineDump(engine, name string) ([]byte, error) {
	switch engine {
	case "pgsql":
		out, err := engCmd("runuser", "-u", "postgres", "--", "pg_dump", "-d", name)
		return []byte(out), err
	case "mongodb":
		out, err := engCmd("mongodump", "--db", name, "--archive")
		return []byte(out), err
	case "sqlserver":
		path := filepath.Join(os.TempDir(), fmt.Sprintf("panel-mssql-%d.bak", time.Now().UnixNano()))
		sa := s.getSQLServerSA()
		q := fmt.Sprintf("BACKUP DATABASE %s TO DISK = %s WITH INIT", msQuoteIdent(name), sqlQuoteStr(path))
		if err := sqlserverExec(sa, q); err != nil {
			return nil, err
		}
		defer os.Remove(path)
		return os.ReadFile(path)
	case "sqlite":
		path := sqlitePath(name)
		if path == "" {
			return nil, fmt.Errorf("数据库名不合法")
		}
		out, err := engCmd("sqlite3", path, ".dump")
		return []byte(out), err
	}
	return nil, fmt.Errorf("不支持的数据库引擎")
}

func (s *DBStore) engineRestoreFile(engine, name, filePath string) error {
	switch engine {
	case "pgsql":
		_, err := engCmd("runuser", "-u", "postgres", "--", "psql", "-d", name, "-f", filePath)
		return err
	case "mongodb":
		_, err := engCmd("mongorestore", "--drop", "--db", name, "--archive="+filePath)
		return err
	case "sqlserver":
		sa := s.getSQLServerSA()
		q := fmt.Sprintf("USE master; ALTER DATABASE %s SET SINGLE_USER WITH ROLLBACK IMMEDIATE; RESTORE DATABASE %s FROM DISK = %s WITH REPLACE; ALTER DATABASE %s SET MULTI_USER",
			msQuoteIdent(name), msQuoteIdent(name), sqlQuoteStr(filePath), msQuoteIdent(name))
		return sqlserverExec(sa, q)
	case "sqlite":
		path := sqlitePath(name)
		if path == "" {
			return fmt.Errorf("数据库名不合法")
		}
		b, err := os.ReadFile(filePath)
		if err != nil {
			return err
		}
		return os.WriteFile(path, b, 0644)
	}
	return fmt.Errorf("不支持的数据库引擎")
}

func (s *DBStore) engineEnsureDB(engine, name string) error {
	switch engine {
	case "pgsql":
		return pgsqlExec(fmt.Sprintf("CREATE DATABASE %s", pgQuoteIdent(name)))
	case "mongodb":
		_, err := mongoEval(fmt.Sprintf("db.getSiblingDB(%s).createCollection('_panel_init'); 'ok'", jsString(name)))
		return err
	case "sqlserver":
		return sqlserverExec(s.getSQLServerSA(), fmt.Sprintf("CREATE DATABASE %s", msQuoteIdent(name)))
	case "sqlite":
		path := sqlitePath(name)
		if path == "" {
			return fmt.Errorf("数据库名不合法")
		}
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		return sqliteExec(path, "VACUUM;")
	}
	return fmt.Errorf("不支持的数据库引擎")
}

func (s *DBStore) engineDropDB(engine, name string) error {
	switch engine {
	case "pgsql":
		return pgsqlExec(fmt.Sprintf("DROP DATABASE IF EXISTS %s", pgQuoteIdent(name)))
	case "mongodb":
		_, err := mongoEval(fmt.Sprintf("db.getSiblingDB(%s).dropDatabase()", jsString(name)))
		return err
	case "sqlserver":
		sa := s.getSQLServerSA()
		return sqlserverExec(sa, fmt.Sprintf("USE master; ALTER DATABASE %s SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE IF EXISTS %s",
			msQuoteIdent(name), msQuoteIdent(name)))
	case "sqlite":
		path := sqlitePath(name)
		if path == "" {
			return fmt.Errorf("数据库名不合法")
		}
		return os.Remove(path)
	}
	return fmt.Errorf("不支持的数据库引擎")
}

func (s *DBStore) engineListTables(engine, name string) ([]map[string]interface{}, error) {
	out := []map[string]interface{}{}
	switch engine {
	case "pgsql":
		rows, err := pgsqlQuery(fmt.Sprintf("SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY tablename"))
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if len(r) > 0 {
				out = append(out, map[string]interface{}{"name": r[0], "kind": "table"})
			}
		}
	case "mongodb":
		raw, err := mongoEval(fmt.Sprintf("JSON.stringify(db.getSiblingDB(%s).getCollectionInfos())", jsString(name)))
		if err != nil {
			return nil, err
		}
		var cols []map[string]interface{}
		if err := json.Unmarshal([]byte(mongoJSON(raw)), &cols); err != nil {
			return nil, err
		}
		for _, c := range cols {
			out = append(out, map[string]interface{}{"name": c["name"], "kind": "collection"})
		}
	case "sqlserver":
		rows, err := sqlserverQuery(s.getSQLServerSA(), fmt.Sprintf("USE %s; SET NOCOUNT ON; SELECT name FROM sys.tables ORDER BY name", msQuoteIdent(name)))
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if len(r) > 0 {
				out = append(out, map[string]interface{}{"name": r[0], "kind": "table"})
			}
		}
	case "sqlite":
		path := sqlitePath(name)
		if path == "" {
			return nil, fmt.Errorf("数据库名不合法")
		}
		rows, err := sqliteQuery(path, "SELECT name FROM sqlite_master WHERE type='table' ORDER BY name")
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if len(r) > 0 {
				out = append(out, map[string]interface{}{"name": r[0], "kind": "table"})
			}
		}
	}
	return out, nil
}

func (s *DBStore) engineBackupOne(engine, name string) (string, error) {
	dump, err := s.engineDump(engine, name)
	if err != nil {
		return "", err
	}
	dir := engineDBBackupDir(engine, name)
	_ = os.MkdirAll(dir, 0755)
	fileName := fmt.Sprintf("%s-full-%d.%s", name, time.Now().Unix(), engineBackupExt(engine))
	if err := os.WriteFile(filepath.Join(dir, fileName), dump, 0644); err != nil {
		return "", err
	}
	return fileName, nil
}

func engineAllBackups(engine string) []map[string]interface{} {
	out := []map[string]interface{}{}
	dirs, err := os.ReadDir(engineBackupDir(engine))
	if err != nil {
		return out
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		for _, b := range engineListBackups(engine, d.Name()) {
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

func engineTrashList(engine string) []TrashItem {
	out := []TrashItem{}
	entries, err := os.ReadDir(engineTrashDir(engine))
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, _ := e.Info()
		out = append(out, TrashItem{Name: e.Name(), Size: info.Size(), Time: info.ModTime().Unix()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}

func handleDBEngines(w http.ResponseWriter, r *http.Request, store *DBStore) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	seg := strings.Split(p, "/")
	method := r.Method

	if p == "dbengines/status" && method == http.MethodGet {
		ok(w, allEngineStatus())
		return
	}
	if len(seg) < 3 || seg[0] != "dbengines" {
		fail(w, "接口不存在: "+method+" /api/"+p)
		return
	}
	engine := seg[1]
	if _, known := dbEngineLabels[engine]; !known || engine == "mysql" || engine == "redis" {
		fail(w, "不支持的数据库引擎")
		return
	}
	st, ready := engineReady(engine)
	rest := seg[2:]

	// SA 凭据接口不要求服务在线
	if engine == "sqlserver" && len(rest) == 1 && rest[0] == "credential" {
		if method == http.MethodGet {
			ok(w, map[string]interface{}{"hasPassword": store.getSQLServerSA() != ""})
			return
		}
		if method == http.MethodPost {
			var payload struct {
				Password string `json:"password"`
			}
			if err := decodeJSONBody(r, &payload); err != nil || payload.Password == "" {
				fail(w, "请填写 SA 密码")
				return
			}
			if !st.Installed {
				fail(w, "SQLServer 未安装")
				return
			}
			if _, err := sqlserverQuery(payload.Password, "SELECT 1"); err != nil {
				fail(w, "SA 密码验证失败: "+err.Error())
				return
			}
			if err := store.setSQLServerSA(payload.Password); err != nil {
				fail(w, err.Error())
			} else {
				ok(w, true)
			}
			return
		}
	}

	if !st.Installed {
		fail(w, st.Label+" 未安装，请先到软件商店安装")
		return
	}
	if !ready {
		fail(w, st.Label+" 服务未启动，请先启动服务")
		return
	}

	switch {
	// 回收站
	case len(rest) == 1 && rest[0] == "trash" && method == http.MethodGet:
		ok(w, map[string]interface{}{"items": engineTrashList(engine)})
	case len(rest) == 3 && rest[0] == "trash" && rest[2] == "restore" && method == http.MethodPost:
		file := filepath.Base(rest[1])
		src := filepath.Join(engineTrashDir(engine), file)
		name := strings.SplitN(file, "-", 2)[0]
		if !dbValidName(name) {
			fail(w, "数据库名不合法")
			return
		}
		if err := store.engineEnsureDB(engine, name); err != nil {
			fail(w, "重建数据库失败: "+err.Error())
			return
		}
		if err := store.engineRestoreFile(engine, name, src); err != nil {
			fail(w, "恢复失败: "+err.Error())
			return
		}
		_ = store.putEngineMeta(engine, name, DBMeta{User: name, Access: "localhost", CreatedAt: time.Now().Unix()})
		ok(w, true)
	case len(rest) == 2 && rest[0] == "trash" && method == http.MethodDelete:
		if err := os.Remove(filepath.Join(engineTrashDir(engine), filepath.Base(rest[1]))); err != nil {
			fail(w, err.Error())
		} else {
			ok(w, true)
		}

	// 全部备份 / 导入
	case len(rest) == 1 && rest[0] == "backups" && method == http.MethodGet:
		ok(w, map[string]interface{}{"items": engineAllBackups(engine)})
	case len(rest) == 1 && rest[0] == "backups" && method == http.MethodPost:
		items, err := store.engineListItems(engine)
		if err != nil {
			fail(w, err.Error())
			return
		}
		count := 0
		for _, it := range items {
			if _, err := store.engineBackupOne(engine, it.Name); err == nil {
				count++
			}
		}
		ok(w, map[string]interface{}{"count": count, "message": "全量备份已完成"})
	case len(rest) == 1 && rest[0] == "import" && method == http.MethodPost:
		handleEngineImport(w, r, store, engine)

	// 数据库集合
	case len(rest) == 1 && rest[0] == "databases" && method == http.MethodGet:
		items, err := store.engineListItems(engine)
		if err != nil {
			fail(w, err.Error())
			return
		}
		ok(w, map[string]interface{}{"items": items, "total": len(items)})
	case len(rest) == 1 && rest[0] == "databases" && method == http.MethodPost:
		var payload struct {
			Name     string `json:"name"`
			User     string `json:"user"`
			Password string `json:"password"`
			Access   string `json:"access"`
			Charset  string `json:"charset"`
			Remark   string `json:"remark"`
		}
		if err := decodeJSONBody(r, &payload); err != nil {
			fail(w, "参数错误")
			return
		}
		user := strings.TrimSpace(payload.User)
		if user == "" {
			user = strings.TrimSpace(payload.Name)
		}
		if err := store.engineCreate(engine, strings.TrimSpace(payload.Name), user, payload.Password, payload.Access, payload.Charset, payload.Remark); err != nil {
			fail(w, err.Error())
		} else {
			ok(w, true)
		}

	// 单库操作
	case len(rest) >= 2 && rest[0] == "databases":
		name := rest[1]
		if !dbValidName(name) {
			fail(w, "数据库名不合法")
			return
		}
		sub := rest[2:]
		switch {
		case len(sub) == 0 && method == http.MethodGet:
			items, _ := store.engineListItems(engine)
			for _, it := range items {
				if it.Name == name {
					ok(w, it)
					return
				}
			}
			fail(w, "数据库不存在")
		case len(sub) == 0 && method == http.MethodPut:
			var payload struct {
				Remark string `json:"remark"`
			}
			if err := decodeJSONBody(r, &payload); err != nil {
				fail(w, "参数错误")
				return
			}
			meta := store.getEngineMeta(engine, name)
			meta.Remark = payload.Remark
			_ = store.putEngineMeta(engine, name, meta)
			ok(w, meta)
		case len(sub) == 0 && method == http.MethodDelete:
			dump, err := store.engineDump(engine, name)
			if err == nil {
				_ = os.MkdirAll(engineTrashDir(engine), 0755)
				_ = os.WriteFile(filepath.Join(engineTrashDir(engine), fmt.Sprintf("%s-%d.%s", name, time.Now().Unix(), engineBackupExt(engine))), dump, 0644)
			}
			if err := store.engineDropDB(engine, name); err != nil {
				fail(w, err.Error())
				return
			}
			_ = store.delEngineMeta(engine, name)
			ok(w, true)
		case len(sub) == 1 && sub[0] == "tables" && method == http.MethodGet:
			items, err := store.engineListTables(engine, name)
			if err != nil {
				fail(w, err.Error())
			} else {
				ok(w, map[string]interface{}{"items": items, "total": len(items)})
			}
		case len(sub) == 1 && sub[0] == "export" && method == http.MethodGet:
			dump, err := store.engineDump(engine, name)
			if err != nil {
				fail(w, "导出失败: "+err.Error())
				return
			}
			sendEngineDownload(w, name, engine, dump)
		case len(sub) == 1 && sub[0] == "backups" && method == http.MethodGet:
			ok(w, map[string]interface{}{"items": engineListBackups(engine, name)})
		case len(sub) == 1 && sub[0] == "backups" && method == http.MethodPost:
			file, err := store.engineBackupOne(engine, name)
			if err != nil {
				fail(w, err.Error())
			} else {
				ok(w, map[string]interface{}{"file": file, "message": "全量备份已完成"})
			}
		case len(sub) == 2 && sub[0] == "backups" && method == http.MethodDelete:
			path := filepath.Join(engineDBBackupDir(engine, name), filepath.Base(sub[1]))
			if err := os.Remove(path); err != nil {
				fail(w, err.Error())
			} else {
				ok(w, true)
			}
		case len(sub) == 3 && sub[0] == "backups" && sub[2] == "restore" && method == http.MethodPost:
			path := filepath.Join(engineDBBackupDir(engine, name), filepath.Base(sub[1]))
			if err := store.engineEnsureDB(engine, name); err != nil {
				fail(w, err.Error())
				return
			}
			if err := store.engineRestoreFile(engine, name, path); err != nil {
				fail(w, "恢复失败: "+err.Error())
			} else {
				ok(w, true)
			}
		default:
			fail(w, "接口不存在: "+method+" /api/"+p)
		}
	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}

func sendEngineDownload(w http.ResponseWriter, name, engine string, data []byte) {
	ext := engineBackupExt(engine)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s-%s.%s", engine, name, ext))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func handleEngineImport(w http.ResponseWriter, r *http.Request, store *DBStore, engine string) {
	if err := r.ParseMultipartForm(256 << 20); err != nil {
		fail(w, "上传失败: "+err.Error())
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		fail(w, "请选择要导入的文件")
		return
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 512<<20))
	if err != nil {
		fail(w, err.Error())
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name != "" && !dbValidName(name) {
		fail(w, "数据库名不合法")
		return
	}
	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("panel-%s-import-%d.%s", engine, time.Now().UnixNano(), engineBackupExt(engine)))
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		fail(w, err.Error())
		return
	}
	defer os.Remove(tmp)

	if engine == "mongodb" || engine == "sqlserver" {
		if name == "" {
			fail(w, "请选择要导入的目标数据库")
			return
		}
		if err := store.engineEnsureDB(engine, name); err != nil {
			fail(w, err.Error())
			return
		}
		if err := store.engineRestoreFile(engine, name, tmp); err != nil {
			fail(w, "导入失败: "+err.Error())
			return
		}
		ok(w, true)
		return
	}
	// pgsql / sqlite 导入 SQL 文本
	if name != "" {
		if err := store.engineEnsureDB(engine, name); err != nil {
			fail(w, err.Error())
			return
		}
	}
	sql := string(b)
	switch engine {
	case "pgsql":
		_, err = engCmdStdin(sql, "runuser", "-u", "postgres", "--", "psql", "-v", "ON_ERROR_STOP=0")
	case "sqlite":
		path := sqlitePath(name)
		if path == "" {
			fail(w, "请选择要导入的目标数据库")
			return
		}
		_, err = engCmdStdin(sql, "sqlite3", path)
	}
	if err != nil {
		fail(w, "导入失败: "+err.Error())
	} else {
		ok(w, true)
	}
}
