package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/logger"
	"ssh-proxy/internal/models"
	ruleparser "ssh-proxy/internal/router"
	"ssh-proxy/internal/subscription"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// HandleSubscriptionImport parses a subscription and imports nodes.
func HandleSubscriptionImport(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	log := logger.Subscription()
	importID := uuid.New().String()[:8]
	started := time.Now()

	var req struct {
		URL string `json:"url"`
		Raw string `json:"raw"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("import=%s invalid request: %v", importID, err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "logPath": logger.Path("subscription.log")})
		return
	}

	var servers []*models.Server
	var err error
	subURL := strings.TrimSpace(req.URL)
	log.Printf("import=%s start url=%s rawBytes=%d", importID, logger.Redact(subURL), len(req.Raw))

	if subURL != "" {
		log.Printf("import=%s fetch start urlHash=%s", importID, logger.ShortHash(subURL))
		servers, err = subscription.FetchURL(subURL)
	} else if strings.TrimSpace(req.Raw) != "" {
		log.Printf("import=%s parse raw start bytes=%d", importID, len(req.Raw))
		servers, err = subscription.Parse(req.Raw)
	} else {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供订阅 URL 或配置内容", "logPath": logger.Path("subscription.log")})
		return
	}

	if err != nil {
		log.Printf("import=%s parse/fetch failed duration=%s error=%v", importID, time.Since(started), err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "解析失败: " + err.Error(), "logPath": logger.Path("subscription.log")})
		return
	}
	parsed := len(servers)
	log.Printf("import=%s parsed=%d protocols=%s", importID, parsed, formatProtocolCounts(protocolCounts(servers)))
	if parsed == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "未找到任何代理节点", "logPath": logger.Path("subscription.log")})
		return
	}

	subID := ""
	subName := "手动导入"
	if subURL != "" {
		subID = subscription.URLToID(subURL)
		subName = extractDomain(subURL)
	}

	filterResult, err := subscription.FilterServersByNameConfig(servers, cfg.Subscription)
	if err != nil {
		log.Printf("import=%s filter expression invalid error=%v", importID, err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "节点名称过滤表达式错误: " + err.Error(), "logPath": logger.Path("subscription.log")})
		return
	}
	for _, item := range filterResult.Filtered {
		log.Printf("import=%s filtered name=%q keyword=%q", importID, logger.SafeNodeName(item.Name), item.Keyword)
	}
	servers = filterResult.Kept
	if len(servers) == 0 {
		log.Printf("import=%s all nodes filtered parsed=%d filtered=%d", importID, parsed, len(filterResult.Filtered))
		c.JSON(http.StatusBadRequest, gin.H{"error": "所有节点都被名称过滤规则排除了", "total": parsed, "filtered": len(filterResult.Filtered), "logPath": logger.Path("subscription.log")})
		return
	}

	if subID != "" {
		for i := range cfg.Servers {
			if cfg.Servers[i].SubscriptionID == subID {
				cfg.Servers[i].Stale = true
			}
		}
	}

	merge := subscription.ImportServers(cfg, subID, servers, subID == "")
	imported, updated, skipped := merge.Imported, merge.Updated, merge.Skipped
	log.Printf("import=%s merge imported=%d updated=%d skipped=%d filtered=%d", importID, imported, updated, skipped, len(filterResult.Filtered))

	if err := config.Save(cfg); err != nil {
		log.Printf("import=%s config save failed: %v", importID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存节点配置失败: " + err.Error(), "logPath": logger.Path("subscription.log")})
		return
	}
	log.Printf("import=%s config save ok", importID)

	if subID != "" {
		sub, err := subscription.SaveSub(subName, subURL, imported+updated)
		if err != nil {
			log.Printf("import=%s subscription save failed subID=%s: %v", importID, subID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存订阅记录失败: " + err.Error(), "logPath": logger.Path("subscription.log")})
			return
		}
		log.Printf("import=%s subscription save ok subID=%s name=%q nodes=%d", importID, sub.ID, sub.Name, sub.NodeCount)
	}

	log.Printf("import=%s done duration=%s", importID, time.Since(started))
	c.JSON(http.StatusOK, gin.H{
		"ok":        true,
		"total":     parsed,
		"parsed":    parsed,
		"imported":  imported,
		"updated":   updated,
		"skipped":   skipped,
		"filtered":  len(filterResult.Filtered),
		"subId":     subID,
		"subName":   subName,
		"logPath":   logger.Path("subscription.log"),
		"protocols": protocolCounts(filterResult.Kept),
	})
}

func extractDomain(rawURL string) string {
	s := rawURL
	if idx := strings.Index(s, "://"); idx >= 0 {
		s = s[idx+3:]
	}
	if idx := strings.Index(s, "/"); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.Index(s, "?"); idx >= 0 {
		s = s[:idx]
	}
	if s == "" {
		s = "Subscription"
	}
	return s
}

func protocolCounts(servers []*models.Server) map[string]int {
	counts := map[string]int{}
	for _, s := range servers {
		if s == nil || s.Protocol == "" {
			continue
		}
		counts[s.Protocol]++
	}
	return counts
}

func formatProtocolCounts(counts map[string]int) string {
	parts := make([]string, 0, len(counts))
	for proto, n := range counts {
		parts = append(parts, fmt.Sprintf("%s=%d", proto, n))
	}
	return strings.Join(parts, ",")
}

// HandleListSubs returns all subscriptions.
func HandleListSubs(c *gin.Context) {
	list, err := subscription.LoadSubs()
	if err != nil {
		logger.Subscription().Printf("list subscriptions failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取订阅列表失败: " + err.Error(), "logPath": logger.Path("subscription.log")})
		return
	}
	if list == nil {
		list = []models.Subscription{}
	}
	c.JSON(http.StatusOK, list)
}

// HandleUpdateSub updates editable subscription metadata.
func HandleUpdateSub(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		Name            string `json:"name"`
		RefreshInterval *int   `json:"refreshInterval"`
		Enabled         *bool  `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if req.Name != "" && name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "订阅名称不能为空"})
		return
	}
	refreshInterval := -1
	if req.RefreshInterval != nil {
		if *req.RefreshInterval < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "刷新间隔不能小于 0"})
			return
		}
		refreshInterval = *req.RefreshInterval
	}
	sub, err := subscription.UpdateSub(id, name, refreshInterval, req.Enabled)
	if err != nil {
		logger.Subscription().Printf("update sub=%s failed: %v", id, err)
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error(), "logPath": logger.Path("subscription.log")})
		return
	}
	logger.Subscription().Printf("update sub=%s name=%q refreshInterval=%d enabled=%v", id, sub.Name, sub.RefreshInterval, sub.Enabled)
	c.JSON(http.StatusOK, sub)
}

