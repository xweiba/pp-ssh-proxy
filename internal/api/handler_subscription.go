package api

import (
	"net/http"
	"strings"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"
	"ssh-proxy/internal/subscription"

	"github.com/gin-gonic/gin"
)

// HandleSubscriptionImport parses a subscription and imports nodes.
func HandleSubscriptionImport(c *gin.Context) {
	cfg := c.MustGet("config").(*models.ConfigFile)

	var req struct {
		URL  string `json:"url"`
		Raw  string `json:"raw"`
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	var servers []*models.Server
	var err error
	var subURL string

	if req.URL != "" {
		subURL = req.URL
		servers, err = subscription.FetchURL(req.URL)
	} else if req.Raw != "" {
		servers, err = subscription.Parse(req.Raw)
	} else {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供订阅 URL 或配置内容"})
		return
	}

	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "解析失败: " + err.Error()})
		return
	}
	if len(servers) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "未找到任何代理节点"})
		return
	}

	// Generate subscription ID from URL
	subID := ""
	subName := req.Name
	if subURL != "" {
		subID = subscription.URLToID(subURL)
		if subName == "" {
			subName = extractDomain(subURL)
		}
	}

	// Mark all existing nodes from this sub as stale (will be un-staled if still present)
	if subID != "" {
		for i := range cfg.Servers {
			if cfg.Servers[i].SubscriptionID == subID {
				cfg.Servers[i].Stale = true
			}
		}
	}

	// Import/update nodes
	imported, updated := 0, 0
	for _, s := range servers {
		s.SubscriptionID = subID
		found := false
		for i := range cfg.Servers {
			if cfg.Servers[i].SubscriptionID == subID && cfg.Servers[i].Name == s.Name {
				// Update existing
				s.ID = cfg.Servers[i].ID
				s.CreatedAt = cfg.Servers[i].CreatedAt
				s.Stale = false
				cfg.Servers[i] = *s
				updated++
				found = true
				break
			}
		}
		if !found {
			// Check dup by name+host
			dup := false
			for _, es := range cfg.Servers {
				if es.Name == s.Name && es.Host == s.Host && es.SubscriptionID == "" {
					dup = true; break
				}
			}
			if !dup {
				config.AddServer(cfg, s)
				cfg.Servers[len(cfg.Servers)-1].SubscriptionID = subID
				imported++
			}
		}
	}

	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败"})
		return
	}

	// Save subscription record
	if subID != "" {
		subscription.SaveSub(subName, subURL, imported+updated)
	}

	c.JSON(http.StatusOK, gin.H{
		"ok":       true,
		"total":    len(servers),
		"imported": imported,
		"updated":  updated,
		"subId":    subID,
	})
}

func extractDomain(rawURL string) string {
	// Simple domain extractor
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

// HandleListSubs returns all subscriptions.
func HandleListSubs(c *gin.Context) {
	list, _ := subscription.LoadSubs()
	if list == nil {
		list = []models.Subscription{}
	}
	c.JSON(http.StatusOK, list)
}

// HandleDeleteSub removes a subscription.
func HandleDeleteSub(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		RemoveNodes bool `json:"removeNodes"`
	}
	c.ShouldBindJSON(&req)

	cfg := c.MustGet("config").(*models.ConfigFile)

	if req.RemoveNodes {
		// Delete all nodes from this subscription
		filtered := cfg.Servers[:0]
		for _, s := range cfg.Servers {
			if s.SubscriptionID != id {
				filtered = append(filtered, s)
			}
		}
		cfg.Servers = filtered
	} else {
		// Just clear subscription association
		for i := range cfg.Servers {
			if cfg.Servers[i].SubscriptionID == id {
				cfg.Servers[i].SubscriptionID = ""
				cfg.Servers[i].Stale = false
			}
		}
	}
	config.Save(cfg)
	subscription.DeleteSub(id)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// HandleRefreshSub re-fetches a subscription.
func HandleRefreshSub(c *gin.Context) {
	id := c.Param("id")
	sub := subscription.GetSub(id)
	if sub == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription not found"})
		return
	}

	servers, err := subscription.FetchURL(sub.URL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "刷新失败: " + err.Error()})
		return
	}

	cfg := c.MustGet("config").(*models.ConfigFile)

	// Mark stale
	for i := range cfg.Servers {
		if cfg.Servers[i].SubscriptionID == id {
			cfg.Servers[i].Stale = true
		}
	}

	imported, updated := 0, 0
	for _, s := range servers {
		s.SubscriptionID = id
		found := false
		for i := range cfg.Servers {
			if cfg.Servers[i].SubscriptionID == id && cfg.Servers[i].Name == s.Name {
				s.ID = cfg.Servers[i].ID
				s.CreatedAt = cfg.Servers[i].CreatedAt
				s.Stale = false
				cfg.Servers[i] = *s
				updated++; found = true; break
			}
		}
		if !found {
			config.AddServer(cfg, s)
			cfg.Servers[len(cfg.Servers)-1].SubscriptionID = id
			imported++
		}
	}

	config.Save(cfg)
	subscription.UpdateSubRefresh(id, imported+updated)

	c.JSON(http.StatusOK, gin.H{"ok": true, "imported": imported, "updated": updated, "total": len(servers)})
}
