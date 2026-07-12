package proxy

import (
	"errors"
	"net"
	"testing"
	"time"
)

type blockingDialer struct{}

func (blockingDialer) Dial(network, addr string) (net.Conn, error) {
	return nil, errors.New("not used")
}

func TestRelayClosesPeerWhenOneSideCloses(t *testing.T) {
	localClient, localProxy := net.Pipe()
	remoteProxy, remoteServer := net.Pipe()
	defer localClient.Close()
	defer remoteServer.Close()

	done := make(chan struct{})
	go func() {
		relay(localProxy, remoteProxy)
		close(done)
	}()

	_ = localClient.Close()

	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("relay did not return after one side closed")
	}
}

func TestServerStopClosesActiveConnections(t *testing.T) {
	srv := New(blockingDialer{}, "socks5", nil)
	if err := srv.Start("127.0.0.1", 0); err != nil {
		t.Fatalf("start server: %v", err)
	}

	conn, err := net.Dial("tcp", srv.listener.Addr().String())
	if err != nil {
		t.Fatalf("dial server: %v", err)
	}
	defer conn.Close()

	deadline := time.Now().Add(time.Second)
	for srv.activeConns.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if srv.activeConns.Load() == 0 {
		t.Fatal("server did not record active connection")
	}

	done := make(chan struct{})
	go func() {
		srv.Stop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("server stop blocked on active connection")
	}
}

func TestSOCKS5DomainAddressPreservesDomainForRemoteDNS(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	done := make(chan struct {
		addr string
		err  error
	}, 1)
	go func() {
		addr, err := socks5ReadRequest(server)
		done <- struct {
			addr string
			err  error
		}{addr: addr, err: err}
	}()

	request := []byte{0x05, 0x01, 0x00, 0x03, byte(len("www.youtube.com"))}
	request = append(request, []byte("www.youtube.com")...)
	request = append(request, 0x01, 0xbb) // 443
	if _, err := client.Write(request); err != nil {
		t.Fatalf("write socks request: %v", err)
	}

	select {
	case res := <-done:
		if res.err != nil {
			t.Fatalf("read request: %v", res.err)
		}
		if res.addr != "www.youtube.com:443" {
			t.Fatalf("domain should be preserved for proxy-side DNS, got %q", res.addr)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out reading socks request")
	}
}

type recordingDialer struct{ addrs chan string }

func (d recordingDialer) Dial(network, addr string) (net.Conn, error) {
	d.addrs <- addr
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		_, _ = server.Write([]byte("HTTP/1.1 204 No Content\r\n\r\n"))
	}()
	return client, nil
}

func TestHTTPConnectPreservesHostForRemoteDNS(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	dialer := recordingDialer{addrs: make(chan string, 1)}
	done := make(chan string, 1)
	go func() { done <- handleHTTP(server, dialer, nil, nil) }()

	if _, err := client.Write([]byte("CONNECT www.youtube.com:443 HTTP/1.1\r\nHost: www.youtube.com:443\r\n\r\n")); err != nil {
		t.Fatalf("write connect: %v", err)
	}
	buf := make([]byte, 128)
	_ = client.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := client.Read(buf); err != nil {
		t.Fatalf("read connect response: %v", err)
	}

	select {
	case addr := <-dialer.addrs:
		if addr != "www.youtube.com:443" {
			t.Fatalf("CONNECT host should be passed to dialer unchanged, got %q", addr)
		}
	case <-time.After(time.Second):
		t.Fatal("dialer was not called")
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("http handler did not exit")
	}
}
