package api

import (
	"log"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/gin-gonic/gin"
)

// HandleRestart gracefully restarts the server process.
func HandleRestart(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "服务正在重启..."})

	go func() {
		time.Sleep(500 * time.Millisecond)

		exe, err := os.Executable()
		if err != nil {
			log.Printf("[restart] cannot find executable: %v", err)
			return
		}

		log.Printf("[restart] starting new process: %s", exe)
		cmd := exec.Command(exe)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = os.Environ()

		if err := cmd.Start(); err != nil {
			log.Printf("[restart] failed to start new process: %v", err)
			return
		}

		log.Printf("[restart] new process started, pid=%d, exiting", cmd.Process.Pid)
		os.Exit(0)
	}()
}
