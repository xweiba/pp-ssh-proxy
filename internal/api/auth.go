package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
)

// signToken creates a simple signed token using HMAC-SHA256.
// Format: base64(timestamp:hmac)
func signToken(secret string) string {
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(itoa(ts)))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return base64.RawURLEncoding.EncodeToString([]byte(itoa(ts) + ":" + sig))
}

// verifyToken checks if a token is valid.
func verifyToken(secret, token string) bool {
	data, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return false
	}

	parts := strings.SplitN(string(data), ":", 2)
	if len(parts) != 2 {
		return false
	}

	// Check expiry (24 hours)
	ts := atoi(parts[0])
	if time.Now().Unix()-ts > 86400 {
		return false
	}

	// Verify HMAC
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	return parts[1] == expectedSig
}

// AuthMiddleware checks for a valid Bearer token.
// Skips auth if AuthEnabled is false in config.
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := c.MustGet("config").(*models.ConfigFile)
		if !cfg.AuthEnabled {
			c.Next()
			return
		}

		path := c.Request.URL.Path
		if path == "/api/auth/login" || path == "/api/auth/check" || path == "/api/version" {
			c.Next()
			return
		}

		// WebSocket auth via query param
		if path == "/ws" {
			token := c.Query("token")
			if token == "" {
				c.AbortWithStatus(http.StatusUnauthorized)
				return
			}
			cfg := c.MustGet("config").(*models.ConfigFile)
			if !verifyToken(cfg.JWTSecret, token) {
				c.AbortWithStatus(http.StatusUnauthorized)
				return
			}
			c.Next()
			return
		}

		// API routes: check Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未授权"})
			return
		}

		token := strings.TrimPrefix(authHeader, "Bearer ")
		if !verifyToken(cfg.JWTSecret, token) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未授权"})
			return
		}

		c.Next()
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}

func atoi(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}
