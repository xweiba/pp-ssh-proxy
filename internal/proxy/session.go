package proxy

import (
	"net"
	"time"

	"ssh-proxy/internal/router"
)

// SessionDialer can bind a dial to a caller-provided request/session ID.
type SessionDialer interface {
	DialWithSession(sessionID, network, addr string) (net.Conn, error)
}

type traceProvider interface {
	GetTrace(sessionID string) (router.DecisionTrace, bool)
}

type sessionResultReporter interface {
	ReportSessionResult(sessionID string, bytesIn, bytesOut int64, httpStatus int, duration time.Duration)
}

func dialWithSession(dialer Dialer, sessionID, network, addr string) (net.Conn, error) {
	if sd, ok := dialer.(SessionDialer); ok {
		return sd.DialWithSession(sessionID, network, addr)
	}
	return dialer.Dial(network, addr)
}

func syncRouteTrace(dialer Dialer, sessionID string) {
	if tp, ok := dialer.(traceProvider); ok {
		if tr, found := tp.GetTrace(sessionID); found {
			GetTracker().SetRouteTrace(sessionID, tr)
			return
		}
	}
}

func reportSessionResult(dialer Dialer, sessionID string, rec *ConnectionRecord) {
	if rec == nil {
		return
	}
	if rr, ok := dialer.(sessionResultReporter); ok {
		rr.ReportSessionResult(sessionID, rec.BytesIn, rec.BytesOut, rec.HTTPStatus, rec.Duration)
		syncRouteTrace(dialer, sessionID)
	}
}

func beginTrackedConnection(target string) string {
	return GetTracker().Begin(target, "pending", "决策中", true)
}

func finishTrackedConnection(id string, started time.Time) {
	if id != "" {
		GetTracker().End(id, time.Since(started))
	}
}
