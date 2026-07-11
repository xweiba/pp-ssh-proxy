package subscription

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"ssh-proxy/internal/models"
)

var (
	subsMu  sync.RWMutex
	subs    []models.Subscription
)

func storePath() (string, error) {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".ssh-proxy", "subscriptions.json"), nil
}

// URLToID generates a subscription ID from URL MD5.
func URLToID(url string) string {
	return fmt.Sprintf("%x", md5.Sum([]byte(url)))
}

// LoadSubs reads subscriptions from disk.
func LoadSubs() ([]models.Subscription, error) {
	subsMu.Lock()
	defer subsMu.Unlock()

	sp, err := storePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(sp)
	if err != nil {
		if os.IsNotExist(err) {
			return []models.Subscription{}, nil
		}
		return nil, err
	}
	var list []models.Subscription
	if err := json.Unmarshal(data, &list); err != nil {
		return []models.Subscription{}, nil
	}
	subs = list
	return subs, nil
}

func saveSubs(list []models.Subscription) error {
	sp, err := storePath()
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(sp), 0700)
	data, _ := json.MarshalIndent(list, "", "  ")
	subs = list
	return os.WriteFile(sp, data, 0600)
}

// SaveSub creates or updates a subscription.
func SaveSub(name, url string, nodeCount int) (*models.Subscription, error) {
	subsMu.Lock()
	defer subsMu.Unlock()

	list, _ := LoadSubs()
	if list == nil {
		list = []models.Subscription{}
	}
	id := URLToID(url)
	now := time.Now()

	for i, s := range list {
		if s.ID == id {
			list[i].Name = name
			list[i].URL = url
			list[i].LastFetched = now
			list[i].NodeCount = nodeCount
			saveSubs(list)
			return &list[i], nil
		}
	}

	sub := models.Subscription{
		ID:          id,
		Name:        name,
		URL:         url,
		LastFetched: now,
		Enabled:     true,
		NodeCount:   nodeCount,
		CreatedAt:   now,
	}
	list = append(list, sub)
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.Before(list[j].CreatedAt) })
	if err := saveSubs(list); err != nil {
		return nil, err
	}
	return &sub, nil
}

// DeleteSub removes a subscription.
func DeleteSub(id string) error {
	list, _ := LoadSubs()
	filtered := list[:0]
	for _, s := range list {
		if s.ID != id {
			filtered = append(filtered, s)
		}
	}
	return saveSubs(filtered)
}

// GetSub returns a subscription by ID.
func GetSub(id string) *models.Subscription {
	for _, s := range subs {
		if s.ID == id {
			return &s
		}
	}
	return nil
}

// UpdateSubRefresh updates the LastFetched time.
func UpdateSubRefresh(id string, nodeCount int) error {
	subsMu.Lock()
	defer subsMu.Unlock()
	list, _ := LoadSubs()
	for i := range list {
		if list[i].ID == id {
			list[i].LastFetched = time.Now()
			list[i].NodeCount = nodeCount
			return saveSubs(list)
		}
	}
	return nil
}
