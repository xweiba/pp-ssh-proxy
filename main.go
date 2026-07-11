package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"ssh-proxy/internal/api"
	"ssh-proxy/internal/config"
	"ssh-proxy/internal/manager"
	"ssh-proxy/internal/models"
)

//go:embed web/dist/*
var embeddedFrontend embed.FS

// version is set at build time via -ldflags.
var version = "1.0.0"

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	api.Version = version

	// Handle --version / -v
	if len(os.Args) > 1 && (os.Args[1] == "-v" || os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Printf("PP-SSH Proxy v%s\n", version)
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
	log.Printf("Password: %s (delete ~/.ssh-proxy/password to reset)", config.ReadPassword())

	// Create proxy manager
	pm := manager.New()

	// Set up router (with auth middleware)
	router := api.NewRouter(pm, cfg)

	// Serve frontend (embedded or dev fallback)
	frontendFS, _ := fs.Sub(embeddedFrontend, "web/dist")
	api.ServeFrontend(router, frontendFS)

	// Auto-start enabled proxies
	autoStart(pm, cfg)

	// Start HTTP server
	port := "8080"
	if p := os.Getenv("PORT"); p != "" {
		port = p
	}

	log.Printf("PP-SSH Proxy v%s → http://localhost:%s", version, port)
	log.Printf("Config: %s", cfgPath)

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: router,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	// Auto-open browser after a short delay (unless NO_BROWSER env is set)
	if os.Getenv("NO_BROWSER") == "" {
		go func() {
			time.Sleep(800 * time.Millisecond)
			url := fmt.Sprintf("http://localhost:%s", port)
			openBrowser(url)
		}()
	}

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down...")
	pm.Shutdown()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("shutdown error: %v", err)
	}

	log.Println("Goodbye!")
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

func autoStart(pm *manager.ProxyManager, cfg *models.ConfigFile) {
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