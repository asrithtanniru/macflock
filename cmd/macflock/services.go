package main

import (
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/asrithtanniru/macflock/internal/config"
)

// The worker and the pool server run as launchd agents, so they start at
// login and keep running whether or not the menu bar app is open.
const (
	workerLabel = "com.macflock.executor"
	serverLabel = "com.macflock.server"
)

const agentPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key><array>%s</array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>ProcessType</key><string>Background</string>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
  <key>EnvironmentVariables</key><dict><key>PATH</key><string>/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin:/usr/local/bin</string></dict>
</dict></plist>
`

func agentPath(label string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist")
}

func launchDomain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

// installAgent (re)starts this binary with args as a login item.
func installAgent(label, logName string, args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	var argv strings.Builder
	for _, a := range append([]string{exe}, args...) {
		argv.WriteString("<string>" + html.EscapeString(a) + "</string>")
	}
	os.MkdirAll(config.LogDir(), 0o755)
	logf := filepath.Join(config.LogDir(), logName)
	p := agentPath(label)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(fmt.Sprintf(agentPlist, label, argv.String(), logf, logf)), 0o644); err != nil {
		return err
	}
	exec.Command("launchctl", "bootout", launchDomain(), p).Run() // fine if it wasn't loaded
	if out, err := exec.Command("launchctl", "bootstrap", launchDomain(), p).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// removeAgent stops a login item and deletes it. It is fine if it wasn't installed.
func removeAgent(label string) bool {
	p := agentPath(label)
	if _, err := os.Stat(p); err != nil {
		return false
	}
	exec.Command("launchctl", "bootout", launchDomain(), p).Run()
	os.Remove(p)
	return true
}

// hostedPool returns the pool server running on this Mac, if there is one.
func hostedPool() (config.LocalServer, bool) {
	ls, ok := config.LoadLocalServer()
	if !ok || ls.PID <= 0 {
		return ls, false
	}
	if err := syscall.Kill(ls.PID, 0); err != nil && !errors.Is(err, syscall.EPERM) {
		return ls, false
	}
	return ls, true
}

// cmdLeave stops this Mac's worker and forgets the pool. This Mac's own
// settings are kept for the next pool it joins.
func cmdLeave(args []string) error {
	removed := removeAgent(workerLabel)
	cfg, err := config.Load()
	if err != nil && !removed {
		fmt.Println("  this Mac isn't in a pool")
		return nil
	}
	if cfg.Gate != nil {
		cfg.Server, cfg.Token = "", "" // keep only this Mac's own settings
		config.Save(cfg)
	} else {
		os.Remove(filepath.Join(config.Dir(), "config.json"))
	}
	os.Remove(filepath.Join(config.Dir(), "state.json"))
	fmt.Printf("  %s left the pool · the worker is stopped\n", green("✓"))
	return nil
}
