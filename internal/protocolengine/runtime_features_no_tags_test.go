//go:build !with_utls || !with_grpc || !with_quic

package protocolengine

import (
	"strings"
	"testing"

	"ssh-proxy/internal/buildfeatures"
	"ssh-proxy/internal/models"
)

func TestValidateRuntimeFeaturesReportsMissingTags(t *testing.T) {
	if !buildfeatures.WithUTLS {
		err := validateRuntimeFeatures(models.Server{Protocol: "vless", Security: "reality"})
		if err == nil || !strings.Contains(err.Error(), "with_utls") {
			t.Fatalf("expected missing with_utls error, got %v", err)
		}
	}
	if !buildfeatures.WithGRPC {
		err := validateRuntimeFeatures(models.Server{Protocol: "trojan", Network: "grpc"})
		if err == nil || !strings.Contains(err.Error(), "with_grpc") {
			t.Fatalf("expected missing with_grpc error, got %v", err)
		}
	}
	if !buildfeatures.WithQUIC {
		err := validateRuntimeFeatures(models.Server{Protocol: "vmess", Network: "quic"})
		if err == nil || !strings.Contains(err.Error(), "with_quic") {
			t.Fatalf("expected missing with_quic error, got %v", err)
		}
	}
}
