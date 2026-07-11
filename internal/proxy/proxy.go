package proxy

import (
	"fmt"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Dialer dials a target address through some tunnel (e.g. an SSH chain).
type Dialer interface {
	Dial(network, addr string) (net.Conn, error)
}

// Auth holds optional proxy-level authentication credentials.
type Auth struct {
	User string
	Pass string
}

// Server accepts connections on a local port and proxies them
// through a Dialer using the configured protocol.
type Server struct {
	listener    net.Listener
	dialer      Dialer
	port        int
	protocol    string // "socks5" | "socks4" | "http"
	auth        *Auth
	running     atomic.Bool
	activeConns atomic.Int32
	bytesIn     atomic.Int64
	bytesOut    atomic.Int64
	wg          sync.WaitGroup
}

// New creates a new proxy server.
func New(dialer Dialer, protocol string, auth *Auth) *Server {
	return &Server{
		dialer:   dialer,
		protocol: protocol,
		auth:     auth,
	}
}

// Start begins listening on the given port, binding to the specified host.
func (s *Server) Start(host string, port int) error {
	addr := fmt.Sprintf("%s:%d", host, port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	s.listener = listener
	s.port = port
	s.running.Store(true)

	log.Printf("[proxy:%s] listening on %s", s.protocol, addr)

	s.wg.Add(1)
	go s.acceptLoop()

	return nil
}

// Stop gracefully shuts down the server.
func (s *Server) Stop() {
	s.running.Store(false)
	if s.listener != nil {
		s.listener.Close()
	}
	s.wg.Wait()
	log.Printf("[proxy:%s] server stopped", s.protocol)
}

// Stats returns current traffic statistics.
func (s *Server) Stats() (bytesIn, bytesOut int64, activeConns int32) {
	return s.bytesIn.Load(), s.bytesOut.Load(), s.activeConns.Load()
}

// Running returns whether the server is active.
func (s *Server) Running() bool {
	return s.running.Load()
}

// Port returns the port the server is listening on.
func (s *Server) Port() int {
	return s.port
}

// Protocol returns the proxy protocol type.
func (s *Server) Protocol() string {
	return s.protocol
}

func (s *Server) acceptLoop() {
	defer s.wg.Done()

	for s.running.Load() {
		conn, err := s.listener.Accept()
		if err != nil {
			if s.running.Load() {
				log.Printf("[proxy:%s] accept error: %v", s.protocol, err)
			}
			continue
		}

		s.wg.Add(1)
		go s.handleConn(conn)
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer s.wg.Done()
	defer conn.Close()

	s.activeConns.Add(1)
	defer s.activeConns.Add(-1)

	// Track connection
	tracker := GetTracker()
	startTime := time.Now()
	trackerID := ""

	var in, out int64

	switch s.protocol {
	case "socks5":
		in, out, trackerID = handleSOCKS5(conn, s.dialer, s.auth)
	case "socks4":
		in, out, trackerID = handleSOCKS4(conn, s.dialer)
	case "http":
		in, out, trackerID = handleHTTP(conn, s.dialer, s.auth)
	default:
		log.Printf("[proxy] unknown protocol: %s", s.protocol)
		return
	}

	if trackerID != "" {
		tracker.UpdateBytes(trackerID, in, out)
		tracker.End(trackerID, time.Since(startTime))
	}
	s.bytesIn.Add(in)
	s.bytesOut.Add(out)
}
