package api

import (
	"fmt"
	"net"
	"net/http"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/logger"
	"ssh-proxy/internal/models"
	sshclient "ssh-proxy/internal/ssh"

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

// TestServer tests a connection to a node (any protocol).
func TestServer(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")

	s := config.GetServer(cfg, id)
	if s == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "server not found"})
		return
	}

	var err error
	switch s.Protocol {
	case "ssh":
		client, e := sshclient.NewClient(s)
		if e == nil {
			client.Close()
		}
		err = e
	case "ssh-chain":
		if len(s.ChainNodes) > 0 {
			chainServers := make([]*models.Server, 0, len(s.ChainNodes))
			for _, refID := range s.ChainNodes {
				ref := config.GetServer(cfg, refID)
				if ref != nil {
					chainServers = append(chainServers, ref)
				}
			}
			if len(chainServers) > 0 {
				chain, e := sshclient.BuildChain(chainServers)
				if e == nil {
					chain.Close()
				}
				err = e
			} else {
				err = fmt.Errorf("no valid SSH nodes in chain")
			}
		}
	default:
		// For non-SSH protocols, this endpoint checks only the node endpoint's TCP
		// reachability. Full protocol validation runs through the embedded per-node
		// engine in the proxy path and in the opt-in live smoke tool.
		addr := net.JoinHostPort(s.Host, fmt.Sprintf("%d", s.Port))
		logger.Proxy().Printf("[server-test] node=%s protocol=%s tcp_reachability_start endpoint=%s", s.ID, s.Protocol, addr)
		conn, e := net.DialTimeout("tcp", addr, 5*time.Second)
		if e == nil {
			conn.Close()
			logger.Proxy().Printf("[server-test] node=%s protocol=%s tcp_reachability_ok endpoint=%s", s.ID, s.Protocol, addr)
		} else {
			logger.Proxy().Printf("[server-test] node=%s protocol=%s tcp_reachability_failed endpoint=%s error=%v", s.ID, s.Protocol, addr, e)
		}
		err = e
	}

	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "error": err.Error(), "message": "节点 TCP 连通性测试失败；完整协议测试请查看代理运行日志或 smoke 工具"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "节点 TCP 连通性测试成功；非 SSH 协议会在实际代理请求中通过 embedded-singbox 完整握手"})
}

// RenameServer updates only the display name of a node, preserving protocol secrets and endpoint fields.
func RenameServer(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name required"})
		return
	}
	s := config.GetServer(cfg, id)
	if s == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "server not found"})
		return
	}
	s.Name = req.Name
	s.UpdatedAt = time.Now()
	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save config: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, s)
}
