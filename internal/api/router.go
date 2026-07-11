package api

import (
	"io/fs"
	"net/http"
	"strings"

	"ssh-proxy/internal/manager"
	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
)

// Version is set by main at startup.
var Version = "1.0.0"

// NewRouter creates and configures the Gin router.
func NewRouter(pm *manager.ProxyManager, cfg *models.ConfigFile) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(CORSMiddleware())
	r.Use(LoggerMiddleware())

	// Inject config into context (before auth so login can access it)
	r.Use(func(c *gin.Context) {
		c.Set("config", cfg)
		c.Next()
	})

	// Public endpoints (no auth required)
	r.GET("/api/version", func(c *gin.Context) {
		cfg := c.MustGet("config").(*models.ConfigFile)
		sid := ""
		if len(cfg.JWTSecret) >= 16 {
			sid = cfg.JWTSecret[:16]
		}
		c.JSON(200, gin.H{
			"version":   Version,
			"name":      "PP-Proxy",
			"serviceId": sid,
			"webPort":   cfg.WebPort,
		})
	})
	r.GET("/api/version/latest", HandleVersionCheck)
	r.POST("/api/auth/login", HandleLogin)
	r.GET("/api/auth/check", HandleCheckAuth)
	r.POST("/api/auth/change-password", HandleChangePassword)
	r.POST("/api/auth/toggle", HandleToggleAuth)
	r.GET("/api/auth/status", HandleGetAuthStatus)
	r.GET("/api/browser/status", HandleGetBrowser)
	r.POST("/api/browser/toggle", HandleToggleBrowser)

	// Subscription management
	r.POST("/api/subscription/import", HandleSubscriptionImport)
	r.GET("/api/subscriptions", HandleListSubs)
	r.DELETE("/api/subscriptions/:id", HandleDeleteSub)
	r.POST("/api/subscriptions/:id/refresh", HandleRefreshSub)

	// System endpoints (export/import have their own password)
	r.GET("/api/system/export", HandleExport)
	r.POST("/api/system/import", HandleImport)
	// Protected system endpoints
	r.GET("/api/system/autostart", HandleGetAutoStart)
	r.POST("/api/system/autostart", HandleSetAutoStart)
	r.POST("/api/system/restart", HandleRestart)
	r.POST("/api/system/port", HandleSetPort)
	r.POST("/api/system/reset", HandleResetConfig)

	// System proxy
	r.GET("/api/sysproxy/status", HandleGetSysProxy)
	r.POST("/api/sysproxy/toggle", HandleSetSysProxy)

	// Smart proxy
	smart := &SmartHandler{Manager: pm}
	r.GET("/api/smart/status", smart.GetSmartStatus)
	r.POST("/api/smart/start", smart.StartSmartProxy)
	r.POST("/api/smart/stop", smart.StopSmartProxy)

	// Route overrides & connections
	r.GET("/api/routes/overrides", HandleGetOverrides)
	r.POST("/api/routes/overrides", HandleSetOverride)
	r.DELETE("/api/routes/overrides", HandleDeleteOverride)
	r.GET("/api/connections", HandleGetConnections)
	r.GET("/api/connections/:id", HandleGetConnection)
	r.GET("/api/speed/:id", HandleSpeedTest)

	// Apply auth middleware to all protected routes
	protected := r.Group("/api")
	protected.Use(AuthMiddleware())
	{
		// Server CRUD
		protected.GET("/servers", ListServers)
		protected.GET("/servers/:id", GetServer)
		protected.POST("/servers", CreateServer)
		protected.PUT("/servers/:id", UpdateServer)
		protected.DELETE("/servers/:id", DeleteServer)
		protected.POST("/servers/:id/test", TestServer)
	}

	// Proxy routes (need manager reference)
	ph := &HandlerProxy{Manager: pm}
	{
		protected.GET("/proxies", ph.ListProxies)
		protected.GET("/proxies/:id", ph.GetProxy)
		protected.POST("/proxies", ph.CreateProxy)
		protected.PUT("/proxies/:id", ph.UpdateProxy)
		protected.DELETE("/proxies/:id", ph.DeleteProxy)
		protected.POST("/proxies/:id/start", ph.StartProxy)
		protected.POST("/proxies/:id/stop", ph.StopProxy)
		protected.GET("/proxies/:id/status", ph.GetProxyStatus)
	}

	// WebSocket (auth via query param in AuthMiddleware)
	ws := &WSHandler{Manager: pm}
	r.GET("/ws", AuthMiddleware(), ws.HandleWS)

	return r
}

// ServeFrontend serves static files from the given filesystem.
func ServeFrontend(r *gin.Engine, frontendFS fs.FS) {
	if frontendFS == nil {
		r.NoRoute(func(c *gin.Context) {
			c.String(http.StatusOK, "API server running (no frontend embedded)")
		})
		return
	}

	fileServer := http.FileServer(http.FS(frontendFS))

	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/api") || strings.HasPrefix(path, "/ws") {
			c.Next()
			return
		}
		fileServer.ServeHTTP(c.Writer, c.Request)
	})
}
