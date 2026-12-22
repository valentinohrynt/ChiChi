package agent

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

type TraceStep struct {
	Agent        string `json:"agent"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Tool         string `json:"tool"`
	DurationMS   int64  `json:"duration_ms"`
	Runtime      string `json:"runtime,omitempty"`
	ProviderID   string `json:"provider_id,omitempty"`
	Status       string `json:"status,omitempty"`
	Error        string `json:"error,omitempty"`
	Fallback     bool   `json:"fallback,omitempty"`
	Attempt      int    `json:"attempt,omitempty"`
	InputTokens  int64  `json:"input_tokens,omitempty"`
	OutputTokens int64  `json:"output_tokens,omitempty"`
	CachedTokens int64  `json:"cached_tokens,omitempty"`
	CostMicroUSD int64  `json:"cost_microusd,omitempty"`
	CostReported bool   `json:"cost_reported,omitempty"`
}

var ErrHumanHandoff = errors.New("agent requested human handoff")

var permittedTools = map[string]bool{
	"catalog_overview": true, "welcome_customer": true, "search_offerings": true,
	"get_knowledge": true, "get_offering_details": true, "filter_offerings": true,
	"count_offerings": true, "find_similar_offerings": true, "prepare_business_request": true,
	"lookup_customer_status": true,
}

func (p Profile) ModelConfig(base Config) (Config, error) {
	c := base
	if p.ProviderID != "" || p.RouteID != "" {
		return c, nil
	}
	if p.Key != "" && p.Provider == "" {
		return c, errors.New("explicit provider required for agent-specific key")
	}
	if p.Provider != "" && p.Provider != base.Provider {
		c.Provider = p.Provider
		c.Model = ""
		c.Key = ""
	}
	if p.Model != "" {
		c.Model = p.Model
	}
	if p.Key != "" {
		c.Key = p.Key
	}
	return c, c.Validate()
}

func (p Profile) AllowsTool(name string) bool {
	if !permittedTools[name] {
		return true
	}
	if !p.Commerce {
		return false
	}
	if !p.RestrictTools {
		return true
	}
	for _, v := range p.Tools {
		if v == name {
			return true
		}
	}
	return false
}

func (s StudioConfig) CallLimit() int {
	if s.MaxCalls >= 2 && s.MaxCalls <= 8 {
		return s.MaxCalls
	}
	return 5
}

func (s StudioConfig) DepthLimit() int {
	if s.MaxDepth >= 1 && s.MaxDepth <= 3 {
		return s.MaxDepth
	}
	return 2
}

func (s StudioConfig) Public() StudioConfig {
	out := s
	out.Agents = append([]Profile{}, s.Agents...)
	out.DefaultRuntime = ""
	for i := range out.Agents {
		out.Agents[i].HasKey = out.Agents[i].Key != ""
		out.Agents[i].Key = ""
		out.Agents[i].Runtime = ""
	}
	return out
}

func (s *StudioConfig) MergeKeys(old StudioConfig) {
	for i := range s.Agents {
		p := &s.Agents[i]
		if p.ClearKey {
			p.Key = ""
		} else if p.Key == "" {
			if prev, ok := old.Find(p.ID); ok && prev.Provider == p.Provider {
				p.Key = prev.Key
			}
		}
		p.ClearKey = false
		p.HasKey = false
	}
}

type RevisionInfo struct {
	Revision  string    `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
}

func StudioRevisions(ctx context.Context) ([]RevisionInfo, error) {
	return db.Select[RevisionInfo](ctx, "select revision,created_at from chichi_studio_revisions order by created_at desc,revision desc limit 10")
}

func ReadStudioRevision(ctx context.Context, id string) (StudioConfig, error) {
	var s StudioConfig
	if !studioID.MatchString(id) {
		return s, errors.New("invalid revision")
	}
	rows, e := db.Select[studioRow](ctx, "select ciphertext,revision from chichi_studio_revisions where revision=?", id)
	if e != nil {
		return s, e
	}
	if len(rows) != 1 {
		return s, errors.New("revision not found")
	}
	raw, e := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if e != nil {
		return s, e
	}
	if e = decodeArgsLarge(raw, &s); e != nil {
		return s, e
	}
	if e = normalizeStudioConfig(&s); e != nil {
		return s, e
	}
	return s, s.Validate()
}

func TraceTool(options RunOptions, p Profile, c Config, tool string, start time.Time) {
	if options.Trace == nil {
		return
	}
	id := p.ID
	if strings.TrimSpace(id) == "" {
		id = "default"
	}
	options.Trace(TraceStep{
		Agent: id, Provider: c.Provider, Model: c.Model, Tool: tool,
		DurationMS: time.Since(start).Milliseconds(), Runtime: options.runtimeName, Status: "completed",
	})
}