// HandleSubscriptionConfig returns current subscription settings.
func HandleSubscriptionConfig(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	c.JSON(http.StatusOK, cfg.Subscription)
}

// HandleUpdateSubscriptionConfig updates subscription settings.
func HandleUpdateSubscriptionConfig(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)
	var req models.SubscriptionConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	keywords := make([]string, 0, len(req.ExcludeNameKeywords))
	seen := map[string]bool{}
	for _, kw := range req.ExcludeNameKeywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		key := strings.ToLower(kw)
		if seen[key] {
			continue
		}
		seen[key] = true
		keywords = append(keywords, kw)
	}
	expression := strings.TrimSpace(req.ExcludeNameExpression)
	if expression != "" {
		if _, err := ruleparser.CompileRuleExpression(expression); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "节点名称过滤表达式错误: " + err.Error(), "logPath": logger.Path("subscription.log")})
			return
		}
	}
	cfg.Subscription.ExcludeNameKeywords = keywords
	cfg.Subscription.ExcludeNameExpression = expression
	if err := config.Save(cfg); err != nil {
		logger.Subscription().Printf("subscription config save failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存订阅配置失败: " + err.Error(), "logPath": logger.Path("subscription.log")})
		return
	}
	logger.Subscription().Printf("subscription config saved excludeNameKeywords=%d excludeNameExpression=%t", len(keywords), expression != "")
	c.JSON(http.StatusOK, cfg.Subscription)
}

// HandleDeleteSub removes a subscription.
func HandleDeleteSub(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		RemoveNodes bool `json:"removeNodes"`
	}
	_ = c.ShouldBindJSON(&req)

	cfg := c.MustGet("config").(*models.ConfigFile)
	if req.RemoveNodes {
		filtered := cfg.Servers[:0]
		for _, s := range cfg.Servers {
			if s.SubscriptionID != id {
				filtered = append(filtered, s)
			}
		}
		cfg.Servers = filtered
	} else {
		for i := range cfg.Servers {
			if cfg.Servers[i].SubscriptionID == id {
				cfg.Servers[i].SubscriptionID = ""
				cfg.Servers[i].Stale = false
			}
		}
	}
	if err := config.Save(cfg); err != nil {
		logger.Subscription().Printf("delete sub=%s config save failed: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存节点配置失败: " + err.Error(), "logPath": logger.Path("subscription.log")})
		return
	}
	if err := subscription.DeleteSub(id); err != nil {
		logger.Subscription().Printf("delete sub=%s failed: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除订阅失败: " + err.Error(), "logPath": logger.Path("subscription.log")})
		return
	}
	logger.Subscription().Printf("delete sub=%s removeNodes=%t", id, req.RemoveNodes)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// HandleRefreshSub re-fetches a subscription.
func HandleRefreshSub(c *gin.Context) {
	id := c.Param("id")
	refreshID := uuid.New().String()[:8]
	cfg := c.MustGet("config").(*models.ConfigFile)
	result, err := subscription.RefreshSubscription(cfg, id, refreshID)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "subscription not found") {
			status = http.StatusNotFound
		} else if strings.Contains(err.Error(), "刷新失败") || strings.Contains(err.Error(), "未找到") || strings.Contains(err.Error(), "过滤规则") {
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"error": err.Error(), "logPath": logger.Path("subscription.log"), "total": result.Total, "parsed": result.Parsed, "filtered": result.Filtered})
		return
	}
	c.JSON(http.StatusOK, result)
}
