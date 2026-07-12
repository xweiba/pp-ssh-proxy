package proxy

import (
	"testing"
	"time"

	"ssh-proxy/internal/router"
)

func TestTrackerUsesCallerSessionIDAndRouteTrace(t *testing.T) {
	tr := &ConnTracker{active: make(map[string]*ConnectionRecord), maxRecent: 16, maxSample: 16}
	id := tr.BeginWithID("session-a", "www.youtube.com:443", "pending", "决策中", true)
	if id != "session-a" {
		t.Fatalf("id=%q", id)
	}
	tr.SetRouteTrace(id, router.DecisionTrace{SessionID: id, DomainKey: "youtube.com", FinalPath: "proxy", SelectedNode: "n1", SelectedName: "Z 英国01", DecisionSteps: []router.DecisionStep{{At: time.Now(), Stage: "finish", Path: "proxy", Status: "selected", NodeID: "n1", NodeName: "Z 英国01"}}})
	rec := tr.Get(id)
	if rec == nil || rec.DomainKey != "youtube.com" || rec.CurrentNode != "n1" || rec.CurrentName != "Z 英国01" || rec.RouteTrace == nil {
		t.Fatalf("route trace not reflected in record: %#v", rec)
	}
	if len(rec.RouteHistory) == 0 {
		t.Fatalf("expected route history from trace")
	}
}

func TestTrackerLiveBytesAndSamples(t *testing.T) {
	tr := &ConnTracker{active: make(map[string]*ConnectionRecord), maxRecent: 16, maxSample: 16}
	id := tr.BeginWithID("session-b", "x.com:443", "pending", "决策中", true)
	tr.UpdateBytes(id, 1024, 512)
	rec := tr.Get(id)
	if rec == nil || rec.BytesIn != 1024 || rec.BytesOut != 512 {
		t.Fatalf("bytes not updated: %#v", rec)
	}
	tr.mu.Lock()
	tr.active[id].lastSpeedAt = time.Now().Add(-time.Second)
	tr.active[id].lastSampleAt = time.Now().Add(-2 * time.Second)
	tr.mu.Unlock()
	tr.UpdateBytes(id, 1024, 512)
	rec = tr.Get(id)
	if rec.SpeedIn <= 0 || rec.SpeedOut <= 0 {
		t.Fatalf("expected live speeds, got in=%f out=%f", rec.SpeedIn, rec.SpeedOut)
	}
	if samples := tr.TrafficSamples(); len(samples) == 0 || samples[len(samples)-1].ActiveConns != 1 {
		t.Fatalf("expected traffic sample, got %#v", samples)
	}
}

func TestTrackerDerivesDataSuccessAndDuration(t *testing.T) {
	tr := &ConnTracker{active: make(map[string]*ConnectionRecord), maxRecent: 16, maxSample: 16}
	id := tr.BeginWithID("session-data", "example.com:443", "pending", "决策中", true)
	tr.UpdateBytes(id, 4096, 1024)
	rec := tr.Get(id)
	if rec == nil || !rec.Success || rec.DataStatus != "success" || rec.Duration <= 0 || rec.AvgSpeedIn <= 0 || rec.AvgSpeedOut <= 0 {
		t.Fatalf("expected bytes-in to become data success with duration/speeds, got %#v", rec)
	}

	tr.SetHTTPStatus(id, 404)
	rec = tr.Get(id)
	if rec == nil || rec.Success || rec.DataStatus != "http_error" || rec.HTTPStatus != 404 {
		t.Fatalf("expected known HTTP error to override data success, got %#v", rec)
	}
}

func TestTrackerClosedWithoutDataIsNotSuccess(t *testing.T) {
	tr := &ConnTracker{active: make(map[string]*ConnectionRecord), maxRecent: 16, maxSample: 16}
	id := tr.BeginWithID("session-empty", "example.com:443", "pending", "决策中", true)
	tr.End(id, time.Millisecond)
	rec := tr.Get(id)
	if rec == nil || rec.Success || rec.DataStatus != "no_data" || rec.Duration <= 0 {
		t.Fatalf("expected closed no-data connection to be explicit failure, got %#v", rec)
	}
}

func TestTrackerClosedDurationDoesNotKeepGrowing(t *testing.T) {
	tr := &ConnTracker{active: make(map[string]*ConnectionRecord), maxRecent: 16, maxSample: 16}
	id := tr.BeginWithID("session-fixed-duration", "example.com:443", "pending", "决策中", true)
	tr.End(id, 25*time.Millisecond)
	first := tr.Get(id)
	if first == nil || first.Duration <= 0 {
		t.Fatalf("expected closed duration, got %#v", first)
	}
	time.Sleep(5 * time.Millisecond)
	second := tr.Get(id)
	if second == nil || second.Duration != first.Duration {
		t.Fatalf("closed duration should be stable, first=%s second=%s", first.Duration, second.Duration)
	}
}
