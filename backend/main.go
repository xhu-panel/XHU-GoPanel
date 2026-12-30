package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type apiResponse struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data"`
}

func writeJSON(w http.ResponseWriter, code int, msg string, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(apiResponse{Code: code, Msg: msg, Data: data})
}
func ok(w http.ResponseWriter, data interface{}) { writeJSON(w, 0, "ok", data) }
func fail(w http.ResponseWriter, msg string)     { writeJSON(w, 1, msg, nil) }

func newToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--ssh-askpass" {
		fmt.Print(os.Getenv("PANEL_SSH_ASKPASS"))
		return
	}
	_ = os.MkdirAll("/opt/panel-go/data", 0755)
	loadAuthConfig()
	log.Printf("auth: require=%v, %s", authEnabled(), authStatusLine())
	if lf, err := os.OpenFile(panelLogRunFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644); err == nil {
		log.SetOutput(io.MultiWriter(os.Stderr, lf))
	}

	logs, err := NewOpLogStore(panelLogDataFile, panelLogPolicyFile)
	if err != nil {
		log.Fatalf("init op log store: %v", err)
	}

	col := NewCollector()
	col.Start()
	hub := NewHub(col)
	go hub.Run()

	store, err := NewSiteStore("/opt/panel-go/data/sites.json")
	if err != nil {
		log.Fatalf("init site store: %v", err)
	}
	if err := store.SyncAllNginx(); err != nil {
		log.Printf("sync nginx on startup: %v", err)
	}
	apps, err := NewAppStore("/opt/panel-go/data/apps_tasks.json")
	if err != nil {
		log.Fatalf("init app store: %v", err)
	}
	dbs, err := NewDBStore("/opt/panel-go/data/db_meta.json")
	if err != nil {
		log.Fatalf("init db store: %v", err)
	}
	certs, err := newCertStore()
	if err != nil {
		log.Fatalf("init cert store: %v", err)
	}
	termHosts, err := newTerminalHostStore()
	if err != nil {
		log.Fatalf("init terminal hosts: %v", err)
	}
	termRecords, err := newTerminalRecordStore()
	if err != nil {
		log.Fatalf("init terminal records: %v", err)
	}
	crons, err := NewCronScheduler(cronJobsFile, cronRunsFile, store)
	if err != nil {
		log.Fatalf("init cron scheduler: %v", err)
	}
	crons.Start()
	startAutoBackup()
	fw := newFirewallManager()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if authEnabled() {
			path := r.URL.Path
			public := path == "/api/health" || path == "/api/login" || path == "/api/logout" || path == "/api/auth/status"
			if !public {
				if _, ok := authCheckRequest(r); !ok {
					writeJSON(w, 401, "未登录或会话已失效", nil)
					return
				}
			}
		}
		dispatch(w, r, col, hub, store, apps, dbs, certs, logs, termHosts, termRecords, crons, fw)
	})

	addr := "127.0.0.1:8777"
	log.Printf("panel-go ready on %s", addr)
	// 随机端口与安全入口由面板后端直接对外提供，无需依赖 Nginx
	startPanelEntryServer(os.Getenv("PANEL_PORT"), os.Getenv("PANEL_ENTRY"), "/opt/panel-go/ui")
	log.Fatal(http.ListenAndServe(addr, mux))
}

