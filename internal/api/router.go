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
		c.JSON(200, gin.H{"version": Version, "name": "PP-SSH Proxy"})
	})
	r.POST("/api/auth/login", HandleLogin)
	r.GET("/api/auth/check", HandleCheckAuth)
	r.POST("/api/auth/change-password", HandleChangePassword)

	// System endpoints (export/import are public since they have their own password)
	r.GET("/api/system/export", HandleExport)
	r.POST("/api/system/import", HandleImport)
	// Protected system endpoints
	r.GET("/api/system/autostart", HandleGetAutoStart)
	r.POST("/api/system/autostart", HandleSetAutoStart)
	r.POST("/api/system/restart", HandleRestart)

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
