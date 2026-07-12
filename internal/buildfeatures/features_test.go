package buildfeatures

import (
	"strings"
	"testing"
)

func TestSummaryAndMapExposeKnownFeatures(t *testing.T) {
	m := Map()
	if _, ok := m["with_utls"]; !ok {
		t.Fatal("Map missing with_utls")
	}
	if _, ok := m["with_grpc"]; !ok {
		t.Fatal("Map missing with_grpc")
	}
	if _, ok := m["with_quic"]; !ok {
		t.Fatal("Map missing with_quic")
	}
	if got := TagsArg(); got != "with_utls,with_grpc,with_quic" {
		t.Fatalf("TagsArg = %q", got)
	}
	summary := Summary()
	if !strings.Contains(summary, "with_utls=") || !strings.Contains(summary, "with_grpc=") || !strings.Contains(summary, "with_quic=") {
		t.Fatalf("Summary did not include known features: %q", summary)
	}
}
