package proxy

import (
	"bufio"
	"encoding/base64"
	"log"
	"net"
	"net/http"
	"strings"
)

func handleHTTP(conn net.Conn, dialer Dialer, auth *Auth, onBytes byteUpdateFunc) (trackerID string) {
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
		return handleHTTPConnect(conn, dialer, req, onBytes)
	}

	// Plain HTTP: forward the request directly
	return handleHTTPDirect(conn, dialer, req, reader, onBytes)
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

func handleHTTPConnect(conn net.Conn, dialer Dialer, req *http.Request, onBytes byteUpdateFunc) (trackerID string) {
	targetAddr := req.URL.Host
	if !strings.Contains(targetAddr, ":") {
		targetAddr += ":443"
	}

	trackerID = beginTrackedConnection(targetAddr)
	remote, err := dialWithSession(dialer, trackerID, "tcp", targetAddr)
	syncRouteTrace(dialer, trackerID)
	if err != nil {
		log.Printf("[http] session=%s dial %s error: %v", trackerID, targetAddr, err)
		conn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return
	}
	defer remote.Close()

	// Tell client the tunnel is established
	conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	log.Printf("[http] tunnel: %s -> %s", conn.RemoteAddr(), targetAddr)
	relayTracked(conn, remote, trackerID, onBytes)
	return
}

func handleHTTPDirect(conn net.Conn, dialer Dialer, req *http.Request, reader *bufio.Reader, onBytes byteUpdateFunc) (trackerID string) {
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

	trackerID = beginTrackedConnection(targetAddr)
	remote, err := dialWithSession(dialer, trackerID, "tcp", targetAddr)
	syncRouteTrace(dialer, trackerID)
	if err != nil {
		log.Printf("[http] session=%s dial %s error: %v", trackerID, targetAddr, err)
		conn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return
	}
	defer remote.Close()

	// Write the request to the remote server and account for it as upload bytes.
	if cw, ok := remote.(interface{ Write([]byte) (int, error) }); ok {
		_ = cw
	}
	req.Write(countingWriter{w: remote, onByte: func(n int64) {
		GetTracker().UpdateBytes(trackerID, 0, n)
		if onBytes != nil {
			onBytes(0, n)
		}
	}})

	log.Printf("[http] forward: %s -> %s %s", conn.RemoteAddr(), req.Method, req.URL.String())

	// Plain HTTP responses are visible to this proxy, so capture the status code
	// and only then stream the response back while accounting for download bytes.
	// HTTPS CONNECT/SOCKS tunnels remain opaque and need browser-extension support
	// if page-level HTTP status codes are required.
	resp, err := http.ReadResponse(bufio.NewReader(remote), req)
	if err != nil {
		log.Printf("[http] session=%s read response from %s error: %v", trackerID, targetAddr, err)
		return
	}
	GetTracker().SetHTTPStatus(trackerID, resp.StatusCode)
	defer resp.Body.Close()

	if err := resp.Write(countingWriter{w: conn, onByte: func(n int64) {
		GetTracker().UpdateBytes(trackerID, n, 0)
		if onBytes != nil {
			onBytes(n, 0)
		}
	}}); err != nil {
		log.Printf("[http] session=%s write response to client error: %v", trackerID, err)
	}
	return
}
