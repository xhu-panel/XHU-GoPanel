package main

import (
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// startPanelEntryServer 由面板后端直接对外提供安全入口，无需依赖 Nginx：
//   /<entry>       -> 302 /<entry>/
//   /<entry>/api/  -> 反向代理到本机 127.0.0.1:8777（含 WebSocket Upgrade）
//   /<entry>/      -> 静态 UI 目录
//   其他路径        -> 404
func startPanelEntryServer(port, entry, uiDir string) {
	if _, err := startPanelEntryServerWithUpstream(port, entry, uiDir, "http://127.0.0.1:8777"); err != nil {
		log.Printf("panel entry: %v", err)
	}
}

func startPanelEntryServerWithUpstream(port, entry, uiDir, upstreamURL string) (net.Listener, error) {
	entry = strings.Trim(entry, "/")
	if port == "" || entry == "" {
		return nil, nil
	}
	prefix := "/" + entry

	upstream, err := url.Parse(upstreamURL)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "0.0.0.0:"+port)
	if err != nil {
		return nil, err
	}

	proxy := httputil.NewSingleHostReverseProxy(upstream)
	baseDirector := proxy.Director
	proxy.Director = func(r *http.Request) {
		r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		r.URL.RawPath = ""
		baseDirector(r)
	}

	mux := http.NewServeMux()
	mux.HandleFunc(prefix, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, prefix+"/", http.StatusFound)
	})
	mux.HandleFunc(prefix+"/api/", func(w http.ResponseWriter, r *http.Request) {
		proxy.ServeHTTP(w, r)
	})
	mux.Handle(prefix+"/", http.StripPrefix(prefix, http.FileServer(http.Dir(uiDir))))

	srv := &http.Server{Handler: mux}
	go func() {
		log.Printf("panel entry ready on http://%s%s/", ln.Addr().String(), prefix)
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("panel entry server error: %v", err)
		}
	}()
	return ln, nil
}
