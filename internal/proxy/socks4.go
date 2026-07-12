package proxy

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
)

const (
	socks4Version       = 0x04
	socks4CmdConnect    = 0x01
	socks4ReplyGranted  = 0x5A
	socks4ReplyRejected = 0x5B
	socks4ReplyNoIdent  = 0x5C
	socks4ReplyBadID    = 0x5D
)

func handleSOCKS4(conn net.Conn, dialer Dialer, onBytes byteUpdateFunc) (trackerID string) {
	targetAddr, err := socks4ReadRequest(conn)
	if err != nil {
		log.Printf("[socks4] request error: %v", err)
		return trackerID
	}

	// SOCKS4a: if the IP starts with 0.0.0.x (x != 0), it's a domain name.
	trackerID = beginTrackedConnection(targetAddr)
	remote, err := dialWithSession(dialer, trackerID, "tcp", targetAddr)
	syncRouteTrace(dialer, trackerID)
	if err != nil {
		log.Printf("[socks4] session=%s dial %s error: %v", trackerID, targetAddr, err)
		socks4SendReply(conn, socks4ReplyRejected, "0.0.0.0:0")
		return trackerID
	}
	defer remote.Close()

	if err := socks4SendReply(conn, socks4ReplyGranted, "0.0.0.0:0"); err != nil {
		return trackerID
	}

	log.Printf("[socks4] tunnel: %s -> %s", conn.RemoteAddr(), targetAddr)
	relayTracked(conn, remote, trackerID, onBytes)
	return trackerID
}

func socks4ReadRequest(conn net.Conn) (string, error) {
	// SOCKS4 request: VN(1) | CD(1) | DSTPORT(2) | DSTIP(4) | USERID(null-term) | [DOMAIN(null-term) if SOCKS4a]
	header := make([]byte, 8)
	if _, err := io.ReadFull(conn, header); err != nil {
		return "", fmt.Errorf("read header: %w", err)
	}

	if header[0] != socks4Version {
		return "", fmt.Errorf("bad version: %d", header[0])
	}
	if header[1] != socks4CmdConnect {
		socks4SendReply(conn, socks4ReplyRejected, "0.0.0.0:0")
		return "", fmt.Errorf("unsupported cmd: %d", header[1])
	}

	port := binary.BigEndian.Uint16(header[2:4])
	ip := net.IP(header[4:8])

	// Read user ID (null-terminated)
	if _, err := socks4ReadNullString(conn); err != nil {
		return "", err
	}

	var host string

	// SOCKS4a detection: IP 0.0.0.x where x != 0 means domain name follows
	if ip[0] == 0 && ip[1] == 0 && ip[2] == 0 && ip[3] != 0 {
		domain, err := socks4ReadNullString(conn)
		if err != nil {
			return "", fmt.Errorf("read domain: %w", err)
		}
		host = domain
	} else {
		host = ip.String()
	}

	return fmt.Sprintf("%s:%d", host, port), nil
}

func socks4ReadNullString(conn net.Conn) (string, error) {
	var bytes []byte
	buf := make([]byte, 1)
	for {
		if _, err := io.ReadFull(conn, buf); err != nil {
			return "", err
		}
		if buf[0] == 0 {
			break
		}
		bytes = append(bytes, buf[0])
	}
	return string(bytes), nil
}

func socks4SendReply(conn net.Conn, code byte, bindAddr string) error {
	host, portStr, _ := net.SplitHostPort(bindAddr)
	ip := net.ParseIP(host)
	if ip == nil {
		ip = net.IPv4(0, 0, 0, 0)
	}
	ip4 := ip.To4()
	if ip4 == nil {
		ip4 = net.IPv4(0, 0, 0, 0).To4()
	}

	port, _ := net.LookupPort("tcp", portStr)
	if port == 0 {
		port = 0
	}

	reply := make([]byte, 8)
	reply[0] = 0x00 // VN (0 in reply)
	reply[1] = code // CD
	binary.BigEndian.PutUint16(reply[2:4], uint16(port))
	copy(reply[4:8], ip4)

	_, err := conn.Write(reply)
	return err
}
