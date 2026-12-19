package agentcontext

import (
	"errors"

	"app/services/agent/tokenizer"
)

// ForModel applies the shared tokenizer-aware allocation policy: verified
// model window (when configured), response reserve, optional tool-call reserve,
// estimator safety margin and bounded per-item size. It is used by the agent
// context builder and workflow model nodes so both paths budget identically.
func ForModel(provider, model string, requestedTotal, requestedReserve, requestedToolReserve, maxItems, maxItemTokens int) (Budget, tokenizer.Profile, error) {
	profile := tokenizer.Resolve(provider, model)
	total := profile.EffectiveTotal(requestedTotal)
	if total < 256 || requestedReserve < 0 || requestedToolReserve < 0 || maxItems < 1 || maxItems > 128 || maxItemTokens < 1 {
		return Budget{}, profile, errors.New("invalid context budget policy")
	}
	reserve := requestedReserve
	toolReserve := requestedToolReserve
	if total != requestedTotal && reserve > total/4 && total/4 >= 64 {
		reserve = total / 4
	}
	minAvailable := 256
	if reserve+toolReserve+minAvailable >= total {
		if total/4 >= 64 {
			reserve = total / 4
		}
	}
	if reserve+toolReserve+minAvailable >= total || toolReserve > total/8 {
		toolReserve = total / 8
	}
	margin := profile.SafetyMarginTokens(total)
	if reserve+toolReserve+margin+minAvailable >= total {
		margin = 0
	}
	available := total - reserve - toolReserve - margin
	if available < 64 {
		return Budget{}, profile, ErrContextOverflow
	}
	// Preserve headroom for trusted instructions and mandatory input even when
	// a single optional document/tool item would otherwise consume the budget.
	maxAllowedItem := (available - 64) / 2
	if maxAllowedItem < 64 {
		maxAllowedItem = 64
	}
	if maxItemTokens > maxAllowedItem {
		maxItemTokens = maxAllowedItem
	}
	if maxItemTokens < 1 {
		return Budget{}, profile, ErrContextOverflow
	}
	return Budget{
		TotalTokens: total, ReservedResponseTokens: reserve, ReservedToolCallTokens: toolReserve,
		SafetyMarginTokens: margin, MaxItems: maxItems, MaxItemTokens: maxItemTokens,
	}, profile, nil
}
