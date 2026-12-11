// Student Tracker: a single-user study planner that runs on the student's own
// computer. One binary serves the UI to the local browser and keeps the data
// in a SQLite file.
package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"student-tracker/internal/store"
	"student-tracker/internal/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "address to listen on")
	dataDir := flag.String("data", "", "folder for the database (default: the per-user config folder)")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser on start")
	flag.Parse()
	if relaunchDetached() {
		return
	}

	dir := *dataDir
	if dir == "" {
		cfg, err := os.UserConfigDir()
		if err != nil {
			log.Fatalf("cannot find a folder for the data: %v", err)
		}
		dir = filepath.Join(cfg, "student-tracker")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatalf("cannot create data folder: %v", err)
	}
	// The Windows build has no console window, so keep a log file too. The
	// file comes first: a MultiWriter stops at the first writer that fails.
	if f, err := os.OpenFile(filepath.Join(dir, "tracker.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		defer f.Close()
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}

	url := "http://" + *addr
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		// Most likely the app is already running (double-clicked twice).
		// If so, just show it instead of failing.
		if alreadyRunning(url) {
			log.Printf("already running at %s", url)
			if !*noBrowser {
				openBrowser(url)
			}
			return
		}
		log.Fatalf("cannot listen on %s: %v", *addr, err)
	}

	st, err := store.Open(filepath.Join(dir, "tracker.db"))
	if err != nil {
		log.Fatalf("cannot open database: %v", err)
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	app, err := web.New(st, dir, stop)
	if err != nil {
		log.Fatalf("cannot start: %v", err)
	}
	srv := &http.Server{Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server stopped: %v", err)
			stop()
		}
	}()
	log.Printf("Student Tracker is running at %s (data in %s)", url, dir)
	if !*noBrowser {
		openBrowser(url)
	}

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	srv.Shutdown(shutdownCtx)
	log.Print("stopped")
}

func alreadyRunning(url string) bool {
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(url + "/healthz")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
	return string(body) == web.HealthBody
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("could not open the browser, go to %s yourself: %v", url, err)
		return
	}
	go cmd.Wait()
}
