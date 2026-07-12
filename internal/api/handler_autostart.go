package api

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"ssh-proxy/internal/config"

	"github.com/gin-gonic/gin"
)

// HandleGetAutoStart checks if system auto-start is currently enabled.
func HandleGetAutoStart(c *gin.Context) {
	enabled := isAutoStartEnabled()
	c.JSON(http.StatusOK, gin.H{"enabled": enabled, "platform": runtime.GOOS})
}

// HandleSetAutoStart enables or disables system auto-start.
func HandleSetAutoStart(c *gin.Context) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	binPath, err := os.Executable()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "cannot find binary path: " + err.Error()})
		return
	}
	binPath, _ = filepath.Abs(binPath)

	var setupErr error
	if req.Enabled {
		setupErr = enableAutoStart(binPath)
	} else {
		setupErr = disableAutoStart()
	}

	if setupErr != nil {
		log.Printf("[autostart] error: %v", setupErr)
		c.JSON(http.StatusInternalServerError, gin.H{"error": setupErr.Error()})
		return
	}

	enabled := isAutoStartEnabled()
	c.JSON(http.StatusOK, gin.H{"enabled": enabled})
}

func isAutoStartEnabled() bool {
	switch runtime.GOOS {
	case "darwin":
		plist := macPlistPath()
		_, err := os.Stat(plist)
		return err == nil
	case "linux":
		service := linuxServicePath()
		_, err := os.Stat(service)
		return err == nil
	case "windows":
		return isWindowsAutoStartEnabled()
	}
	return false
}

func enableAutoStart(binPath string) error {
	switch runtime.GOOS {
	case "darwin":
		return enableMacAutoStart(binPath)
	case "linux":
		return enableLinuxAutoStart(binPath)
	case "windows":
		return enableWindowsAutoStart(binPath)
	default:
		return fmt.Errorf("unsupported platform: %s", runtime.GOOS)
	}
}

func disableAutoStart() error {
	switch runtime.GOOS {
	case "darwin":
		return os.Remove(macPlistPath())
	case "linux":
		return os.Remove(linuxServicePath())
	case "windows":
		return disableWindowsAutoStart()
	default:
		return fmt.Errorf("unsupported platform: %s", runtime.GOOS)
	}
}

// --- macOS LaunchAgent ---

func macPlistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", "com.pp-proxy.manager.plist")
}

func enableMacAutoStart(binPath string) error {
	plist := macPlistPath()
	dir := filepath.Dir(plist)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.pp-proxy.manager</string>
    <key>Program</key>
    <string>%s</string>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <false/>
    <key>StandardOutPath</key>
    <string>%s</string>
    <key>StandardErrorPath</key>
    <string>%s</string>
</dict>
</plist>`, binPath, logPath("stdout"), logPath("stderr"))

	return os.WriteFile(plist, []byte(content), 0644)
}

// --- Linux systemd user service ---

func linuxServicePath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "systemd", "user", "pp-proxy.service")
}

func enableLinuxAutoStart(binPath string) error {
	svcPath := linuxServicePath()
	dir := filepath.Dir(svcPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	content := fmt.Sprintf(`[Unit]
Description=PP-Proxy Manager
After=network.target

[Service]
Type=simple
ExecStart=%s
Restart=on-failure
RestartSec=10
StandardOutput=file:%s
StandardError=file:%s

[Install]
WantedBy=default.target
`, binPath, logPath("stdout"), logPath("stderr"))

	if err := os.WriteFile(svcPath, []byte(content), 0644); err != nil {
		return err
	}

	// Enable the service
	cmd := exec.Command("systemctl", "--user", "enable", "pp-proxy.service")
	cmd.Run() // ignore error, might not be available
	cmd = exec.Command("systemctl", "--user", "start", "pp-proxy.service")
	cmd.Run()

	return nil
}

// --- Windows Registry ---

func isWindowsAutoStartEnabled() bool {
	// Check HKCU\Software\Microsoft\Windows\CurrentVersion\Run
	cmd := exec.Command("reg", "query",
		`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`,
		"/v", "PPSSHProxy")
	return cmd.Run() == nil
}

func enableWindowsAutoStart(binPath string) error {
	cmd := exec.Command("reg", "add",
		`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`,
		"/v", "PPSSHProxy",
		"/t", "REG_SZ",
		"/d", fmt.Sprintf(`"%s"`, binPath),
		"/f")
	return cmd.Run()
}

func disableWindowsAutoStart() error {
	cmd := exec.Command("reg", "delete",
		`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`,
		"/v", "PPSSHProxy",
		"/f")
	return cmd.Run()
}

// --- Helpers ---

func logPath(name string) string {
	path, err := config.FilePath(name + ".log")
	if err != nil {
		return name + ".log"
	}
	os.MkdirAll(filepath.Dir(path), 0700)
	return path
}
