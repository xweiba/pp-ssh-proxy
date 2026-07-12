package subscription

import (
	"strings"

	"ssh-proxy/internal/models"
	"ssh-proxy/internal/router"
)

type FilteredNode struct {
	Name    string `json:"name"`
	Keyword string `json:"keyword"`
}

type FilterResult struct {
	Kept     []*models.Server
	Filtered []FilteredNode
}

// FilterServersByNameConfig filters imported nodes using the new expression
// syntax when configured, while retaining legacy keyword-list behavior for
// existing configs. The expression uses the same keyword/() / || / && parser as
// route rules and is evaluated against the node name.
func FilterServersByNameConfig(servers []*models.Server, cfg models.SubscriptionConfig) (FilterResult, error) {
	expr := strings.TrimSpace(cfg.ExcludeNameExpression)
	if expr == "" {
		return FilterServersByName(servers, cfg.ExcludeNameKeywords), nil
	}
	result := FilterResult{Kept: make([]*models.Server, 0, len(servers))}
	for _, s := range servers {
		if s == nil {
			continue
		}
		matched, err := router.MatchRuleExpression(expr, s.Name)
		if err != nil {
			return result, err
		}
		if matched {
			result.Filtered = append(result.Filtered, FilteredNode{Name: s.Name, Keyword: expr})
			continue
		}
		result.Kept = append(result.Kept, s)
	}
	return result, nil
}

func FilterServersByName(servers []*models.Server, keywords []string) FilterResult {
	cleaned := normalizeKeywords(keywords)
	result := FilterResult{Kept: make([]*models.Server, 0, len(servers))}
	for _, s := range servers {
		if s == nil {
			continue
		}
		if matched, ok := matchNameKeyword(s.Name, cleaned); ok {
			result.Filtered = append(result.Filtered, FilteredNode{Name: s.Name, Keyword: matched})
			continue
		}
		result.Kept = append(result.Kept, s)
	}
	return result
}

// MatchNameKeyword reports whether name contains any configured exclude keyword.
// Matching is case-insensitive and uses the same trimming/de-duplication rules as
// FilterServersByName so import filtering and runtime routing stay consistent.
func MatchNameKeyword(name string, keywords []string) (string, bool) {
	return matchNameKeyword(name, normalizeKeywords(keywords))
}

type normalizedKeyword struct {
	raw   string
	lower string
}

func matchNameKeyword(name string, keywords []normalizedKeyword) (string, bool) {
	nameLower := strings.ToLower(name)
	for _, kw := range keywords {
		if strings.Contains(nameLower, kw.lower) {
			return kw.raw, true
		}
	}
	return "", false
}

func normalizeKeywords(keywords []string) []normalizedKeyword {
	seen := map[string]bool{}
	out := make([]normalizedKeyword, 0, len(keywords))
	for _, kw := range keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		lower := strings.ToLower(kw)
		if seen[lower] {
			continue
		}
		seen[lower] = true
		out = append(out, normalizedKeyword{raw: kw, lower: lower})
	}
	return out
}
