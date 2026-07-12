package api

import (
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
)

type SpeedTestResult struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Protocol  string `json:"protocol"`
	Reachable bool   `json:"reachable"`
	Latency   int64  `json:"latency"`
	Error     string `json:"error,omitempty"`
}

func HandleSpeedTest(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	s := config.GetServer(cfg, c.Param("id"))
	if s == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.JSON(http.StatusOK, speedTestOne(*s))
}

func HandleSpeedTestAll(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	servers := append([]models.Server(nil), cfg.Servers...)
	results := make([]SpeedTestResult, len(servers))
	sem := make(chan struct{}, 16)
	var wg sync.WaitGroup
	for i, s := range servers {
		i, s := i, s
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = speedTestOne(s)
		}()
	}
	wg.Wait()
	c.JSON(http.StatusOK, results)
}

func speedTestOne(s models.Server) SpeedTestResult {
	start := time.Now()
	addr := net.JoinHostPort(s.Host, fmt.Sprintf("%d", s.Port))
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	ms := time.Since(start).Milliseconds()
	res := SpeedTestResult{ID: s.ID, Name: s.Name, Protocol: s.Protocol, Latency: ms}
	if err != nil {
		res.Reachable = false
		res.Error = err.Error()
		return res
	}
	_ = conn.Close()
	res.Reachable = true
	return res
}
