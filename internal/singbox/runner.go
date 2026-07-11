package singbox

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"sync"
	"time"
)

var (
	cmd     *exec.Cmd
	port    = 1090
	mu      sync.Mutex
	tmpFile string
)

type NodeConfig struct {
	Protocol string
	Address  string
	Port     int
	UUID     string
	Password string
	Flow     string
	SNI      string
	Network  string
	Path     string
	RealityPubKey  string
	RealityShortID string
}

func Start(nodes []NodeConfig) error {
	mu.Lock()
	defer mu.Unlock()

	// Kill existing if running
	stopLocked()

	p, err := findPort(1090)
	if err != nil { return err }
	port = p

	cfg := buildConfig(port, nodes)
	data, _ := json.MarshalIndent(cfg, "", "  ")

	f, err := os.CreateTemp("", "pp-singbox-*.json")
	if err != nil { return err }
	f.Write(data)
	f.Close()
	tmpFile = f.Name()

	cmd = exec.Command("sing-box", "run", "-c", tmpFile, "--disable-color")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		cmd = nil
		return fmt.Errorf("sing-box start: %w", err)
	}

	// Wait for port
	for i := 0; i < 30; i++ {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 300*time.Millisecond)
		if err == nil { conn.Close(); break }
		time.Sleep(300 * time.Millisecond)
	}

	// Health check
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		cmd.Process.Kill()
		cmd = nil
		return fmt.Errorf("sing-box health check failed: %w", err)
	}
	conn.Close()

	log.Printf("[singbox] SOCKS5 :%d ready, %d outbounds", port, len(nodes))
	return nil
}

func Stop() {
	mu.Lock()
	defer mu.Unlock()
	stopLocked()
}

func stopLocked() {
	if cmd != nil && cmd.Process != nil {
		cmd.Process.Kill()
		cmd.Wait()
		cmd = nil
	}
	if tmpFile != "" {
		os.Remove(tmpFile)
		tmpFile = ""
	}
}

func Port() int { return port }

func findPort(start int) (int, error) {
	for p := start; p < start+100; p++ {
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil { l.Close(); return p, nil }
	}
	return 0, fmt.Errorf("no free port")
}

func buildConfig(socksPort int, nodes []NodeConfig) map[string]interface{} {
	var outbounds []map[string]interface{}
	for i, n := range nodes {
		if n.Protocol != "vless" && n.Protocol != "trojan" && n.Protocol != "vmess" { continue }
		ob := map[string]interface{}{
			"type": n.Protocol, "tag": fmt.Sprintf("%s-%d", n.Protocol, i),
			"server": n.Address, "server_port": n.Port,
		}
		switch n.Protocol {
		case "vless": ob["uuid"] = n.UUID; ob["flow"] = n.Flow
		case "trojan": ob["password"] = n.Password
		}
		sni := n.SNI; if sni == "" { sni = n.Address }
		ob["tls"] = map[string]interface{}{"enabled": true, "server_name": sni, "insecure": true}
		if n.RealityPubKey != "" {
			ob["tls"].(map[string]interface{})["reality"] = map[string]interface{}{"enabled": true, "public_key": n.RealityPubKey, "short_id": n.RealityShortID}
			ob["tls"].(map[string]interface{})["utls"] = map[string]interface{}{"enabled": true, "fingerprint": "chrome"}
		}
		outbounds = append(outbounds, ob)
	}
	outbounds = append(outbounds, map[string]interface{}{"type": "direct", "tag": "direct"})
	return map[string]interface{}{
		"inbounds": []map[string]interface{}{{"type": "socks", "tag": "socks-in", "listen": "127.0.0.1", "listen_port": socksPort}},
		"outbounds": outbounds,
	}
}
