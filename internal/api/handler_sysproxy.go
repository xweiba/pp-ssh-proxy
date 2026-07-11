package api

import (
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"runtime"
	"strings"

	"github.com/gin-gonic/gin"
)

// HandleGetSysProxy checks if system proxy is currently enabled.
func HandleGetSysProxy(c *gin.Context) {
	enabled := isSysProxyEnabled()
	c.JSON(http.StatusOK, gin.H{"enabled": enabled, "platform": runtime.GOOS})
}

// HandleSetSysProxy enables or disables the system proxy.
func HandleSetSysProxy(c *gin.Context) {
	var req struct {
		Enabled bool   `json:"enabled"`
		Port    int    `json:"port"`
		Type    string `json:"type"` // socks5 | http
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		req.Enabled = true
	}
	if req.Port == 0 {
		req.Port = 1080
	}
	if req.Type == "" {
		req.Type = "socks5"
	}

	var err error
	if req.Enabled {
		err = enableSysProxy(req.Port, req.Type)
	} else {
		err = disableSysProxy()
	}

	if err != nil {
		log.Printf("[sysproxy] error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"enabled": req.Enabled})
}

func isSysProxyEnabled() bool {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("networksetup", "-getsocksfirewallproxy", "Wi-Fi").Output()
		if err != nil {
			return false
		}
		return strings.Contains(string(out), "Enabled: Yes")
	case "windows":
		// Check registry
		out, err := exec.Command("reg", "query",
			`HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
			"/v", "ProxyEnable").Output()
		if err != nil {
			return false
		}
		return strings.Contains(string(out), "0x1")
	case "linux":
		out, _ := exec.Command("gsettings", "get", "org.gnome.system.proxy", "mode").Output()
		return strings.Contains(string(out), "manual")
	}
	return false
}

func enableSysProxy(port int, proxyType string) error {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	_ = addr
	switch runtime.GOOS {
	case "darwin":
		services := []string{"Wi-Fi", "Ethernet", "USB 10/100/1000 LAN"}
		for _, svc := range services {
			if proxyType == "socks5" {
				exec.Command("networksetup", "-setsocksfirewallproxy", svc, "127.0.0.1", fmt.Sprintf("%d", port)).Run()
				exec.Command("networksetup", "-setsocksfirewallproxystate", svc, "on").Run()
			} else {
				exec.Command("networksetup", "-setwebproxy", svc, "127.0.0.1", fmt.Sprintf("%d", port)).Run()
				exec.Command("networksetup", "-setwebproxystate", svc, "on").Run()
				exec.Command("networksetup", "-setsecurewebproxy", svc, "127.0.0.1", fmt.Sprintf("%d", port)).Run()
				exec.Command("networksetup", "-setsecurewebproxystate", svc, "on").Run()
			}
		}
		return nil
	case "windows":
		// Set registry
		exec.Command("reg", "add",
			`HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
			"/v", "ProxyEnable", "/t", "REG_DWORD", "/d", "1", "/f").Run()
		exec.Command("reg", "add",
			`HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
			"/v", "ProxyServer", "/t", "REG_SZ",
			"/d", fmt.Sprintf("socks=127.0.0.1:%d", port), "/f").Run()
		return nil
	case "linux":
		exec.Command("gsettings", "set", "org.gnome.system.proxy", "mode", "manual").Run()
		if proxyType == "socks5" {
			exec.Command("gsettings", "set", "org.gnome.system.proxy.socks", "host", "127.0.0.1").Run()
			exec.Command("gsettings", "set", "org.gnome.system.proxy.socks", "port", fmt.Sprintf("%d", port)).Run()
		} else {
			exec.Command("gsettings", "set", "org.gnome.system.proxy.http", "host", "127.0.0.1").Run()
			exec.Command("gsettings", "set", "org.gnome.system.proxy.http", "port", fmt.Sprintf("%d", port)).Run()
		}
		return nil
	}
	return fmt.Errorf("unsupported platform: %s", runtime.GOOS)
}

func disableSysProxy() error {
	switch runtime.GOOS {
	case "darwin":
		services := []string{"Wi-Fi", "Ethernet", "USB 10/100/1000 LAN"}
		for _, svc := range services {
			exec.Command("networksetup", "-setsocksfirewallproxystate", svc, "off").Run()
			exec.Command("networksetup", "-setwebproxystate", svc, "off").Run()
			exec.Command("networksetup", "-setsecurewebproxystate", svc, "off").Run()
		}
	case "windows":
		exec.Command("reg", "add",
			`HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
			"/v", "ProxyEnable", "/t", "REG_DWORD", "/d", "0", "/f").Run()
	case "linux":
		exec.Command("gsettings", "set", "org.gnome.system.proxy", "mode", "none").Run()
	}
	return nil
}
