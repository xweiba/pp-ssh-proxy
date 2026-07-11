package api

import (
	"fmt"
	"net"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
)

func HandleSpeedTest(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	s := config.GetServer(cfg, c.Param("id"))
	if s == nil { c.JSON(404, gin.H{"error":"not found"}); return }
	start := time.Now()
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", s.Host, s.Port), 3*time.Second)
	ms := time.Since(start).Milliseconds()
	if err != nil { c.JSON(200, gin.H{"reachable":false,"latency":ms,"error":err.Error()}); return }
	conn.Close()
	c.JSON(200, gin.H{"reachable":true,"latency":ms})
}
