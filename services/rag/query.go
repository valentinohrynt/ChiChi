package rag

import (
	"regexp"
	"sort"
	"strings"
)

type RewriteResult struct {
	Original             string `json:"original"`
	Rewritten            string `json:"rewritten"`
	Used                 string `json:"used"`
	Applied              bool   `json:"applied"`
	ConstraintsPreserved bool   `json:"constraints_preserved"`
	Reason               string `json:"reason,omitempty"`
}

var (
	currencyConstraint = regexp.MustCompile(`\b(?:IDR|USD|EUR|GBP|SGD|MYR|JPY|AUD|CAD|CNY|INR|THB|PHP|VND)\b`)
	dateConstraint     = regexp.MustCompile(`\b\d{1,4}[-/]\d{1,2}[-/]\d{1,4}\b`)
	numberConstraint   = regexp.MustCompile(`\b\d+(?:[.,]\d+)*\b`)
	skuConstraint      = regexp.MustCompile(`\b[A-Z0-9]{2,}(?:[-_][A-Z0-9]{1,})+\b`)
	quotedConstraint   = regexp.MustCompile(`"[^"\n]{1,100}"|'[^'\n]{1,100}'`)
	backtickConstraint = regexp.MustCompile("`[^`\\n]{1,100}`")
)

func normalizeConstraint(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), ",", ""))
}

// CriticalConstraints extracts numbers/quantities, currencies, dates, SKU-like
// identifiers and quoted phrases. These must survive any query rewrite.
func CriticalConstraints(query string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, pattern := range []*regexp.Regexp{quotedConstraint, backtickConstraint, currencyConstraint, dateConstraint, skuConstraint, numberConstraint} {
		for _, match := range pattern.FindAllString(query, -1) {
			normalized := normalizeConstraint(match)
			if normalized != "" && !seen[normalized] {
				seen[normalized] = true
				out = append(out, match)
			}
		}
	}
	sort.Strings(out)
	return out
}

// RewriteQuery guards an optional LLM rewrite. If any critical constraint is
// missing, empty, oversized or otherwise invalid, the original query is kept.
func RewriteQuery(original, rewritten string) RewriteResult {
	result := RewriteResult{Original: original, Rewritten: rewritten, Used: original, ConstraintsPreserved: true}
	rewritten = strings.TrimSpace(rewritten)
	if rewritten == "" || len(rewritten) > 2000 || strings.ContainsAny(rewritten, "\x00\r\n") {
		result.ConstraintsPreserved = false
		result.Reason = "invalid rewrite output; original query preserved"
		return result
	}
	normalizedRewrite := normalizeConstraint(rewritten)
	for _, constraint := range CriticalConstraints(original) {
		if !strings.Contains(normalizedRewrite, normalizeConstraint(constraint)) {
			result.ConstraintsPreserved = false
			result.Reason = "critical constraint changed; original query preserved"
			return result
		}
	}
	result.Used = rewritten
	result.Applied = normalizedRewrite != normalizeConstraint(original)
	return result
}
