package main

import (
	"context"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"ssh-proxy/internal/api"
	"ssh-proxy/internal/buildfeatures"
	"ssh-proxy/internal/config"
	"ssh-proxy/internal/logger"
	"ssh-proxy/internal/manager"
	"ssh-proxy/internal/models"
	"ssh-proxy/internal/subscription"
)

//go:embed web/dist/*
var embeddedFrontend embed.FS

// version is set at build time via -ldflags.
var version = "1.0.0"

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	if err := logger.Init(); err != nil {
		log.Printf("Warning: could not init file logs: %v", err)
	}
	api.Version = version
	logBuildFeatures()

	// Handle --version / -v
	if len(os.Args) > 1 && (os.Args[1] == "-v" || os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Printf("PP-Proxy v%s\n", version)
		os.Exit(0)
	}

	// Load or init config
	cfgPath, _ := config.Path()
	cfg, isNew, err := config.LoadOrInit()
	if err != nil {
		log.Printf("Warning: could not load config: %v", err)
		cfg = &models.ConfigFile{
			Servers: []models.Server{},
			Proxies: []models.ProxyConfig{},
		}
	}

	if isNew {
		log.Printf("New config created at %s", cfgPath)
	}
	log.Printf("Password: %s (delete %s/password to reset)", config.ReadPassword(), config.DisplayDir())

	// Create proxy manager
	pm := manager.New()

	// Set up router (with auth middleware)
	router := api.NewRouter(pm, cfg)

	// Serve frontend (embedded or dev fallback)
	frontendFS, _ := fs.Sub(embeddedFrontend, "web/dist")
	api.ServeFrontend(router, frontendFS)

	// Auto-start enabled proxies
	// Load route overrides into smart router

	// Load route overrides for smart routing
	loadOverridesFromFile(cfg)
	autoStart(pm, cfg)

	refreshCtx, stopRefresh := context.WithCancel(context.Background())
	subscription.StartAutoRefresh(refreshCtx, cfg)

	// Find an available port, starting from configured WebPort
	port := cfg.WebPort
	if port == 0 {
		port = 8080
	}
	if envPort := os.Getenv("PORT"); envPort != "" {
		fmt.Sscanf(envPort, "%d", &port)
	}

	// Try ports until we find a free one
	actualPort := findAvailablePort(port, cfg)
	if actualPort != port {
		log.Printf("Port %d occupied, using port %d instead", port, actualPort)
	}

	// Save the actual port to config
	if cfg.WebPort != actualPort {
		cfg.WebPort = actualPort
		config.Save(cfg)
	}

	portStr := fmt.Sprintf("%d", actualPort)
	log.Printf("PP-Proxy v%s → http://localhost:%s", version, portStr)
	log.Printf("Config: %s", cfgPath)

	addr := fmt.Sprintf(":%d", actualPort)
	url := fmt.Sprintf("http://localhost:%d", actualPort)

	srv := &http.Server{Addr: addr, Handler: router}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	// Auto-open browser after a short delay
	if os.Getenv("NO_BROWSER") == "" && cfg.BrowserOpen {
		go func() {
			time.Sleep(800 * time.Millisecond)
			openBrowser(url)
		}()
	}

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down...")
	stopRefresh()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("shutdown error: %v", err)
	}
	pm.Shutdown()

	log.Println("Goodbye!")
}

func logBuildFeatures() {
	summary := buildfeatures.Summary()
	log.Printf("Build features: %s", summary)
	logger.App().Printf("[build] %s", summary)
	logger.Proxy().Printf("[build] %s", summary)
	missing := buildfeatures.MissingRuntimeTags()
	if len(missing) == 0 {
		return
	}
	warning := fmt.Sprintf("binary missing Go build tags %s; protocol transports require %s (uTLS/Reality, V2Ray gRPC, and V2Ray QUIC). Restart with: go run -tags \"%s\" .", strings.Join(missing, ","), buildfeatures.TagsArg(), buildfeatures.TagsArg())
	log.Printf("WARNING: %s", warning)
	logger.App().Printf("[build] warning=%q", warning)
	logger.Proxy().Printf("[build] warning=%q", warning)
}

// findAvailablePort tries to find a free port starting from basePort.
// If basePort is occupied by another instance of our service, returns it (reuse).
// If occupied by something else, tries basePort+1, +2, ... up to +20.
func findAvailablePort(basePort int, cfg *models.ConfigFile) int {
	for offset := 0; offset <= 20; offset++ {
		port := basePort + offset
		addr := fmt.Sprintf("127.0.0.1:%d", port)

		conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
		if err != nil {
			// Port is free
			return port
		}
		conn.Close()

		// Port is occupied — check if it's our service
		if isOurService(port, cfg) {
			log.Printf("Port %d already running our service, reusing", port)
			return port
		}

		log.Printf("Port %d occupied by other service, trying next", port)
	}
	return basePort // fallback
}

func isOurService(port int, cfg *models.ConfigFile) bool {
	url := fmt.Sprintf("http://127.0.0.1:%d/api/version", port)
	resp, err := http.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return false
	}
	body, _ := io.ReadAll(resp.Body)
	// Check if response contains our service ID
	return strings.Contains(string(body), cfg.JWTSecret[:16])
}

func portInUse(port string) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 500*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func isAddrInUse(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "address already in use") ||
		strings.Contains(err.Error(), "bind: address already in use"))
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		log.Printf("Please open %s in your browser", url)
		return
	}
	if err := cmd.Start(); err != nil {
		log.Printf("Failed to open browser: %v", err)
		log.Printf("Please open %s manually", url)
	}
}

func loadOverridesFromFile(cfg *models.ConfigFile) {
	// This is handled in the manager when proxies start
}

func autoStart(pm *manager.ProxyManager, cfg *models.ConfigFile) {
	if cfg.SmartProxy.Enabled {
		if cfg.SmartProxy.Port == 0 {
			cfg.SmartProxy.Port = 1080
		}
		if cfg.SmartProxy.Type == "" {
			cfg.SmartProxy.Type = "socks5"
		}
		proxyCfg := &models.ProxyConfig{
			ID:        "_smart_",
			Name:      "Smart Proxy",
			Type:      models.ProxyType(cfg.SmartProxy.Type),
			LocalPort: cfg.SmartProxy.Port,
			LanAccess: cfg.SmartProxy.LanAccess,
			AuthUser:  cfg.SmartProxy.AuthUser,
			AuthPass:  cfg.SmartProxy.AuthPass,
			Hops:      []models.Hop{},
		}
		log.Printf("Auto-starting smart proxy on port %d", proxyCfg.LocalPort)
		if err := pm.Start(proxyCfg, cfg); err != nil {
			log.Printf("Failed to auto-start smart proxy: %v", err)
		}
	}

	for i := range cfg.Proxies {
		p := &cfg.Proxies[i]
		if !p.Enabled {
			continue
		}
		log.Printf("Auto-starting proxy: %s (port %d)", p.Name, p.LocalPort)
		if err := pm.Start(p, cfg); err != nil {
			log.Printf("Failed to auto-start %s: %v", p.Name, err)
		}
	}
}
