package agent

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