func dispatch(w http.ResponseWriter, r *http.Request, col *Collector, hub *Hub, store *SiteStore, apps *AppStore, dbs *DBStore, certs *CertStore, logs *OpLogStore, termHosts *terminalHostStore, termRecords *terminalRecordStore, crons *CronScheduler, fw *firewallManager) {
	p := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api"), "/")
	seg := strings.Split(p, "/")
	method := r.Method

	if p != "system/live" {
		rec := &statusRecorder{ResponseWriter: w}
		defer func() {
			logs.Record(r, rec.status, rec.body.Bytes())
		}()
		w = rec
	}

	switch {
	case strings.HasPrefix(p, "logs"):
		handleLogs(w, r, logs)
	case strings.HasPrefix(p, "terminal"):
		handleTerminal(w, r, termHosts, termRecords)
	case strings.HasPrefix(p, "ssl/") || (len(seg) == 4 && seg[0] == "sites" && seg[2] == "ssl"):
		handleSiteSSL(w, r, store, certs)
	case p == "health":
		ok(w, map[string]interface{}{"status": "up", "time": time.Now().UnixMilli()})
	case p == "login" || p == "logout" || p == "auth/status":
		handleAuth(w, r, p)
	case p == "system/live":
		hub.ServeWS(w, r)
	case p == "overview/metrics" && method == http.MethodGet:
		ok(w, col.Metrics())
	case p == "overview/detail" && method == http.MethodGet:
		ok(w, col.Detail())
	case p == "overview/history" && method == http.MethodGet:
		ok(w, col.History(r.URL.Query().Get("range")))
	case p == "overview/devices" && method == http.MethodGet:
		ok(w, col.Devices())
	case p == "overview/series" && method == http.MethodGet:
		q := r.URL.Query()
		ok(w, col.Series(q.Get("metric"), q.Get("range"), q.Get("device"), q.Get("step")))
	case strings.HasPrefix(p, "cron"):
		crons.Handle(w, r)
	case p == "sites/status" && method == http.MethodGet:
		ok(w, store.Status())
	case p == "sites" && method == http.MethodGet:
		q := r.URL.Query()
		ok(w, store.List(q.Get("q"), q.Get("status"), q.Get("runtime")))
	case p == "sites" && method == http.MethodPost:
		handleSiteCreate(w, r, store)
	case p == "sites/webserver" && method == http.MethodGet:
		handleWebServer(w, r)
	case p == "sites/dir-browser" && method == http.MethodGet:
		handleSiteDirBrowser(w, r, store)
	case p == "sites/batch" && method == http.MethodPost:
		handleSiteBatch(w, r, store)
	case p == "sites/batch-create" && method == http.MethodPost:
		handleSiteBatchCreate(w, r, store)
	case p == "sites/globals":
		handleSiteGlobals(w, r, store)
	case p == "sites/runtimes" || strings.HasPrefix(p, "sites/runtimes/"):
		handleSiteRuntimes(w, r)
	case p == "sites/containers" && method == http.MethodGet:
		handleSiteContainers(w, r)
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "cert" && method == http.MethodPost:
		handleSiteCert(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "settings" && method == http.MethodGet:
		handleSiteSettings(w, r, store, certs, seg[1])
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "composer" && method == http.MethodPost:
		handleSiteComposer(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "project-action" && method == http.MethodPost:
		handleSiteProjectAction(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "project-deps" && method == http.MethodPost:
		handleSiteProjectDeps(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "php-version" && method == http.MethodPost:
		handleSitePHPVersion(w, r, store, seg[1])
	case len(seg) == 2 && seg[0] == "sites" && method == http.MethodGet:
		if s, found := store.Get(seg[1]); found {
			ok(w, s)
		} else {
			fail(w, "站点不存在")
		}
	case len(seg) == 2 && seg[0] == "sites" && method == http.MethodPut:
		handleSiteUpdate(w, r, store, seg[1])
	case len(seg) == 2 && seg[0] == "sites" && method == http.MethodDelete:
		if err := store.Delete(seg[1]); err != nil {
			fail(w, err.Error())
		} else {
			ok(w, true)
		}
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "toggle" && method == http.MethodPost:
		handleSiteToggle(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "config" && method == http.MethodGet:
		cfg, err := store.GetConfig(seg[1])
		if err != nil {
			fail(w, err.Error())
		} else {
			ok(w, cfg)
		}
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "config" && method == http.MethodPut:
		cfg, err := store.SaveConfig(w, r, seg[1])
		if err != nil {
			fail(w, err.Error())
		} else {
			ok(w, cfg)
		}
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "nginx":
		handleSiteNginx(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "restart" && method == http.MethodPost:
		handleSiteRestart(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "logs" && method == http.MethodGet:
		handleSiteLogs(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "backups":
		handleSiteBackups(w, r, store, seg[1])
	case len(seg) == 3 && seg[0] == "sites" && seg[2] == "restore" && method == http.MethodPost:
		handleSiteRestore(w, r, store, seg[1])
	case strings.HasPrefix(p, "dbengines"):
		handleDBEngines(w, r, dbs)
	case strings.HasPrefix(p, "files"):
		handleFiles(w, r)
	case strings.HasPrefix(p, "databases"):
		handleDatabases(w, r, dbs)
	case strings.HasPrefix(p, "apps/"):
		handleApps(w, r, apps)
	case strings.HasPrefix(p, "firewall"):
		fw.handle(w, r)
	case strings.HasPrefix(p, "security"):
		handleSecurity(w, r, fw)
	case strings.HasPrefix(p, "settings"):
		handleSettings(w, r)
	case p == "docker/terminal" && method == http.MethodGet:
		serveDockerTerminalWS(w, r)
	case strings.HasPrefix(p, "docker"):
		handleDocker(w, r, apps, fw)
	default:
		fail(w, "接口不存在: "+method+" /api/"+p)
	}
}
