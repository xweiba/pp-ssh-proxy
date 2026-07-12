package subscription

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/logger"
	"ssh-proxy/internal/models"
)

// MergeResult reports how subscription nodes were merged into the app config.
type MergeResult struct {
	Imported int
	Updated  int
	Skipped  int
}

// RefreshResult reports a subscription refresh/import pipeline result.
type RefreshResult struct {
	OK        bool           `json:"ok"`
	Total     int            `json:"total"`
	Parsed    int            `json:"parsed"`
	Imported  int            `json:"imported"`
	Updated   int            `json:"updated"`
	Skipped   int            `json:"skipped"`
	Filtered  int            `json:"filtered"`
	Protocols map[string]int `json:"protocols"`
	LogPath   string         `json:"logPath"`
}

var refreshMu sync.Mutex

// ImportServers merges parsed servers into cfg. It is shared by manual import,
// manual refresh, and scheduled refresh so node identity/staleness behavior
// stays consistent across all subscription flows.
func ImportServers(cfg *models.ConfigFile, subID string, servers []*models.Server, skipUnmanagedDup bool) MergeResult {
	result := MergeResult{}
	now := time.Now()
	for _, s := range servers {
		if s == nil {
			result.Skipped++
			continue
		}
		s.SubscriptionID = subID
		found := false
		for i := range cfg.Servers {
			if cfg.Servers[i].SubscriptionID == subID && cfg.Servers[i].Name == s.Name {
				s.ID = cfg.Servers[i].ID
				s.CreatedAt = cfg.Servers[i].CreatedAt
				s.UpdatedAt = now
				s.Stale = false
				cfg.Servers[i] = *s
				result.Updated++
				found = true
				break
			}
		}
		if found {
			continue
		}
		if skipUnmanagedDup {
			dup := false
			for _, es := range cfg.Servers {
				if es.Name == s.Name && es.Host == s.Host && es.SubscriptionID == "" {
					dup = true
					break
				}
			}
			if dup {
				result.Skipped++
				continue
			}
		}
		config.AddServer(cfg, s)
		cfg.Servers[len(cfg.Servers)-1].SubscriptionID = subID
		result.Imported++
	}
	return result
}

// RefreshSubscription fetches a managed subscription and persists the refreshed
// nodes and subscription metadata. The caller receives detailed counts for UI/API
// responses while the full pipeline is written to subscription.log.
func RefreshSubscription(cfg *models.ConfigFile, id, correlationID string) (RefreshResult, error) {
	refreshMu.Lock()
	defer refreshMu.Unlock()

	if correlationID == "" {
		correlationID = fmt.Sprintf("refresh-%d", time.Now().UnixNano())
	}
	log := logger.Subscription()
	started := time.Now()
	result := RefreshResult{LogPath: logger.Path("subscription.log")}

	sub := GetSub(id)
	if sub == nil {
		return result, fmt.Errorf("subscription not found")
	}
	log.Printf("refresh=%s sub=%s url=%s enabled=%t interval=%d", correlationID, id, logger.Redact(sub.URL), sub.Enabled, sub.RefreshInterval)

	servers, err := FetchURL(sub.URL)
	if err != nil {
		log.Printf("refresh=%s fetch/parse failed duration=%s error=%v", correlationID, time.Since(started), err)
		return result, fmt.Errorf("刷新失败: %w", err)
	}
	result.Total = len(servers)
	result.Parsed = len(servers)
	log.Printf("refresh=%s parsed=%d protocols=%s", correlationID, result.Parsed, formatProtocolCounts(protocolCounts(servers)))
	if result.Parsed == 0 {
		return result, fmt.Errorf("未找到任何代理节点")
	}

	filterResult, err := FilterServersByNameConfig(servers, cfg.Subscription)
	if err != nil {
		log.Printf("refresh=%s filter expression invalid error=%v", correlationID, err)
		return result, fmt.Errorf("节点名称过滤表达式错误: %w", err)
	}
	for _, item := range filterResult.Filtered {
		log.Printf("refresh=%s filtered name=%q keyword=%q", correlationID, logger.SafeNodeName(item.Name), item.Keyword)
	}
	servers = filterResult.Kept
	result.Filtered = len(filterResult.Filtered)
	result.Protocols = protocolCounts(servers)
	if len(servers) == 0 {
		log.Printf("refresh=%s all nodes filtered parsed=%d filtered=%d", correlationID, result.Parsed, result.Filtered)
		return result, fmt.Errorf("所有节点都被名称过滤规则排除了")
	}

	for i := range cfg.Servers {
		if cfg.Servers[i].SubscriptionID == id {
			cfg.Servers[i].Stale = true
		}
	}

	merge := ImportServers(cfg, id, servers, false)
	result.Imported = merge.Imported
	result.Updated = merge.Updated
	result.Skipped = merge.Skipped
	log.Printf("refresh=%s merge imported=%d updated=%d skipped=%d filtered=%d", correlationID, result.Imported, result.Updated, result.Skipped, result.Filtered)

	if err := config.Save(cfg); err != nil {
		log.Printf("refresh=%s config save failed duration=%s error=%v", correlationID, time.Since(started), err)
		return result, fmt.Errorf("保存节点配置失败: %w", err)
	}
	if err := UpdateSubRefresh(id, result.Imported+result.Updated); err != nil {
		log.Printf("refresh=%s subscription save failed duration=%s error=%v", correlationID, time.Since(started), err)
		return result, fmt.Errorf("保存订阅记录失败: %w", err)
	}
	result.OK = true
	log.Printf("refresh=%s done parsed=%d imported=%d updated=%d skipped=%d filtered=%d duration=%s", correlationID, result.Parsed, result.Imported, result.Updated, result.Skipped, result.Filtered, time.Since(started))
	return result, nil
}

