package api

import (
	"fmt"
	"net"
	"net/http"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"
	"ssh-proxy/internal/router"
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
	case "ss":
		dlr := &router.SSDialer{Server: s.Host, Port: s.Port, Method: s.Method, Password: s.Password}
		conn, e := dlr.Dial("tcp", "127.0.0.1:1") // just test TCP reachability first
		if e == nil {
			conn.Close()
		}
		// If SS dial fails, just test TCP
		if e != nil {
			conn, e = net.DialTimeout("tcp4", fmt.Sprintf("%s:%d", s.Host, s.Port), 5*time.Second)
			if e == nil {
				conn.Close()
				err = nil
			} else {
				err = e
			}
		}
	case "trojan":
		dlr := &router.TrojanDialer{Server: s.Host, Port: s.Port, Password: s.Password}
		conn, e := dlr.Dial("tcp", "127.0.0.1:1")
		if e == nil {
			conn.Close()
		}
		if e != nil {
			conn, e = net.DialTimeout("tcp4", fmt.Sprintf("%s:%d", s.Host, s.Port), 5*time.Second)
			if e == nil {
				conn.Close()
				err = nil
			} else {
				err = e
			}
		}
	default:
		// TCP dial test for other protocols
		conn, e := net.DialTimeout("tcp4", fmt.Sprintf("%s:%d", s.Host, s.Port), 5*time.Second)
		if e == nil {
			conn.Close()
		}
		err = e
	}

	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "连接成功"})
}
