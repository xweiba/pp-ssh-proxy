package api

import (
	"net/http"

	"ssh-proxy/internal/config"
	sshclient "ssh-proxy/internal/ssh"
	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
)

// ListServers returns all configured SSH servers.
func ListServers(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	c.JSON(http.StatusOK, cfg.Servers)
}

// GetServer returns a single server by ID.
func GetServer(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")

	s := config.GetServer(cfg, id)
	if s == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "server not found"})
		return
	}

	c.JSON(http.StatusOK, s)
}

// CreateServer adds a new SSH server config.
func CreateServer(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)

	var server models.Server
	if err := c.ShouldBindJSON(&server); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if server.Host == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "host is required"})
		return
	}

	config.AddServer(cfg, &server)
	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save config: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, &server)
}

// UpdateServer modifies an existing SSH server config.
func UpdateServer(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")

	var server models.Server
	if err := c.ShouldBindJSON(&server); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	server.ID = id
	if !config.UpdateServer(cfg, &server) {
		c.JSON(http.StatusNotFound, gin.H{"error": "server not found"})
		return
	}

	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save config: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, &server)
}

// DeleteServer removes an SSH server config.
func DeleteServer(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")

	if !config.DeleteServer(cfg, id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "server not found"})
		return
	}

	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save config: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// TestServer tests an SSH connection to a server.
func TestServer(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")

	s := config.GetServer(cfg, id)
	if s == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "server not found"})
		return
	}

	client, err := sshclient.NewClient(s)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"error":   err.Error(),
		})
		return
	}
	client.Close()

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "connected successfully",
	})
}
