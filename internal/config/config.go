package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ssh-proxy/internal/models"

	"github.com/google/uuid"
)

const (
	// AppDirName is the per-user runtime data directory name.
	// Keep all code paths deriving from Dir()/FilePath() so a future rename is one-line.
	AppDirName   = ".pp-proxy"
	configFile   = "config.json"
	passwordFile = "password"
	defaultPass  = "admin"
)

var (
	mu    sync.RWMutex
	state models.ConfigFile
)

// Path returns the full path to the config file.
func Path() (string, error) {
	return FilePath(configFile)
}

// Dir returns the per-user runtime data directory.
func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	return filepath.Join(home, AppDirName), nil
}

// FilePath returns a path under the per-user runtime data directory.
func FilePath(elem ...string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	parts := append([]string{dir}, elem...)
	return filepath.Join(parts...), nil
}

// DisplayDir returns the user-facing shorthand for Dir().
func DisplayDir() string {
	return "~/" + AppDirName
}

// Load reads the config file from disk.
func Load() (*models.ConfigFile, error) {
	mu.Lock()
	defer mu.Unlock()

	cfgPath, err := Path()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			state = models.ConfigFile{}
			normalize(&state)
			return &state, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	normalize(&state)

	return &state, nil
}

// passwordPath returns the path to the password file.
func passwordPath() (string, error) {
	return FilePath(passwordFile)
}

// ReadPassword reads the password from the password file.
// If the file doesn't exist or is empty, returns the default password.
func ReadPassword() string {
	pp, err := passwordPath()
	if err != nil {
		return defaultPass
	}
	data, err := os.ReadFile(pp)
	if err != nil || len(data) == 0 {
		return defaultPass
	}
	// Trim newlines/spaces
	p := string(data)
	for len(p) > 0 && (p[len(p)-1] == '\n' || p[len(p)-1] == '\r' || p[len(p)-1] == ' ') {
		p = p[:len(p)-1]
	}
	if p == "" {
		return defaultPass
	}
	return p
}

// WritePassword saves the password to the password file.
func WritePassword(pass string) error {
	pp, err := passwordPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(pp)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return os.WriteFile(pp, []byte(pass+"\n"), 0600)
}

// ResetPassword deletes the password file, restoring the default password.
func ResetPassword() error {
	pp, err := passwordPath()
	if err != nil {
		return err
	}
	os.Remove(pp)
	return nil
}

// LoadOrInit reads config or creates a new one with defaults.
func LoadOrInit() (*models.ConfigFile, bool, error) {
	cfg, err := Load()
	if err != nil {
		return nil, false, err
	}

	isNew := false
	changed := false
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = randomHex(32)
		cfg.AuthEnabled = false
		cfg.BrowserOpen = true // first-run default: no password
		isNew = true
		changed = true
	}
	if cfg.WebPort == 0 {
		cfg.WebPort = 8080
		changed = true
	}
	if ensureSubscriptionDefaults(cfg) {
		changed = true
	}
	if ensureSmartRoutingDefaults(cfg) {
		changed = true
	}
	if changed {
		if err := Save(cfg); err != nil {
			return nil, false, err
		}
	}

	return cfg, isNew, nil
}

// CheckPassword validates the password.
func CheckPassword(pass string) bool {
	return ReadPassword() == pass
}

// ChangePassword updates the password (requires old password verification).
func ChangePassword(oldPass, newPass string) error {
	if ReadPassword() != oldPass {
		return fmt.Errorf("当前密码不正确")
	}
	return WritePassword(newPass)
}

// DefaultExcludeNameKeywords returns the default blacklist used for subscription node names.
func DefaultExcludeNameKeywords() []string {
	return []string{
		"剩余", "流量", "将在", "恢复", "过期", "到期", "失效", "不可用",
		"维护", "官网", "订阅", "公告", "客服", "test", "测试",
	}
}

