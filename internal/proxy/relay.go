package proxy

import "io"

// relay copies data bidirectionally between two connections.
func relay(local, remote io.ReadWriter) (in, out int64) {
	done := make(chan struct{})

	go func() {
		out, _ = io.Copy(remote, local)
		done <- struct{}{}
	}()

	in, _ = io.Copy(local, remote)
	<-done

	return in, out
}
