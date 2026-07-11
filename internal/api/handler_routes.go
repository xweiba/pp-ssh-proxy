package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

type RouteOverride struct {
	Domain string `json:"domain"`
	Node   string `json:"node"`
}

func routesPath() (string, error) {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".ssh-proxy", "routes.json"), nil
}

func loadOverrides() ([]RouteOverride, error) {
	rp, err := routesPath()
	if err != nil { return nil, err }
	data, err := os.ReadFile(rp)
	if err != nil {
		if os.IsNotExist(err) { return []RouteOverride{}, nil }
		return nil, err
	}
	var ov []RouteOverride
	if err := json.Unmarshal(data, &ov); err != nil { return []RouteOverride{}, nil }
	return ov, nil
}

func saveOverrides(ov []RouteOverride) error {
	rp, err := routesPath()
	if err != nil { return err }
	os.MkdirAll(filepath.Dir(rp), 0700)
	data, _ := json.MarshalIndent(ov, "", "  ")
	return os.WriteFile(rp, data, 0600)
}

func HandleGetOverrides(c *gin.Context) {
	ov, _ := loadOverrides()
	if ov == nil { ov = []RouteOverride{} }
	c.JSON(http.StatusOK, ov)
}

func HandleSetOverride(c *gin.Context) {
	var req RouteOverride
	if err := c.ShouldBindJSON(&req); err != nil || req.Domain == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "domain required"})
		return
	}
	ov, _ := loadOverrides()
	found := false
	for i, o := range ov {
		if o.Domain == req.Domain { ov[i] = req; found = true; break }
	}
	if !found { ov = append(ov, req) }
	saveOverrides(ov)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func HandleDeleteOverride(c *gin.Context) {
	domain := c.Query("domain")
	if domain == "" { c.JSON(http.StatusBadRequest, gin.H{"error": "domain required"}); return }
	ov, _ := loadOverrides()
	filtered := make([]RouteOverride, 0)
	for _, o := range ov {
		if o.Domain != domain { filtered = append(filtered, o) }
	}
	saveOverrides(filtered)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func GetOverrides() []RouteOverride {
	ov, _ := loadOverrides()
	return ov
}
