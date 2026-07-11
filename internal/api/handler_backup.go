package api

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"

	"github.com/gin-gonic/gin"
)

type backupData struct {
	Servers  []models.Server      `json:"servers"`
	Proxies  []models.ProxyConfig `json:"proxies"`
	Password string               `json:"password,omitempty"`
	Version  string               `json:"version"`
}

// HandleExport returns all config data, optionally encrypted with a password.
func HandleExport(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	pass := c.Query("password")

	data := backupData{
		Servers:  cfg.Servers,
		Proxies:  cfg.Proxies,
		Password: config.ReadPassword(),
		Version:  "1.0",
	}

	jsonBytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "marshal failed"})
		return
	}

	if pass != "" {
		encrypted, err := encryptAES(jsonBytes, pass)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "encrypt failed"})
			return
		}
		c.Header("Content-Type", "application/octet-stream")
		c.Header("Content-Disposition", "attachment; filename=ssh-proxy-backup.enc")
		c.String(http.StatusOK, encrypted)
		return
	}

	c.Header("Content-Type", "application/json")
	c.Header("Content-Disposition", "attachment; filename=ssh-proxy-backup.json")
	c.String(http.StatusOK, string(jsonBytes))
}

// HandleImport restores config from a backup file.
func HandleImport(c *gin.Context) {
	pass := c.Query("password")

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "read body failed"})
		return
	}
	defer c.Request.Body.Close()

	jsonBytes := body

	// Try decrypt if looks encrypted (starts with base64-like)
	if isEncrypted(string(body)) {
		if pass == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "文件已加密，请提供密码"})
			return
		}
		decrypted, err := decryptAES(string(body), pass)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "解密失败，密码错误或文件损坏"})
			return
		}
		jsonBytes = decrypted
	} else {
		// Try to parse as JSON first
		var test interface{}
		if json.Unmarshal(body, &test) != nil {
			if pass != "" {
				// Try decrypt anyway
				decrypted, err := decryptAES(string(body), pass)
				if err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": "无法解析文件，请确认格式正确"})
					return
				}
				jsonBytes = decrypted
			} else {
				c.JSON(http.StatusBadRequest, gin.H{"error": "无法解析文件"})
				return
			}
		}
	}

	var data backupData
	if err := json.Unmarshal(jsonBytes, &data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "配置格式错误: " + err.Error()})
		return
	}

	if len(data.Servers) == 0 && len(data.Proxies) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "配置中没有服务器或代理数据"})
		return
	}

	cfg := c.MustGet("config").(*models.ConfigFile)

	// Merge or replace
	replace := c.Query("replace") == "true"
	if replace {
		cfg.Servers = data.Servers
		cfg.Proxies = data.Proxies
	} else {
		// Append new ones (skip duplicates by name+host)
		for _, s := range data.Servers {
			found := false
			for _, es := range cfg.Servers {
				if es.Name == s.Name && es.Host == s.Host {
					found = true
					break
				}
			}
			if !found {
				cfg.Servers = append(cfg.Servers, s)
			}
		}
		for _, p := range data.Proxies {
			found := false
			for _, ep := range cfg.Proxies {
				if ep.Name == p.Name {
					found = true
					break
				}
			}
			if !found {
				cfg.Proxies = append(cfg.Proxies, p)
			}
		}
	}

	// Restore password if provided
	if data.Password != "" {
		config.WritePassword(data.Password)
	}

	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存配置失败: " + err.Error()})
		return
	}

	log.Printf("[import] restored %d servers, %d proxies", len(data.Servers), len(data.Proxies))
	c.JSON(http.StatusOK, gin.H{
		"ok":      true,
		"servers": len(data.Servers),
		"proxies": len(data.Proxies),
	})
}

// --- AES GCM encrypt/decrypt ---

func deriveKey(pass string) []byte {
	h := sha256.Sum256([]byte(pass))
	return h[:]
}

func encryptAES(plaintext []byte, pass string) (string, error) {
	key := deriveKey(pass)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)
	return base64.RawStdEncoding.EncodeToString(ciphertext), nil
}

func decryptAES(encoded string, pass string) ([]byte, error) {
	key := deriveKey(pass)
	ciphertext, err := base64.RawStdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, io.ErrUnexpectedEOF
	}
	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	return gcm.Open(nil, nonce, ciphertext, nil)
}

func isEncrypted(s string) bool {
	// Encrypted data is base64 without JSON brackets
	s = strings.TrimSpace(s)
	return !strings.HasPrefix(s, "{") && !strings.HasPrefix(s, "[")
}