func normalize(cfg *models.ConfigFile) {
	if cfg.Servers == nil {
		cfg.Servers = []models.Server{}
	}
	if cfg.Proxies == nil {
		cfg.Proxies = []models.ProxyConfig{}
	}
	if cfg.RouteRules == nil {
		cfg.RouteRules = []models.RouteRuleGroup{}
	}
	ensureSubscriptionDefaults(cfg)
	ensureSmartRoutingDefaults(cfg)
}

func ensureSubscriptionDefaults(cfg *models.ConfigFile) bool {
	if len(cfg.Subscription.ExcludeNameKeywords) > 0 {
		return false
	}
	cfg.Subscription.ExcludeNameKeywords = DefaultExcludeNameKeywords()
	return true
}

func DefaultSmartRoutingConfig() models.SmartRoutingConfig {
	return models.SmartRoutingConfig{
		Mode:                       "best_experience",
		DirectFirstWindowMs:        300,
		DirectFirstMaxWindowMs:     500,
		BackgroundProbeEnabled:     true,
		BackgroundProbeAllNodes:    true,
		QuickProbeCount:            10,
		GlobalProbeConcurrency:     8,
		DomainProbeCooldownMinutes: 10,
		NodeCooldownMinutes:        60,
		DecisionTraceEnabled:       true,
		LoadBalanceEnabled:         true,
		LoadBalanceWindowMinutes:   30,
		LoadBalancePenaltyMs:       250,
	}
}

