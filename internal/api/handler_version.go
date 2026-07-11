package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
)

var httpClient = &http.Client{Timeout: 8 * time.Second}

type githubRelease struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	HTMLURL string `json:"html_url"`
}

// HandleVersionCheck queries GitHub for the latest release.
func HandleVersionCheck(c *gin.Context) {
	req, _ := http.NewRequest("GET",
		"https://api.github.com/repos/xweiba/pp-ssh-proxy/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "pp-ssh-proxy")

	resp, err := httpClient.Do(req)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"error": "无法检查更新", "current": Version})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		c.JSON(http.StatusOK, gin.H{"error": "检查更新失败", "current": Version})
		return
	}

	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		c.JSON(http.StatusOK, gin.H{"error": "解析失败", "current": Version})
		return
	}

	latest := strings.TrimPrefix(release.TagName, "v")
	hasUpdate := latest != "" && latest != Version

	c.JSON(http.StatusOK, gin.H{
		"current":   Version,
		"latest":    latest,
		"hasUpdate": hasUpdate,
		"url":       release.HTMLURL,
	})
}

// HandleSetPort changes the web UI port (requires restart to take effect).
func HandleSetPort(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)

	var req struct {
		Port int `json:"port"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	if req.Port < 1 || req.Port > 65535 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "端口范围 1-65535"})
		return
	}

	cfg.WebPort = req.Port
	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true, "port": req.Port, "message": "端口已保存，重启服务后生效"})
}
