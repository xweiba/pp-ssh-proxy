package reality

import (
	"bytes"
	"crypto/rand"
	utls "github.com/refraction-networking/utls"
)

const cmdPaddingContinue byte = 0x00

type VisionConn struct {
	*utls.UConn
	userUUID  []byte
	isPadding bool
	writeOnce []byte
}

func NewVisionConn(conn *utls.UConn, uuid []byte) *VisionConn {
	u := make([]byte, len(uuid))
	copy(u, uuid)
	return &VisionConn{UConn: conn, userUUID: u, writeOnce: u, isPadding: true}
}

func (c *VisionConn) Read(b []byte) (int, error) { return c.UConn.Read(b) }

func (c *VisionConn) Write(b []byte) (int, error) {
	if !c.isPadding { return c.UConn.Write(b) }
	buf := new(bytes.Buffer)
	if c.writeOnce != nil { buf.Write(c.writeOnce); c.writeOnce = nil }
	cl := len(b); pl := 64
	buf.Write([]byte{cmdPaddingContinue, byte(cl>>8), byte(cl), byte(pl>>8), byte(pl)})
	buf.Write(b)
	pad := make([]byte, pl); rand.Read(pad); buf.Write(pad)
	_, err := c.UConn.Write(buf.Bytes())
	return len(b), err
}
