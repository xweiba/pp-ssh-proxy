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
	configDir   = ".ssh-proxy"
	configFile  = "config.json"
	passwordFile = "password"
	defaultPass  = "admin"
)

var (
	mu    sync.RWMutex
	state models.ConfigFile
)

// Path returns the full path to the config file.
func Path() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	return filepath.Join(home, configDir, configFile), nil
}

func dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	return filepath.Join(home, configDir), nil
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
			state = models.ConfigFile{
				Servers: []models.Server{},
				Proxies: []models.ProxyConfig{},
			}
			return &state, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	if state.Servers == nil {
		state.Servers = []models.Server{}
	}
	if state.Proxies == nil {
		state.Proxies = []models.ProxyConfig{}
	}

	return &state, nil
}

// passwordPath returns the path to the password file.
func passwordPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, configDir, passwordFile), nil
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
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = randomHex(32)
		isNew = true
	}
	if cfg.WebPort == 0 {
		cfg.WebPort = 8080
		isNew = true
	}
	if isNew {
		cfg.AuthEnabled = false
		cfg.BrowserOpen = true // default: no password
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

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Save writes the config to disk.
func Save(cfg *models.ConfigFile) error {
	mu.Lock()
	defer mu.Unlock()

	cfgDir, err := dir()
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
