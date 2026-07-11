package proxy

import (
	"bufio"
	"encoding/base64"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
)

func handleHTTP(conn net.Conn, dialer Dialer, auth *Auth) (in, out int64, trackerID string) {
	reader := bufio.NewReader(conn)

	// Read the HTTP request
	req, err := http.ReadRequest(reader)
	if err != nil {
		log.Printf("[http] read request error: %v", err)
		return
	}

	// Check proxy auth if configured
	if auth != nil && auth.User != "" {
		if !checkHTTPAuth(req, auth) {
			resp := &http.Response{
				StatusCode: http.StatusProxyAuthRequired,
				ProtoMajor: 1,
				ProtoMinor: 1,
				Header:     http.Header{"Proxy-Authenticate": []string{"Basic realm=\"SSH Proxy\""}},
			}
			resp.Write(conn)
			return
		}
	}

	if req.Method == http.MethodConnect {
		// HTTPS tunnel (CONNECT method)
		return handleHTTPConnect(conn, dialer, req)
	}

	// Plain HTTP: forward the request directly
	return handleHTTPDirect(conn, dialer, req, reader)
}

func checkHTTPAuth(req *http.Request, auth *Auth) bool {
	authHeader := req.Header.Get("Proxy-Authorization")
	if authHeader == "" {
		return false
	}

	if !strings.HasPrefix(authHeader, "Basic ") {
		return false
	}

	payload, err := base64.StdEncoding.DecodeString(authHeader[6:])
	if err != nil {
		return false
	}

	parts := strings.SplitN(string(payload), ":", 2)
	if len(parts) != 2 {
		return false
	}

	return parts[0] == auth.User && parts[1] == auth.Pass
}

func handleHTTPConnect(conn net.Conn, dialer Dialer, req *http.Request) (in, out int64, trackerID string) {
	targetAddr := req.URL.Host
	if !strings.Contains(targetAddr, ":") {
		targetAddr += ":443"
	}

	remote, err := dialer.Dial("tcp", targetAddr)
	if err != nil {
		log.Printf("[http] dial %s error: %v", targetAddr, err)
		conn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return
	}
	defer remote.Close()

	// Tell client the tunnel is established
	conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	log.Printf("[http] tunnel: %s -> %s", conn.RemoteAddr(), targetAddr)
	in, out = relay(conn, remote); return
}

func handleHTTPDirect(conn net.Conn, dialer Dialer, req *http.Request, reader *bufio.Reader) (in, out int64, trackerID string) {
	// Determine target host:port
	targetAddr := req.URL.Host
	if !strings.Contains(targetAddr, ":") {
		targetAddr += ":80"
	}
	// If URL has no host (absolute path), use Host header
	if targetAddr == ":80" || targetAddr == "" {
		targetAddr = req.Host
		if !strings.Contains(targetAddr, ":") {
			targetAddr += ":80"
		}
	}

	remote, err := dialer.Dial("tcp", targetAddr)
	if err != nil {
		log.Printf("[http] dial %s error: %v", targetAddr, err)
		conn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return
	}
	defer remote.Close()

	// Write the request to the remote server
	req.Write(remote)

	log.Printf("[http] forward: %s -> %s %s", conn.RemoteAddr(), req.Method, req.URL.String())

	// Copy response back
	out, _ = io.Copy(conn, remote)
	return
}
