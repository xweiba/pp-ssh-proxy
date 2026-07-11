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
	cmd    *exec.Cmd
	port   = 1090
	mu     sync.Mutex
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
}

func Start(nodes []NodeConfig) error {
	mu.Lock()
	defer mu.Unlock()
	if cmd != nil { return nil }

	p, err := findPort(1090)
	if err != nil { return err }
	port = p

	cfg := buildConfig(port, nodes)
	data, _ := json.MarshalIndent(cfg, "", "  ")
	
	tmpFile, err := os.CreateTemp("", "sing-box-*.json")
	if err != nil { return err }
	tmpFile.Write(data)
	tmpFile.Close()

	cmd = exec.Command("sing-box", "run", "-c", tmpFile.Name())
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		cmd = nil
		return fmt.Errorf("sing-box start: %w", err)
	}

	// Wait for it to be ready
	for i := 0; i < 20; i++ {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 500*time.Millisecond)
		if err == nil { conn.Close(); break }
		time.Sleep(500 * time.Millisecond)
	}

	log.Printf("[sing-box] started SOCKS5 on 127.0.0.1:%d with %d nodes", port, len(nodes))
	return nil
}

func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		cmd.Process.Kill()
		cmd = nil
	}
}

func Port() int { return port }

func Dial(network, addr string) (net.Conn, error) {
	return net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
}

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
			"type": n.Protocol,
			"tag":  fmt.Sprintf("%s-%d", n.Protocol, i),
		}
		ob["server"] = n.Address
		ob["server_port"] = n.Port

		switch n.Protocol {
		case "vless":
			ob["uuid"] = n.UUID
			ob["flow"] = n.Flow
		case "trojan":
			ob["password"] = n.Password
		case "shadowsocks":
			ob["method"] = n.Flow
			ob["password"] = n.Password
		}
		// Add TLS for vless/trojan/vmess
		if n.Protocol == "vless" || n.Protocol == "trojan" || n.Protocol == "vmess" {
			sni := n.SNI
			if sni == "" { sni = n.Address }
			tlsCfg := map[string]interface{}{"enabled": true, "server_name": sni, "insecure": true}
			if n.Protocol == "vless" && n.Flow != "" {
				// Only add reality if the node has flow set
				if n.Flow != "" {
					tlsCfg["reality"] = map[string]interface{}{"enabled": true}
					tlsCfg["utls"] = map[string]interface{}{"enabled": true, "fingerprint": "chrome"}
				}
			}
			ob["tls"] = tlsCfg
		}
		outbounds = append(outbounds, ob)
	}
	outbounds = append(outbounds, map[string]interface{}{"type": "direct", "tag": "direct"})
	return map[string]interface{}{"inbounds": []map[string]interface{}{{
		"type": "socks", "tag": "socks-in",
		"listen": "127.0.0.1", "listen_port": socksPort,
	}}, "outbounds": outbounds}
}
// HealthCheck pings the SOCKS5 port and restarts if needed.
func HealthCheck() {
	if cmd == nil { return }
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		log.Printf("[singbox] health check failed, restarting...")
		Stop()
		// Will be restarted on next smart proxy start
		return
	}
	conn.Close()
}