func ensureSmartRoutingDefaults(cfg *models.ConfigFile) bool {
	changed := false
	defaults := DefaultSmartRoutingConfig()
	if cfg.SmartRouting.Mode == "" {
		cfg.SmartRouting.Mode = defaults.Mode
		changed = true
	}
	if cfg.SmartRouting.DirectFirstWindowMs <= 0 {
		cfg.SmartRouting.DirectFirstWindowMs = defaults.DirectFirstWindowMs
		changed = true
	}
	if cfg.SmartRouting.DirectFirstMaxWindowMs <= 0 {
		cfg.SmartRouting.DirectFirstMaxWindowMs = defaults.DirectFirstMaxWindowMs
		changed = true
	}
	if cfg.SmartRouting.QuickProbeCount <= 0 {
		cfg.SmartRouting.QuickProbeCount = defaults.QuickProbeCount
		changed = true
	}
	if cfg.SmartRouting.GlobalProbeConcurrency <= 0 {
		cfg.SmartRouting.GlobalProbeConcurrency = defaults.GlobalProbeConcurrency
		changed = true
	}
	if cfg.SmartRouting.DomainProbeCooldownMinutes <= 0 {
		cfg.SmartRouting.DomainProbeCooldownMinutes = defaults.DomainProbeCooldownMinutes
		changed = true
	}
	if cfg.SmartRouting.NodeCooldownMinutes <= 0 {
		cfg.SmartRouting.NodeCooldownMinutes = defaults.NodeCooldownMinutes
		changed = true
	}
	if cfg.SmartRouting.LoadBalanceWindowMinutes <= 0 {
		cfg.SmartRouting.LoadBalanceWindowMinutes = defaults.LoadBalanceWindowMinutes
		changed = true
	}
	if cfg.SmartRouting.LoadBalancePenaltyMs <= 0 {
		cfg.SmartRouting.LoadBalancePenaltyMs = defaults.LoadBalancePenaltyMs
		changed = true
	}
	// bool zero values cannot distinguish missing from explicit false; keep the
	// unpublished default enabled by normalizing only empty configs.
	if !cfg.SmartRouting.BackgroundProbeEnabled && !cfg.SmartRouting.BackgroundProbeAllNodes && !cfg.SmartRouting.DecisionTraceEnabled {
		cfg.SmartRouting.BackgroundProbeEnabled = defaults.BackgroundProbeEnabled
		cfg.SmartRouting.BackgroundProbeAllNodes = defaults.BackgroundProbeAllNodes
		cfg.SmartRouting.DecisionTraceEnabled = defaults.DecisionTraceEnabled
		cfg.SmartRouting.LoadBalanceEnabled = defaults.LoadBalanceEnabled
		changed = true
	}
	if !cfg.SmartRouting.LoadBalanceEnabled && cfg.SmartRouting.LoadBalanceWindowMinutes == defaults.LoadBalanceWindowMinutes && cfg.SmartRouting.LoadBalancePenaltyMs == defaults.LoadBalancePenaltyMs {
		cfg.SmartRouting.LoadBalanceEnabled = defaults.LoadBalanceEnabled
		changed = true
	}
	return changed
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Save writes the config to disk.
func Save(cfg *models.ConfigFile) error {
	normalize(cfg)
	mu.Lock()
	defer mu.Unlock()

	cfgDir, err := Dir()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(cfgDir, 0700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	cfgPath, err := Path()
	if err != nil {
		return err
	}

	state = *cfg

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	if err := os.WriteFile(cfgPath, data, 0600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	return nil
}

// --- Server CRUD helpers (operate on in-memory state, call Save to persist) ---

func AddServer(cfg *models.ConfigFile, s *models.Server) {
	now := time.Now()
	s.ID = uuid.New().String()
	s.CreatedAt = now
	s.UpdatedAt = now
	if s.Port == 0 {
		s.Port = 22
	}
	if s.AuthMethod == "" {
		s.AuthMethod = "password"
	}
	cfg.Servers = append(cfg.Servers, *s)
}

func UpdateServer(cfg *models.ConfigFile, s *models.Server) bool {
	for i := range cfg.Servers {
		if cfg.Servers[i].ID == s.ID {
			s.UpdatedAt = time.Now()
			s.CreatedAt = cfg.Servers[i].CreatedAt
			cfg.Servers[i] = *s
			return true
		}
	}
	return false
}

func DeleteServer(cfg *models.ConfigFile, id string) bool {
	for i := range cfg.Servers {
		if cfg.Servers[i].ID == id {
			cfg.Servers = append(cfg.Servers[:i], cfg.Servers[i+1:]...)
			return true
		}
	}
	return false
}

func GetServer(cfg *models.ConfigFile, id string) *models.Server {
	for i := range cfg.Servers {
		if cfg.Servers[i].ID == id {
			return &cfg.Servers[i]
		}
	}
	return nil
}

// --- Proxy CRUD helpers ---

func AddProxy(cfg *models.ConfigFile, p *models.ProxyConfig) {
	now := time.Now()
	p.ID = uuid.New().String()
	p.CreatedAt = now
	p.UpdatedAt = now
	if p.LocalPort == 0 {
		p.LocalPort = 1080
	}
	if p.Type == "" {
		p.Type = models.ProxyTypeSOCKS5
	}
	if p.Hops == nil {
		p.Hops = []models.Hop{}
	}
	cfg.Proxies = append(cfg.Proxies, *p)
}

func UpdateProxy(cfg *models.ConfigFile, p *models.ProxyConfig) bool {
	for i := range cfg.Proxies {
		if cfg.Proxies[i].ID == p.ID {
			p.UpdatedAt = time.Now()
			p.CreatedAt = cfg.Proxies[i].CreatedAt
			cfg.Proxies[i] = *p
			return true
		}
	}
	return false
}

func DeleteProxy(cfg *models.ConfigFile, id string) bool {
	for i := range cfg.Proxies {
		if cfg.Proxies[i].ID == id {
			cfg.Proxies = append(cfg.Proxies[:i], cfg.Proxies[i+1:]...)
			return true
		}
	}
	return false
}

func GetProxy(cfg *models.ConfigFile, id string) *models.ProxyConfig {
	for i := range cfg.Proxies {
		if cfg.Proxies[i].ID == id {
			return &cfg.Proxies[i]
		}
	}
	return nil
}
