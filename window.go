package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

//go:embed window.html
var page []byte

//go:embed logo.svg
var logo []byte

//go:embed fonts/*.woff2
var fonts embed.FS

const (
	windowPort  = 8462
	windowTitle = "High Charity Packet Collection Agent" // also in window.html
)

// handler serves the window to this computer only; another website cannot read it or press its buttons.
func handler(a *agent, addr string, quit func()) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /logo.svg", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write(logo)
	})
	mux.Handle("GET /fonts/", http.FileServerFS(fonts))
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(a.snapshot())
	})
	mux.HandleFunc("POST /key", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(io.LimitReader(r.Body, 200))
		if err != nil || !a.enter(string(b)) {
			http.Error(w, "That doesn't look like a High Charity code or key.", http.StatusBadRequest)
		}
	})
	mux.HandleFunc("POST /pause", func(http.ResponseWriter, *http.Request) { a.pause(true) })
	mux.HandleFunc("POST /resume", func(http.ResponseWriter, *http.Request) { a.pause(false) })
	mux.HandleFunc("POST /quit", func(http.ResponseWriter, *http.Request) { time.AfterFunc(200*time.Millisecond, quit) })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; font-src 'self'; connect-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'")
		if r.Host != addr || (r.Method != http.MethodGet && r.Header.Get("Origin") != "http://"+addr) {
			http.Error(w, "not allowed", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// listen takes the window's usual address, or finds the agent already running there.
func listen() (l net.Listener, running bool, err error) {
	addr := fmt.Sprintf("127.0.0.1:%d", windowPort)
	if l, err = net.Listen("tcp", addr); err == nil {
		return l, false, nil
	}
	client := http.Client{Timeout: 2 * time.Second}
	if res, e := client.Get("http://" + addr + "/state"); e == nil {
		defer res.Body.Close()
		var s State
		if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&s) == nil && s.Agent == "high-charity-agent" {
			return nil, true, nil
		}
	}
	l, err = net.Listen("tcp", "127.0.0.1:0")
	return l, false, err
}

func serve(ctx context.Context, l net.Listener, h http.Handler) {
	s := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = s.Close()
	}()
	if err := s.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, err)
	}
}

// openWindow shows the page as a small window where Edge is present, otherwise in the browser.
func openWindow(url string) {
	if focusWindow() {
		return
	}
	if runtime.GOOS == "windows" {
		for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
			edge := filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe")
			if _, err := os.Stat(edge); base != "" && err == nil && exec.Command(edge, "--app="+url, "--window-size=460,720").Start() == nil {
				return
			}
		}
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		return
	}
	if os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		_ = exec.Command("xdg-open", url).Start()
	}
}
