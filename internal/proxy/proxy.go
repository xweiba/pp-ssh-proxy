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
	connsMu     sync.Mutex
	conns       map[net.Conn]struct{}
	wg          sync.WaitGroup
}

// New creates a new proxy server.
func New(dialer Dialer, protocol string, auth *Auth) *Server {
	return &Server{
		dialer:   dialer,
		protocol: protocol,
		auth:     auth,
		conns:    make(map[net.Conn]struct{}),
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
	s.closeActiveConns()
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		log.Printf("[proxy:%s] stop timed out with %d active connection(s)", s.protocol, s.activeConns.Load())
	}
	log.Printf("[proxy:%s] server stopped", s.protocol)
}

func (s *Server) closeActiveConns() {
	s.connsMu.Lock()
	conns := make([]net.Conn, 0, len(s.conns))
	for conn := range s.conns {
		conns = append(conns, conn)
	}
	s.connsMu.Unlock()

	for _, conn := range conns {
		_ = conn.Close()
	}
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
	s.connsMu.Lock()
	s.conns[conn] = struct{}{}
	s.connsMu.Unlock()
	defer func() {
		s.connsMu.Lock()
		delete(s.conns, conn)
		s.connsMu.Unlock()
	}()

	// Track connection
	tracker := GetTracker()
	startTime := time.Now()
	trackerID := ""

	onBytes := func(in, out int64) {
		s.bytesIn.Add(in)
		s.bytesOut.Add(out)
	}

	switch s.protocol {
	case "socks5":
		trackerID = handleSOCKS5(conn, s.dialer, s.auth, onBytes)
	case "socks4":
		trackerID = handleSOCKS4(conn, s.dialer, onBytes)
	case "http":
		trackerID = handleHTTP(conn, s.dialer, s.auth, onBytes)
	default:
		log.Printf("[proxy] unknown protocol: %s", s.protocol)
		return
	}

	if trackerID != "" {
		tracker.End(trackerID, time.Since(startTime))
		if rec := tracker.Get(trackerID); rec != nil {
			reportSessionResult(s.dialer, trackerID, rec)
			if refreshed := tracker.Get(trackerID); refreshed != nil {
				rec = refreshed
			}
			log.Printf("[proxy:%s] session=%s complete target=%s success=%t data_status=%s http_status=%d duration=%s download_bytes=%d upload_bytes=%d live_down_mbps=%.3f live_up_mbps=%.3f avg_down_mbps=%.3f avg_up_mbps=%.3f", s.protocol, trackerID, rec.Target, rec.Success, rec.DataStatus, rec.HTTPStatus, rec.Duration, rec.BytesIn, rec.BytesOut, rec.SpeedIn, rec.SpeedOut, rec.AvgSpeedIn, rec.AvgSpeedOut)
		}
	}
}
