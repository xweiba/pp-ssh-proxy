package router

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"ssh-proxy/internal/models"
)

const (
	RuleModeInclude = "include"
	RuleModeExclude = "exclude"
)

type compiledRule struct {
	group models.RouteRuleGroup
	expr  ruleExpr
}

type ruleExpr interface{ Eval(text string) bool }

type keywordExpr string

func (k keywordExpr) Eval(text string) bool {
	return strings.Contains(text, strings.ToLower(strings.TrimSpace(string(k))))
}

type andExpr struct{ left, right ruleExpr }

func (e andExpr) Eval(text string) bool { return e.left.Eval(text) && e.right.Eval(text) }

type orExpr struct{ left, right ruleExpr }

func (e orExpr) Eval(text string) bool { return e.left.Eval(text) || e.right.Eval(text) }

type ruleToken struct{ typ, val string }

type ruleParser struct {
	tokens []ruleToken
	pos    int
}

func CompileRuleExpression(input string) (ruleExpr, error) {
	toks, err := tokenizeRule(input)
	if err != nil {
		return nil, err
	}
	if len(toks) == 0 {
		return nil, fmt.Errorf("expression required")
	}
	p := &ruleParser{tokens: toks}
	ex, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.peek().typ != "eof" {
		return nil, fmt.Errorf("unexpected token %q", p.peek().val)
	}
	return ex, nil
}

func MatchRuleExpression(input, domain string) (bool, error) {
	ex, err := CompileRuleExpression(input)
	if err != nil {
		return false, err
	}
	return ex.Eval(strings.ToLower(domain)), nil
}

func MatchNodeSelector(input string, node PoolNode) (bool, error) {
	if strings.TrimSpace(input) == "" {
		return false, nil
	}
	ex, err := CompileRuleExpression(input)
	if err != nil {
		return false, err
	}
	return ex.Eval(nodeRuleText(node)), nil
}

func nodeRuleText(node PoolNode) string {
	return strings.ToLower(strings.Join([]string{node.ID, node.Name, node.Protocol}, " "))
}

func tokenizeRule(input string) ([]ruleToken, error) {
	var out []ruleToken
	r := []rune(input)
	for i := 0; i < len(r); {
		ch := r[i]
		if unicode.IsSpace(ch) {
			i++
			continue
		}
		if ch == '(' {
			out = append(out, ruleToken{typ: "(", val: "("})
			i++
			continue
		}
		if ch == ')' {
			out = append(out, ruleToken{typ: ")", val: ")"})
			i++
			continue
		}
		if ch == '&' && i+1 < len(r) && r[i+1] == '&' {
			out = append(out, ruleToken{typ: "&&", val: "&&"})
			i += 2
			continue
		}
		if ch == '|' && i+1 < len(r) && r[i+1] == '|' {
			out = append(out, ruleToken{typ: "||", val: "||"})
			i += 2
			continue
		}
		start := i
		for i < len(r) {
			c := r[i]
			if unicode.IsSpace(c) || c == '(' || c == ')' || c == '&' || c == '|' {
				break
			}
			i++
		}
		if start == i {
			return nil, fmt.Errorf("invalid character %q", ch)
		}
		kw := strings.ToLower(strings.TrimSpace(string(r[start:i])))
		if strings.ContainsAny(kw, "*[]{}^$\\+") {
			return nil, fmt.Errorf("regex/operator characters are not supported in keyword %q", kw)
		}
		out = append(out, ruleToken{typ: "kw", val: kw})
	}
	out = append(out, ruleToken{typ: "eof"})
	return out, nil
}

func (p *ruleParser) peek() ruleToken {
	if p.pos >= len(p.tokens) {
		return ruleToken{typ: "eof"}
	}
	return p.tokens[p.pos]
}
func (p *ruleParser) next() ruleToken { t := p.peek(); p.pos++; return t }

func (p *ruleParser) parseOr() (ruleExpr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().typ == "||" {
		p.next()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = orExpr{left: left, right: right}
	}
	return left, nil
}
func (p *ruleParser) parseAnd() (ruleExpr, error) {
	left, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for p.peek().typ == "&&" {
		p.next()
		right, err := p.parsePrimary()
		if err != nil {
			return nil, err
		}
		left = andExpr{left: left, right: right}
	}
	return left, nil
}
func (p *ruleParser) parsePrimary() (ruleExpr, error) {
	t := p.next()
	switch t.typ {
	case "kw":
		if t.val == "" {
			return nil, fmt.Errorf("empty keyword")
		}
		return keywordExpr(t.val), nil
	case "(":
		ex, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.next().typ != ")" {
			return nil, fmt.Errorf("missing closing parenthesis")
		}
		return ex, nil
	default:
		return nil, fmt.Errorf("expected keyword or '(', got %q", t.val)
	}
}

func normalizeRuleGroups(groups []models.RouteRuleGroup) []models.RouteRuleGroup {
	out := append([]models.RouteRuleGroup(nil), groups...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority == out[j].Priority {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].Priority < out[j].Priority
	})
	return out
}