// DueSubscriptions filters subscriptions that should be refreshed at now.
func DueSubscriptions(list []models.Subscription, now time.Time) []models.Subscription {
	out := make([]models.Subscription, 0)
	for _, sub := range list {
		if !sub.Enabled || sub.RefreshInterval <= 0 || sub.URL == "" {
			continue
		}
		if sub.LastFetched.IsZero() || !sub.LastFetched.Add(time.Duration(sub.RefreshInterval)*time.Minute).After(now) {
			out = append(out, sub)
		}
	}
	return out
}

// StartAutoRefresh starts the managed subscription refresh scheduler. The
// scheduler is intentionally lightweight: it checks due subscriptions once per
// minute and refreshes them serially so config writes stay ordered.
func StartAutoRefresh(ctx context.Context, cfg *models.ConfigFile) {
	go runAutoRefresh(ctx, cfg, time.Minute)
}

func runAutoRefresh(ctx context.Context, cfg *models.ConfigFile, tick time.Duration) {
	log := logger.Subscription()
	if tick <= 0 {
		tick = time.Minute
	}
	log.Printf("scheduler start tick=%s", tick)
	defer log.Printf("scheduler stopped")

	// First quick scan handles overdue subscriptions after app startup without
	// making the user wait up to a full minute.
	startup := time.NewTimer(10 * time.Second)
	defer startup.Stop()
	ticker := time.NewTicker(tick)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-startup.C:
			runDueRefreshes(ctx, cfg)
		case <-ticker.C:
			runDueRefreshes(ctx, cfg)
		}
	}
}

func runDueRefreshes(ctx context.Context, cfg *models.ConfigFile) {
	list, err := LoadSubs()
	if err != nil {
		logger.Subscription().Printf("scheduler load subscriptions failed: %v", err)
		return
	}
	due := DueSubscriptions(list, time.Now())
	if len(due) == 0 {
		return
	}
	logger.Subscription().Printf("scheduler due count=%d ids=%s", len(due), subscriptionIDs(due))
	for _, sub := range due {
		select {
		case <-ctx.Done():
			return
		default:
		}
		correlationID := "auto-" + sub.ID
		if _, err := RefreshSubscription(cfg, sub.ID, correlationID); err != nil {
			logger.Subscription().Printf("scheduler refresh=%s sub=%s failed: %v", correlationID, sub.ID, err)
		}
	}
}

func subscriptionIDs(list []models.Subscription) string {
	ids := make([]string, 0, len(list))
	for _, sub := range list {
		ids = append(ids, sub.ID)
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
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
	sort.Strings(parts)
	return strings.Join(parts, ",")
}
