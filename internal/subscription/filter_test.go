package subscription

import (
	"testing"

	"ssh-proxy/internal/models"
)

func TestFilterServersByName(t *testing.T) {
	servers := []*models.Server{{Name: "香港 TEST 01"}, {Name: "IPv6 正常节点"}, {Name: "剩余 1TB 流量"}}
	got := FilterServersByName(servers, []string{"", "test", " 剩余 "})
	if len(got.Kept) != 1 || got.Kept[0].Name != "IPv6 正常节点" {
		t.Fatalf("kept = %#v", got.Kept)
	}
	if len(got.Filtered) != 2 {
		t.Fatalf("filtered = %#v", got.Filtered)
	}
	if got.Filtered[0].Keyword != "test" || got.Filtered[1].Keyword != "剩余" {
		t.Fatalf("keywords = %#v", got.Filtered)
	}
}

func TestMatchNameKeywordUsesFilterRules(t *testing.T) {
	keyword, ok := MatchNameKeyword("Z TEST Trojan", []string{"", " test ", "test"})
	if !ok || keyword != "test" {
		t.Fatalf("match = %q, %v", keyword, ok)
	}

	if keyword, ok := MatchNameKeyword("Z 英国01", []string{"剩余", "流量"}); ok {
		t.Fatalf("unexpected match keyword=%q", keyword)
	}
}

func TestFilterServersByNameConfigExpression(t *testing.T) {
	servers := []*models.Server{{Name: "香港 TEST 01"}, {Name: "Z 英国01"}, {Name: "剩余 1TB 流量"}, {Name: "美国 正常节点"}}
	got, err := FilterServersByNameConfig(servers, models.SubscriptionConfig{ExcludeNameExpression: "test || 剩余"})
	if err != nil {
		t.Fatalf("FilterServersByNameConfig error = %v", err)
	}
	if len(got.Filtered) != 2 {
		t.Fatalf("filtered = %#v", got.Filtered)
	}
	if got.Filtered[0].Name != "香港 TEST 01" || got.Filtered[1].Name != "剩余 1TB 流量" {
		t.Fatalf("filtered names = %#v", got.Filtered)
	}
	if len(got.Kept) != 2 {
		t.Fatalf("kept = %#v", got.Kept)
	}
}

func TestFilterServersByNameConfigInvalidExpression(t *testing.T) {
	_, err := FilterServersByNameConfig([]*models.Server{{Name: "test"}}, models.SubscriptionConfig{ExcludeNameExpression: "test &&"})
	if err == nil {
		t.Fatal("expected invalid expression error")
	}
}
