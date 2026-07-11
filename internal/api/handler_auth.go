package api

import (
	"net/http"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
)

type LoginRequest struct {
	Password string `json:"password"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

// HandleLogin validates the password and returns a JWT token.
func HandleLogin(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)

	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	if !config.CheckPassword(req.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "密码错误"})
		return
	}

	token := signToken(cfg.JWTSecret)
	c.JSON(http.StatusOK, gin.H{"token": token})
}

// HandleChangePassword updates the web UI password.
func HandleChangePassword(c *gin.Context) {
	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	if len(req.NewPassword) < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "新密码不能为空"})
		return
	}

	if err := config.ChangePassword(req.OldPassword, req.NewPassword); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "密码已更新"})
}

// HandleCheckAuth returns whether the current token is valid.
func HandleCheckAuth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// HandleToggleAuth enables/disables password protection.
func HandleToggleAuth(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid"})
		return
	}
	cfg.AuthEnabled = req.Enabled
	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "authEnabled": cfg.AuthEnabled})
}

// HandleGetAuthStatus returns current auth status.
func HandleGetAuthStatus(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	c.JSON(http.StatusOK, gin.H{"authEnabled": cfg.AuthEnabled})
}

func HandleToggleBrowser(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	var req struct { Enabled bool `json:"enabled"` }
	if err := c.ShouldBindJSON(&req); err != nil { return }
	cfg.BrowserOpen = req.Enabled
	config.Save(cfg)
	c.JSON(200, gin.H{"ok": true, "browserOpen": cfg.BrowserOpen})
}

func HandleGetBrowser(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	c.JSON(200, gin.H{"browserOpen": cfg.BrowserOpen})
}
