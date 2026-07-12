package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"
	"ssh-proxy/internal/router"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type RouteOverride struct {
	Domain string `json:"domain"`
	Node   string `json:"node"`
}

func routesPath() (string, error) {
	return config.FilePath("routes.json")
}

func loadOverrides() ([]RouteOverride, error) {
	rp, err := routesPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(rp)
	if err != nil {
		if os.IsNotExist(err) {
			return []RouteOverride{}, nil
		}
		return nil, err
	}
	var ov []RouteOverride
	if err := json.Unmarshal(data, &ov); err != nil {
		return []RouteOverride{}, nil
	}
	return ov, nil
}

func saveOverrides(ov []RouteOverride) error {
	rp, err := routesPath()
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(rp), 0700)
	data, _ := json.MarshalIndent(ov, "", "  ")
	return os.WriteFile(rp, data, 0600)
}

func HandleGetOverrides(c *gin.Context) {
	ov, _ := loadOverrides()
	if ov == nil {
		ov = []RouteOverride{}
	}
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
		if o.Domain == req.Domain {
			ov[i] = req
			found = true
			break
		}
	}
	if !found {
		ov = append(ov, req)
	}
	saveOverrides(ov)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func HandleDeleteOverride(c *gin.Context) {
	domain := c.Query("domain")
	if domain == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "domain required"})
		return
	}
	ov, _ := loadOverrides()
	filtered := make([]RouteOverride, 0)
	for _, o := range ov {
		if o.Domain != domain {
			filtered = append(filtered, o)
		}
	}
	saveOverrides(filtered)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func GetOverrides() []RouteOverride {
	ov, _ := loadOverrides()
	return ov
}

type routeRuleRuntimeUpdater interface {
	UpdateRouteRules([]models.RouteRuleGroup)
}

func applyRouteRulesToRuntime(c *gin.Context, groups []models.RouteRuleGroup) {
	if v, ok := c.Get("manager"); ok {
		if updater, ok := v.(routeRuleRuntimeUpdater); ok && updater != nil {
			updater.UpdateRouteRules(groups)
		}
	}
}

// RouteRuntimeHandler exposes live smart routing diagnostics.
type RouteRuntimeHandler struct {
	Manager interface {
		RouteTraces() []router.DecisionTrace
		RouteTrace(string) (router.DecisionTrace, bool)
		RouteHealth(string) []router.NodeHealthSnapshot
	}
}

func (h *RouteRuntimeHandler) GetTraces(c *gin.Context) {
	if h == nil || h.Manager == nil {
		c.JSON(http.StatusOK, []router.DecisionTrace{})
		return
	}
	c.JSON(http.StatusOK, h.Manager.RouteTraces())
}

func (h *RouteRuntimeHandler) GetTrace(c *gin.Context) {
	if h == nil || h.Manager == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "trace not found"})
		return
	}
	tr, ok := h.Manager.RouteTrace(c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "trace not found"})
		return
	}
	c.JSON(http.StatusOK, tr)
}

func (h *RouteRuntimeHandler) GetHealth(c *gin.Context) {
	if h == nil || h.Manager == nil {
		c.JSON(http.StatusOK, []router.NodeHealthSnapshot{})
		return
	}
	c.JSON(http.StatusOK, h.Manager.RouteHealth(c.Query("domain")))
}

func HandleListRouteRules(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	if cfg.RouteRules == nil {
		cfg.RouteRules = []models.RouteRuleGroup{}
	}
	c.JSON(http.StatusOK, cfg.RouteRules)
}

func HandleCreateRouteRule(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	var req models.RouteRuleGroup
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := normalizeRouteRuleRequest(&req, true); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	cfg.RouteRules = append(cfg.RouteRules, req)
	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save config: " + err.Error()})
		return
	}
	applyRouteRulesToRuntime(c, cfg.RouteRules)
	c.JSON(http.StatusCreated, req)
}

func HandleUpdateRouteRule(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")
	var req models.RouteRuleGroup
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.ID = id
	if err := normalizeRouteRuleRequest(&req, false); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	for i := range cfg.RouteRules {
		if cfg.RouteRules[i].ID == id {
			req.CreatedAt = cfg.RouteRules[i].CreatedAt
			cfg.RouteRules[i] = req
			if err := config.Save(cfg); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "save config: " + err.Error()})
				return
			}
			applyRouteRulesToRuntime(c, cfg.RouteRules)
			c.JSON(http.StatusOK, req)
			return
		}
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "rule not found"})
}

func HandleDeleteRouteRule(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	id := c.Param("id")
	out := cfg.RouteRules[:0]
	found := false
	for _, r := range cfg.RouteRules {
		if r.ID == id {
			found = true
			continue
		}
		out = append(out, r)
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "rule not found"})
		return
	}
	cfg.RouteRules = out
	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "save config: " + err.Error()})
		return
	}
	applyRouteRulesToRuntime(c, cfg.RouteRules)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func HandleValidateRouteRule(c *gin.Context) {
	var req struct {
		Expression string `json:"expression"`
		Domain     string `json:"domain"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	matched, err := router.MatchRuleExpression(req.Expression, router.NormalizeDomain(req.Domain))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "matched": matched})
}

func normalizeRouteRuleRequest(r *models.RouteRuleGroup, create bool) error {
	r.Name = strings.TrimSpace(r.Name)
	r.Expression = strings.TrimSpace(r.Expression)
	r.NodeExpression = strings.TrimSpace(r.NodeExpression)
	r.Mode = strings.ToLower(strings.TrimSpace(r.Mode))
	if r.Name == "" {
		r.Name = r.Expression
	}
	if r.Expression == "" {
		return fmt.Errorf("expression required")
	}
	if r.Mode == "" {
		r.Mode = "include"
	}
	if r.Mode != "include" && r.Mode != "exclude" {
		return fmt.Errorf("mode must be include or exclude")
	}
	if _, err := router.CompileRuleExpression(r.Expression); err != nil {
		return fmt.Errorf("domain expression: %w", err)
	}
	if r.NodeExpression != "" {
		if _, err := router.CompileRuleExpression(r.NodeExpression); err != nil {
			return fmt.Errorf("node expression: %w", err)
		}
	}
	if len(r.NodeIDs) == 0 && r.NodeExpression == "" {
		return fmt.Errorf("node selector required")
	}
	if create || r.ID == "" {
		r.ID = uuid.New().String()
	}
	now := time.Now()
	if create || r.CreatedAt.IsZero() {
		r.CreatedAt = now
	}
	r.UpdatedAt = now
	if r.NodeIDs == nil {
		r.NodeIDs = []string{}
	}
	return nil
}
