package agent

import (
	"context"
	"errors"
	"strings"
	"sync"
	"unicode/utf8"
)

type advisoryResult struct {
	Answer string
	Trace  []TraceStep
	Err    error
}

func parallelTargets(s StudioConfig, p Profile, visited map[string]bool) []string {
	if !p.ParallelAdvice || p.Commerce {
		return nil
	}
	out := []string{}
	for _, id := range p.Delegates {
		if target, ok := s.Find(id); ok && !target.Commerce && !visited[id] {
			out = append(out, id)
		}
	}
	return out
}

// Each child gets an independent two-call budget. No private lookup,
// transaction tools, custom integrations, recursive handoff or media.
func consultParallel(ctx context.Context, c Config, question string, options RunOptions, budget *int, visited map[string]bool, ids []string) (string, error) {
	if options.Studio == nil || len(ids) != 2 || ids[0] == ids[1] || *budget < 5 {
		return "", errors.New("parallel advisory budget or targets unavailable")
	}
	allowed := map[string]bool{}
	for _, id := range parallelTargets(options.Studio.Config, options.Studio.Current, visited) {
		allowed[id] = true
	}
	for _, id := range ids {
		if !allowed[id] {
			return "", errors.New("parallel advisor not allowed")
		}
	}
	*budget -= 4
	results := make([]advisoryResult, 2)
	var wg sync.WaitGroup
	for i, id := range ids {
		p, _ := options.Studio.Config.Find(id)
		p.Delegates = nil
		p.CustomTools = nil
		p.HumanHandoff = false
		p.ParallelAdvice = false
		p.Commerce = false
		p.Instructions += "\nProvide a concise advisory answer. Do not claim actions or business facts; use assigned evidence when available."
		wg.Add(1)
		go func(i int, p Profile) {
			defer wg.Done()
			local := 2
			child := RunOptions{Studio: &StudioRuntime{Config: options.Studio.Config, Current: p}, Embedding: options.Embedding, nextCall: options.nextCall, documentSearch: options.documentSearch, unified: options.unified, runtimeName: options.runtimeName, metrics: options.metrics, Workspace: options.Workspace, AgentRevision: options.AgentRevision, ReadOnly: options.ReadOnly, Trace: func(t TraceStep) {
				if t.Runtime == "" {
					t.Runtime = options.runtimeName
				}
				results[i].Trace = append(results[i].Trace, t)
			}}
			results[i].Answer, results[i].Err = runAgent(ctx, c, question, nil, "", child, &local, map[string]bool{}, 0)
		}(i, p)
	}
	wg.Wait()
	parts := []string{}
	for i, r := range results {
		if options.Trace != nil {
			for _, t := range r.Trace {
				options.Trace(t)
			}
		}
		if r.Err != nil {
			continue
		}
		p, _ := options.Studio.Config.Find(ids[i])
		a := []rune(strings.TrimSpace(r.Answer))
		if len(a) > 2400 {
			a = a[:2400]
		}
		if len(a) > 0 {
			parts = append(parts, p.Name+":\n"+string(a))
		}
	}
	if len(parts) == 0 {
		return "", errors.New("parallel advisors failed")
	}
	if len(parts) < 2 {
		parts = append(parts, "One advisor was unavailable.")
	}
	answer := strings.Join(parts, "\n\n")
	if utf8.RuneCountInString(answer) > 6000 {
		return "", errors.New("advisor response too long")
	}
	return answer, nil
}
