package api

import (
	"net/http"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/logger"
	"ssh-proxy/internal/manager"
	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
)

type SmartHandler struct {
	Manager *manager.ProxyManager
}

// GetSmartStatus returns the smart proxy status.
func (h *SmartHandler) GetSmartStatus(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	sp := cfg.SmartProxy
	if sp.Port == 0 {
		sp.Port = 1080
	}
	if sp.Type == "" {
		sp.Type = "socks5"
	}
	status := h.Manager.Status("_smart_")
	c.JSON(http.StatusOK, gin.H{
		"enabled":           status.Running,
		"running":           status.Running,
		"configuredEnabled": sp.Enabled,
		"port":              sp.Port,
		"type":              sp.Type,
		"lanAccess":         sp.LanAccess,
	})
}

// StartSmartProxy starts the smart proxy.
func (h *SmartHandler) StartSmartProxy(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	if status := h.Manager.Status("_smart_"); status.Running {
		cfg.SmartProxy.Enabled = true
		if err := config.Save(cfg); err != nil {
			logger.App().Printf("[api] smart start save config failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "alreadyRunning": true})
		return
	}
	if cfg.SmartProxy.Port == 0 {
		cfg.SmartProxy.Port = 1080
	}
	if cfg.SmartProxy.Type == "" {
		cfg.SmartProxy.Type = "socks5"
	}

	// Create a proxy config for the smart proxy
	proxyCfg := &models.ProxyConfig{
		ID:        "_smart_",
		Name:      "Smart Proxy",
		Type:      models.ProxyType(cfg.SmartProxy.Type),
		LocalPort: cfg.SmartProxy.Port,
		LanAccess: cfg.SmartProxy.LanAccess,
		AuthUser:  cfg.SmartProxy.AuthUser,
		AuthPass:  cfg.SmartProxy.AuthPass,
		Hops:      []models.Hop{}, // Smart router uses all nodes
	}

	if err := h.Manager.Start(proxyCfg, cfg); err != nil {
		logger.App().Printf("[api] smart start failed port=%d type=%s error=%v", proxyCfg.LocalPort, proxyCfg.Type, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	cfg.SmartProxy.Enabled = true
	if err := config.Save(cfg); err != nil {
		logger.App().Printf("[api] smart start save config failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// StopSmartProxy stops the smart proxy.
func (h *SmartHandler) StopSmartProxy(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	if err := h.Manager.Stop("_smart_"); err != nil {
		if status := h.Manager.Status("_smart_"); status.Running {
			logger.App().Printf("[api] smart stop failed: %v", err)
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	cfg.SmartProxy.Enabled = false
	if err := config.Save(cfg); err != nil {
		logger.App().Printf("[api] smart stop save config failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
