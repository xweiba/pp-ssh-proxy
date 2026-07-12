package api

import (
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"ssh-proxy/internal/config"

	"github.com/gin-gonic/gin"
)

// HandleResetConfig deletes all config files and restarts the service.
func HandleResetConfig(c *gin.Context) {
	dir, err := config.Dir()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	files := []string{"config.json", "password", "subscriptions.json", "routes.json"}
	var removed []string
	for _, f := range files {
		p := filepath.Join(dir, f)
		if err := os.Remove(p); err == nil {
			removed = append(removed, f)
		}
	}

	log.Printf("[reset] removed: %v", removed)

	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "配置已清除，正在重启..."})

	// Restart after response
	go func() {
		time.Sleep(500 * time.Millisecond)
		exe, err := os.Executable()
		if err != nil {
			return
		}
		cmd := exec.Command(exe)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = os.Environ()
		cmd.Start()
		os.Exit(0)
	}()
}
