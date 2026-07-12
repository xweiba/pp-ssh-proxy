package proxy

import "io"

type byteUpdateFunc func(in, out int64)

type countingWriter struct {
	w      io.Writer
	onByte func(int64)
}

func (w countingWriter) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)
	if n > 0 && w.onByte != nil {
		w.onByte(int64(n))
	}
	return n, err
}

// relay copies data bidirectionally between two connections. As soon as either
// direction finishes, both sides are closed so long-lived browser/video streams
// cannot keep Server.Stop blocked forever during shutdown.
func relay(local, remote io.ReadWriteCloser) (in, out int64) {
	return relayTracked(local, remote, "", nil)
}

// relayTracked copies data bidirectionally and publishes byte deltas while the
// connection is active. Direction naming follows the UI: in/download is remote
// -> browser; out/upload is browser -> remote.
func relayTracked(local, remote io.ReadWriteCloser, trackerID string, onBytes byteUpdateFunc) (in, out int64) {
	type result struct {
		fromRemote bool
		n          int64
	}
	done := make(chan result, 2)
	tracker := GetTracker()
	emit := func(deltaIn, deltaOut int64) {
		if trackerID != "" {
			tracker.UpdateBytes(trackerID, deltaIn, deltaOut)
		}
		if onBytes != nil {
			onBytes(deltaIn, deltaOut)
		}
	}

	go func() {
		n, _ := io.Copy(countingWriter{w: remote, onByte: func(n int64) { emit(0, n) }}, local)
		done <- result{fromRemote: false, n: n}
	}()

	go func() {
		n, _ := io.Copy(countingWriter{w: local, onByte: func(n int64) { emit(n, 0) }}, remote)
		done <- result{fromRemote: true, n: n}
	}()

	first := <-done
	_ = local.Close()
	_ = remote.Close()
	second := <-done

	for _, r := range []result{first, second} {
		if r.fromRemote {
			in = r.n
		} else {
			out = r.n
		}
	}

	return in, out
}
