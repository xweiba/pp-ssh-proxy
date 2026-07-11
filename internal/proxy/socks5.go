package proxy

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
)

const (
	socks5Version = 0x05
	socks5AuthNone = 0x00
	socks5AuthUserPass = 0x02
	socks5AuthNoAcceptable = 0xFF
	socks5CmdConnect = 0x01
	socks5AtypIPv4 = 0x01
	socks5AtypDomain = 0x03
	socks5AtypIPv6 = 0x04
	socks5RepSuccess = 0x00
	socks5RepGeneralFail = 0x01
	socks5RepCmdNotSupported = 0x07
)

func handleSOCKS5(conn net.Conn, dialer Dialer, auth *Auth) (in, out int64, trackerID string) {
	// 1. Handshake
	if err := socks5Handshake(conn, auth); err != nil {
		log.Printf("[socks5] handshake error: %v", err)
		return
	}

	// 2. Read CONNECT request
	targetAddr, err := socks5ReadRequest(conn)
	if err != nil {
		log.Printf("[socks5] request error: %v", err)
		return
	}

	// 3. Dial target through Smart Router
	remote, err := dialer.Dial("tcp", targetAddr)
	if err != nil {
		log.Printf("[socks5] dial %s error: %v", targetAddr, err)
		socks5SendReply(conn, socks5RepGeneralFail, "0.0.0.0:0")
		return
	}
	defer remote.Close()

	// Get actual route used
	nodeID, nodeName := "auto", "智能路由"
	if nr, ok := dialer.(interface{ GetLastNode() (string, string) }); ok {
		nodeID, nodeName = nr.GetLastNode()
	}
	trackerID = GetTracker().Begin(targetAddr, nodeID, nodeName, true)
	GetTracker().AddAttempt(trackerID, nodeID, nodeName, 0, true)
	// Copy route log from Smart Router
	if rl, ok := dialer.(interface{ GetRouteLog() []struct{ Node, NodeName string; Success bool; Error string } }); ok {
		for _, step := range rl.GetRouteLog() {
			GetTracker().AddAttempt(trackerID, step.Node, step.NodeName, 0, step.Success)
		}
	}

	// 4. Send success reply
	if err := socks5SendReply(conn, socks5RepSuccess, "0.0.0.0:0"); err != nil {
		return
	}

	log.Printf("[socks5] tunnel: %s -> %s", conn.RemoteAddr(), targetAddr)

	// 5. Relay
	in, out = relay(conn, remote)
	return
}

func socks5Handshake(conn net.Conn, auth *Auth) error {
	buf := make([]byte, 258)
	n, err := io.ReadAtLeast(conn, buf, 2)
	if err != nil {
		return fmt.Errorf("read header: %w", err)
	}
	if buf[0] != socks5Version {
		return fmt.Errorf("bad version: %d", buf[0])
	}

	nmethods := int(buf[1])
	if n+1 < 2+nmethods {
		if _, err := io.ReadFull(conn, buf[n:2+nmethods]); err != nil {
			return fmt.Errorf("read methods: %w", err)
		}
	}

	// If auth is configured, require username/password
	if auth != nil && auth.User != "" {
		// Tell client we want username/password auth
		if _, err := conn.Write([]byte{socks5Version, socks5AuthUserPass}); err != nil {
			return fmt.Errorf("write auth method: %w", err)
		}

		// Read auth sub-negotiation
		if err := socks5AuthUserPassword(conn, auth); err != nil {
			return err
		}
	} else {
		// No auth
		if _, err := conn.Write([]byte{socks5Version, socks5AuthNone}); err != nil {
			return fmt.Errorf("write auth method: %w", err)
		}
	}

	return nil
}

func socks5AuthUserPassword(conn net.Conn, auth *Auth) error {
	// Read: VER | ULEN | UNAME | PLEN | PASSWD
	buf := make([]byte, 2)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return fmt.Errorf("read auth version: %w", err)
	}
	if buf[0] != 0x01 {
		return fmt.Errorf("bad auth version: %d", buf[0])
	}

	ulen := int(buf[1])
	userBuf := make([]byte, ulen)
	if _, err := io.ReadFull(conn, userBuf); err != nil {
		return fmt.Errorf("read username: %w", err)
	}

	plenBuf := make([]byte, 1)
	if _, err := io.ReadFull(conn, plenBuf); err != nil {
		return fmt.Errorf("read password len: %w", err)
	}

	passBuf := make([]byte, int(plenBuf[0]))
	if _, err := io.ReadFull(conn, passBuf); err != nil {
		return fmt.Errorf("read password: %w", err)
	}

	username := string(userBuf)
	password := string(passBuf)

	if username != auth.User || password != auth.Pass {
		conn.Write([]byte{0x01, 0x01}) // auth failed
		return fmt.Errorf("auth failed for user %s", username)
	}

	conn.Write([]byte{0x01, 0x00}) // auth success
	return nil
}

func socks5ReadRequest(conn net.Conn) (string, error) {
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return "", fmt.Errorf("read request: %w", err)
	}
	if buf[0] != socks5Version {
		return "", fmt.Errorf("bad version: %d", buf[0])
	}
	if buf[1] != socks5CmdConnect {
		socks5SendReply(conn, socks5RepCmdNotSupported, "0.0.0.0:0")
		return "", fmt.Errorf("unsupported cmd: %d", buf[1])
	}

	var host string

	switch buf[3] {
	case socks5AtypIPv4:
		addr := make([]byte, 4)
		if _, err := io.ReadFull(conn, addr); err != nil {
			return "", err
		}
		host = net.IP(addr).String()

	case socks5AtypDomain:
		dl := make([]byte, 1)
		if _, err := io.ReadFull(conn, dl); err != nil {
			return "", err
		}
		domain := make([]byte, dl[0])
		if _, err := io.ReadFull(conn, domain); err != nil {
			return "", err
		}
		host = string(domain)

	case socks5AtypIPv6:
		addr := make([]byte, 16)
		if _, err := io.ReadFull(conn, addr); err != nil {
			return "", err
		}
		host = net.IP(addr).String()

	default:
		socks5SendReply(conn, socks5RepGeneralFail, "0.0.0.0:0")
		return "", fmt.Errorf("bad atype: %d", buf[3])
	}

	portBytes := make([]byte, 2)
	if _, err := io.ReadFull(conn, portBytes); err != nil {
		return "", err
	}
	port := binary.BigEndian.Uint16(portBytes)

	return fmt.Sprintf("%s:%d", host, port), nil
}

func socks5SendReply(conn net.Conn, rep byte, bindAddr string) error {
	host, portStr, _ := net.SplitHostPort(bindAddr)
	ip := net.ParseIP(host)
	if ip == nil {
		ip = net.IPv4(0, 0, 0, 0)
	}

	port, _ := net.LookupPort("tcp", portStr)
	if port == 0 {
		port = 0
	}

	var atyp byte
	var addr []byte
	if ip4 := ip.To4(); ip4 != nil {
		atyp = socks5AtypIPv4
		addr = ip4
	} else {
		atyp = socks5AtypIPv6
		addr = ip
	}

	reply := make([]byte, 6+len(addr))
	reply[0] = socks5Version
	reply[1] = rep
	reply[2] = 0x00
	reply[3] = atyp
	copy(reply[4:], addr)
	binary.BigEndian.PutUint16(reply[4+len(addr):], uint16(port))

	_, err := conn.Write(reply)
	return err
}
