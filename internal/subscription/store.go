package subscription

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"
)

var (
	subsMu sync.RWMutex
	subs   []models.Subscription
)

func storePath() (string, error) {
	return config.FilePath("subscriptions.json")
}

// URLToID generates a subscription ID from URL MD5.
func URLToID(url string) string {
	return fmt.Sprintf("%x", md5.Sum([]byte(url)))
}

// LoadSubs reads subscriptions from disk.
func LoadSubs() ([]models.Subscription, error) {
	subsMu.Lock()
	defer subsMu.Unlock()
	list, err := loadSubsUnlocked()
	if err != nil {
		return nil, err
	}
	subs = list
	return cloneSubs(list), nil
}

func loadSubsUnlocked() ([]models.Subscription, error) {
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
		return nil, err
	}
	if list == nil {
		list = []models.Subscription{}
	}
	return list, nil
}

func saveSubsUnlocked(list []models.Subscription) error {
	sp, err := storePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(sp), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(sp, data, 0600); err != nil {
		return err
	}
	subs = cloneSubs(list)
	return nil
}

func cloneSubs(list []models.Subscription) []models.Subscription {
	out := make([]models.Subscription, len(list))
	copy(out, list)
	return out
}

// SaveSub creates or updates a subscription.
func SaveSub(name, url string, nodeCount int) (*models.Subscription, error) {
	subsMu.Lock()
	defer subsMu.Unlock()

	list, err := loadSubsUnlocked()
	if err != nil {
		return nil, err
	}
	id := URLToID(url)
	now := time.Now()

	for i := range list {
		if list[i].ID == id {
			// Preserve a user-edited subscription name on re-import/refresh.
			// A derived name is only used when the stored name is still empty.
			if strings.TrimSpace(list[i].Name) == "" && name != "" {
				list[i].Name = name
			}
			list[i].URL = url
			list[i].LastFetched = now
			list[i].NodeCount = nodeCount
			if err := saveSubsUnlocked(list); err != nil {
				return nil, err
			}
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
	if err := saveSubsUnlocked(list); err != nil {
		return nil, err
	}
	return &sub, nil
}

// DeleteSub removes a subscription.
func DeleteSub(id string) error {
	subsMu.Lock()
	defer subsMu.Unlock()
	list, err := loadSubsUnlocked()
	if err != nil {
		return err
	}
	filtered := list[:0]
	for _, s := range list {
		if s.ID != id {
			filtered = append(filtered, s)
		}
	}
	return saveSubsUnlocked(filtered)
}

// GetSub returns a subscription by ID.
func GetSub(id string) *models.Subscription {
	subsMu.Lock()
	defer subsMu.Unlock()
	list, err := loadSubsUnlocked()
	if err != nil {
		list = subs
	}
	for _, s := range list {
		if s.ID == id {
			copy := s
			return &copy
		}
	}
	return nil
}

// UpdateSub updates editable subscription metadata. Empty name keeps the current name.
func UpdateSub(id, name string, refreshInterval int, enabled *bool) (*models.Subscription, error) {
	subsMu.Lock()
	defer subsMu.Unlock()
	list, err := loadSubsUnlocked()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			if name != "" {
				list[i].Name = name
			}
			if refreshInterval >= 0 {
				list[i].RefreshInterval = refreshInterval
			}
			if enabled != nil {
				list[i].Enabled = *enabled
			}
			if err := saveSubsUnlocked(list); err != nil {
				return nil, err
			}
			return &list[i], nil
		}
	}
	return nil, fmt.Errorf("subscription not found")
}

// RenameSub updates a subscription display name.
func RenameSub(id, name string) (*models.Subscription, error) {
	return UpdateSub(id, name, -1, nil)
}

// UpdateSubRefresh updates the LastFetched time.
func UpdateSubRefresh(id string, nodeCount int) error {
	subsMu.Lock()
	defer subsMu.Unlock()
	list, err := loadSubsUnlocked()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == id {
			list[i].LastFetched = time.Now()
			list[i].NodeCount = nodeCount
			return saveSubsUnlocked(list)
		}
	}
	return fmt.Errorf("subscription not found")
}
