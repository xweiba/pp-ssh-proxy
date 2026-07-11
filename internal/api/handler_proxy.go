package api

import (
	"net/http"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/manager"
	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
)

// handlerProxy groups proxy-related handlers with access to the manager.
type HandlerProxy struct {
	Manager *manager.ProxyManager
}

// ListProxies returns all configured proxy configs.
func (h *HandlerProxy) ListProxies(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	c.JSON(http.StatusOK, cfg.Proxies)
}

// GetProxy returns a single proxy config with current status.
func (h *HandlerProxy) GetProxy(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")

	p := config.GetProxy(cfg, id)
	if p == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "proxy not found"})
		return
	}

	status := h.Manager.Status(id)
	c.JSON(http.StatusOK, gin.H{
		"config": p,
		"status": status,
	})
}

// CreateProxy adds a new proxy config.
func (h *HandlerProxy) CreateProxy(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)

	var proxy models.ProxyConfig
	if err := c.ShouldBindJSON(&proxy); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(proxy.Hops) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one hop is required"})
		return
	}

	config.AddProxy(cfg, &proxy)
	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save config: " + err.Error()})
		return
	}

	status := h.Manager.Status(proxy.ID)
	c.JSON(http.StatusCreated, gin.H{
		"config": &proxy,
		"status": status,
	})
}

// UpdateProxy modifies an existing proxy config.
func (h *HandlerProxy) UpdateProxy(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")

	var proxy models.ProxyConfig
	if err := c.ShouldBindJSON(&proxy); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	proxy.ID = id
	if !config.UpdateProxy(cfg, &proxy) {
		c.JSON(http.StatusNotFound, gin.H{"error": "proxy not found"})
		return
	}

	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save config: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"config": &proxy,
		"status": h.Manager.Status(id),
	})
}

// DeleteProxy removes a proxy config.
func (h *HandlerProxy) DeleteProxy(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")

	// Stop first if running
	_ = h.Manager.Stop(id)

	if !config.DeleteProxy(cfg, id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "proxy not found"})
		return
	}

	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save config: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// StartProxy builds the SSH chain and starts the SOCKS5 server.
func (h *HandlerProxy) StartProxy(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")

	p := config.GetProxy(cfg, id)
	if p == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "proxy not found"})
		return
	}

	if err := h.Manager.Start(p, cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"ok":     true,
		"status": h.Manager.Status(id),
	})
}

// StopProxy shuts down the SOCKS5 server and closes the SSH chain.
func (h *HandlerProxy) StopProxy(c *gin.Context) {
	id := c.Param("id")

	if err := h.Manager.Stop(id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// GetProxyStatus returns the current running status of a proxy.
func (h *HandlerProxy) GetProxyStatus(c *gin.Context) {
	id := c.Param("id")
	c.JSON(http.StatusOK, h.Manager.Status(id))
}
