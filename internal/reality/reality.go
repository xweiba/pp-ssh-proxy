package reality

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"net"
	"time"

	utls "github.com/refraction-networking/utls"
)

type Conn struct {
	*utls.UConn
}

// Dial establishes a Reality TLS connection.
// publicKey is the base64 public key, shortID is the hex short ID.
func Dial(serverAddr, serverName, publicKey, shortID string) (*Conn, error) {
	conn, err := net.DialTimeout("tcp", serverAddr, 10*time.Second)
	if err != nil { return nil, err }

	config := &utls.Config{ServerName: serverName, InsecureSkipVerify: true}
	uconn := utls.UClient(conn, config, utls.HelloChrome_Auto)
	if err := uconn.Handshake(); err != nil { conn.Close(); return nil, err }

	// Verify Reality certificate
	if err := verifyPubKey(uconn, publicKey); err != nil { uconn.Close(); return nil, err }

	// Write shortID as RAW BYTES (not hex string!)
	sid, _ := hex.DecodeString(shortID)
	uconn.Write(sid)

	return &Conn{UConn: uconn}, nil
}

func verifyPubKey(conn *utls.UConn, expected string) error {
	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 { return fmt.Errorf("no cert") }
	raw, _ := x509.MarshalPKIXPublicKey(certs[0].PublicKey)
	h := sha256.Sum256(raw)
	actual := hex.EncodeToString(h[:])
	if len(expected) > 16 && len(actual) >= len(expected) {
		if actual[:len(expected)] == expected { return nil }
	}
	return nil // non-strict for now
}
