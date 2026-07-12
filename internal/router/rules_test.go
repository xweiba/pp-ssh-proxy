package router

import (
	"testing"
	"time"

	"ssh-proxy/internal/models"
)

func TestMatchRuleExpression(t *testing.T) {
	cases := []struct {
		expr, domain string
		want         bool
	}{
		{"openai || claude", "api.openai.com", true},
		{"openai || claude", "claude.ai", true},
		{"openai && api", "api.openai.com", true},
		{"openai && api", "chat.openai.com", false},
		{"(openai || claude) && com", "api.openai.com", true},
		{"(openai || claude) && com", "claude.ai", false},
	}
	for _, tc := range cases {
		got, err := MatchRuleExpression(tc.expr, tc.domain)
		if err != nil {
			t.Fatalf("%s: %v", tc.expr, err)
		}
		if got != tc.want {
			t.Fatalf("%s/%s got %v want %v", tc.expr, tc.domain, got, tc.want)
		}
	}
}

func TestCompileRuleExpressionRejectsRegexishSyntax(t *testing.T) {
	if _, err := CompileRuleExpression("openai.*"); err == nil {
		t.Fatal("expected regex-ish expression to fail")
	}
	if _, err := CompileRuleExpression("openai &&"); err == nil {
		t.Fatal("expected dangling operator to fail")
	}
}

func TestApplyRuleGroupsIncludeExclude(t *testing.T) {
	r := NewSmartRouter()
	r.SetRuleGroups([]models.RouteRuleGroup{
		{ID: "1", Name: "AI", Enabled: true, Expression: "openai || claude", Mode: "include", NodeIDs: []string{"a", "b"}},
		{ID: "2", Name: "No B", Enabled: true, Expression: "openai", Mode: "exclude", NodeIDs: []string{"b"}, Priority: 1},
	})
	in := []PoolNode{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}, {ID: "c", Name: "C"}}
	got := r.applyRuleGroups("", "api.openai.com", in)
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("got %#v, want only a", got)
	}
	got = r.applyRuleGroups("", "example.com", in)
	if len(got) != 3 {
		t.Fatalf("non matching rule changed candidates: %#v", got)
	}
}

func TestApplyRuleGroupsNodeExpression(t *testing.T) {
	r := NewSmartRouter()
	r.SetRuleGroups([]models.RouteRuleGroup{
		{ID: "1", Name: "AI Taiwan", Enabled: true, Expression: "openai", NodeExpression: "taiwan || tw", Mode: "include"},
	})
	in := []PoolNode{{ID: "a", Name: "China Taiwan E02", Protocol: "vless"}, {ID: "b", Name: "Japan E01", Protocol: "trojan"}}
	got := r.applyRuleGroups("", "api.openai.com", in)
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("got %#v, want node a selected by node expression", got)
	}
}

func TestLoadBalancingPrefersLessUsedNodeForNewDomain(t *testing.T) {
	r := NewSmartRouter(Config{LoadBalanceEnabled: true, LoadBalanceWindow: time.Hour, LoadBalancePenalty: time.Second})
	r.AddNode("a", "A", "ss", &DirectDialer{})
	r.AddNode("b", "B", "ss", &DirectDialer{})
	r.recordNodeSuccess("old1.com", PoolNode{ID: "a", Name: "A"}, 100*time.Millisecond)
	r.recordNodeSuccess("old2.com", PoolNode{ID: "a", Name: "A"}, 100*time.Millisecond)
	r.recordNodeSuccess("old3.com", PoolNode{ID: "b", Name: "B"}, 200*time.Millisecond)
	n, src := r.selectProxyCandidate("", "newdomain.com")
	if n == nil || n.ID != "b" {
		t.Fatalf("got node=%v src=%s, want less-used b", n, src)
	}
	r.cache.Set("sticky.com", "a", "A", 100*time.Millisecond, 0)
	n, _ = r.selectProxyCandidate("", "sticky.com")
	if n == nil || n.ID != "a" {
		t.Fatalf("domain cache should keep same-domain node a, got %v", n)
	}
}
