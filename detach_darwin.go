package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const detachedEnv = "STUDENT_TRACKER_DETACHED"

// relaunchDetached makes the Mac app behave when double-clicked. The app has
// no window of its own, so macOS would treat a long-running copy as "already
// open" and ignore later double-clicks, leaving no way to get the browser
// page back. Instead the copy macOS launched starts the real server as a
// separate background process and exits at once. Every double-click is then
// a fresh launch, which either starts the server or finds it running and
// reopens the browser. It reports whether the caller should exit.
//
// Only applies when running from inside a .app bundle; "go run" and the bare
// binary stay in the foreground.
func relaunchDetached() bool {
	if os.Getenv(detachedEnv) != "" {
		return false
	}
	exe, err := os.Executable()
	if err != nil || !strings.Contains(exe, ".app/Contents/MacOS/") {
		return false
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Env = append(os.Environ(), detachedEnv+"=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start() == nil
}
