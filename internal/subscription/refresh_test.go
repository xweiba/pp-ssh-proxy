package subscription

import (
	"testing"
	"time"

	"ssh-proxy/internal/models"
)

func TestDueSubscriptionsHonorsEnabledIntervalAndLastFetched(t *testing.T) {
	now := time.Date(2026, 7, 12, 10, 0, 0, 0, time.UTC)
	list := []models.Subscription{
		{ID: "manual", Enabled: true, RefreshInterval: 0, LastFetched: now.Add(-24 * time.Hour), URL: "https://example/manual"},
		{ID: "disabled", Enabled: false, RefreshInterval: 10, LastFetched: now.Add(-24 * time.Hour), URL: "https://example/disabled"},
		{ID: "future", Enabled: true, RefreshInterval: 60, LastFetched: now.Add(-10 * time.Minute), URL: "https://example/future"},
		{ID: "due", Enabled: true, RefreshInterval: 60, LastFetched: now.Add(-61 * time.Minute), URL: "https://example/due"},
		{ID: "never", Enabled: true, RefreshInterval: 60, URL: "https://example/never"},
		{ID: "empty-url", Enabled: true, RefreshInterval: 60},
	}

	got := DueSubscriptions(list, now)
	if len(got) != 2 || got[0].ID != "due" || got[1].ID != "never" {
		t.Fatalf("due subscriptions = %#v", got)
	}
}

func TestImportServersUpdatesExistingNodeAndTimestamps(t *testing.T) {
	created := time.Now().Add(-time.Hour)
	cfg := &models.ConfigFile{Servers: []models.Server{{
		ID: "existing", Name: "node-a", Host: "old.example", Port: 443, Protocol: "trojan", SubscriptionID: "sub", CreatedAt: created, Stale: true,
	}}}

	result := ImportServers(cfg, "sub", []*models.Server{{Name: "node-a", Host: "new.example", Port: 443, Protocol: "trojan"}}, false)
	if result.Imported != 0 || result.Updated != 1 || result.Skipped != 0 {
		t.Fatalf("merge result = %+v", result)
	}
	if len(cfg.Servers) != 1 {
		t.Fatalf("servers len = %d", len(cfg.Servers))
	}
	server := cfg.Servers[0]
	if server.ID != "existing" || server.Host != "new.example" || server.CreatedAt != created || server.Stale {
		t.Fatalf("updated server = %+v", server)
	}
	if server.UpdatedAt.IsZero() || !server.UpdatedAt.After(created) {
		t.Fatalf("UpdatedAt = %s, want after %s", server.UpdatedAt, created)
	}
}
