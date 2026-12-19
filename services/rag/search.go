package rag

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"sync"
	"unicode"
)

type SearchMode string

const (
	ModeLexical  SearchMode = "lexical"
	ModeSemantic SearchMode = "semantic"
	ModeHybrid   SearchMode = "hybrid"
)

type RerankPolicy struct {
	Always      bool    `json:"always,omitempty"`
	MinScore    float64 `json:"min_score,omitempty"`
	MinScoreGap float64 `json:"min_score_gap,omitempty"`
}

type Reranker interface {
	Rerank(ctx context.Context, query string, candidates []Result, topK int) ([]Result, error)
}

type QueryRewriter interface {
	Rewrite(ctx context.Context, query string, history []string) (string, error)
}

type SearchOptions struct {
	Mode         SearchMode     `json:"mode,omitempty"`
	TopK         int            `json:"top_k,omitempty"`
	CandidateK   int            `json:"candidate_k,omitempty"`
	Filter       MetadataFilter `json:"filter"`
	Rerank       bool           `json:"rerank,omitempty"`
	RerankPolicy RerankPolicy   `json:"rerank_policy,omitempty"`
	Rewrite      bool           `json:"rewrite,omitempty"`
	History      []string       `json:"history,omitempty"`
}

type Result struct {
	Chunk         Chunk   `json:"chunk"`
	Score         float64 `json:"score"`
	LexicalScore  float64 `json:"lexical_score,omitempty"`
	SemanticScore float64 `json:"semantic_score,omitempty"`
	LexicalRank   int     `json:"lexical_rank,omitempty"`
	SemanticRank  int     `json:"semantic_rank,omitempty"`
	Reranked      bool    `json:"reranked,omitempty"`
}

type SearchResponse struct {
	Results           []Result `json:"results"`
	OriginalQuery     string   `json:"original_query"`
	UsedQuery         string   `json:"used_query"`
	RewriteApplied    bool     `json:"rewrite_applied"`
	Reranked          bool     `json:"reranked"`
	Candidates        int      `json:"candidates"`
	SemanticFallback  bool     `json:"semantic_fallback,omitempty"`
	EmbeddingProvider string   `json:"embedding_provider,omitempty"`
	EmbeddingModel    string   `json:"embedding_model,omitempty"`
}

type indexedChunk struct {
	chunk     Chunk
	vector    []float32
	hasVector bool
	meta      EmbeddingMeta
}

type Index struct {
	mu        sync.RWMutex
	workspace string
	chunks    []indexedChunk
	meta      *EmbeddingMeta
	Embedder  EmbeddingProvider
	Reranker  Reranker
	Rewriter  QueryRewriter
}

func NewIndex(workspace string, embedder EmbeddingProvider) *Index {
	return &Index{workspace: workspace, Embedder: embedder}
}

// Add appends chunks and validates embedding compatibility. Vectors from
// incompatible providers/models/revisions/dimensions are rejected.
func (i *Index) Add(chunks []Chunk, vectors [][]float32, meta EmbeddingMeta) error {
	if len(chunks) == 0 || len(chunks) > 2000 {
		return errors.New("add requires 1-2000 chunks")
	}
	if i.workspace != "" {
		for _, chunk := range chunks {
			if chunk.Workspace != i.workspace {
				return errors.New("chunk workspace mismatch")
			}
		}
	}
	if len(vectors) > 0 {
		if err := meta.Validate(); err != nil {
			return err
		}
		if err := validateVectors(meta, vectors, len(chunks)); err != nil {
			return err
		}
		if i.Embedder != nil && !meta.Compatible(i.Embedder.Meta()) {
			return errors.New("embedding metadata does not match configured embedder")
		}
		i.mu.Lock()
		defer i.mu.Unlock()
		if i.meta != nil && !i.meta.Compatible(meta) {
			return errors.New("refusing to mix incompatible embedding spaces")
		}
		if i.meta == nil {
			copyMeta := meta
			i.meta = &copyMeta
		}
		for index, chunk := range chunks {
			i.chunks = append(i.chunks, indexedChunk{chunk: chunk, vector: append([]float32(nil), vectors[index]...), hasVector: true, meta: meta})
		}
		return nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	for _, chunk := range chunks {
		i.chunks = append(i.chunks, indexedChunk{chunk: chunk})
	}
	return nil
}

// ReplaceDocument atomically replaces all chunks for one document and keeps
// embedding space compatibility checks identical to Add.
func (i *Index) ReplaceDocument(chunks []Chunk, vectors [][]float32, meta EmbeddingMeta) error {
	if len(chunks) == 0 {
		return i.DeleteDocument("")
	}
	docID := chunks[0].DocumentID
	if docID == "" {
		return errors.New("document ID required")
	}
	for _, chunk := range chunks {
		if chunk.DocumentID != docID {
			return errors.New("all replacement chunks must share one document ID")
		}
	}
	// Validate in a temporary index before mutating live state.
	tmp := NewIndex(i.workspace, i.Embedder)
	i.mu.RLock()
	if i.meta != nil {
		copyMeta := *i.meta
		tmp.meta = &copyMeta
	}
	i.mu.RUnlock()
	if err := tmp.Add(chunks, vectors, meta); err != nil {
		return err
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	kept := make([]indexedChunk, 0, len(i.chunks))
	for _, entry := range i.chunks {
		if entry.chunk.DocumentID != docID {
			kept = append(kept, entry)
		}
	}
	i.chunks = append(kept, tmp.chunks...)
	return nil
}

func (i *Index) DeleteDocument(documentID string) error {
	if strings.TrimSpace(documentID) == "" {
		return errors.New("document ID required")
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	kept := make([]indexedChunk, 0, len(i.chunks))
	for _, entry := range i.chunks {
		if entry.chunk.DocumentID != documentID {
			kept = append(kept, entry)
		}
	}
	i.chunks = kept
	return nil
}

func tokenize(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if field != "" && len([]rune(field)) <= 64 {
			out = append(out, field)
		}
	}
	return out
}

func cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	dot, na, nb := 0.0, 0.0, 0.0
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na <= 0 || nb <= 0 || math.IsNaN(dot) || math.IsInf(dot, 0) {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func lexicalRanking(query string, entries []indexedChunk) []Result {
	queryTerms := tokenize(query)
	if len(queryTerms) == 0 {
		return nil
	}
	querySet := map[string]int{}
	for _, term := range queryTerms {
		querySet[term]++
	}
	df := map[string]int{}
	chunkTerms := make([][]string, len(entries))
	totalLen := 0
	for i, entry := range entries {
		terms := tokenize(entry.chunk.Content)
		chunkTerms[i] = terms
		totalLen += len(terms)
		seen := map[string]bool{}
		for _, term := range terms {
			if _, relevant := querySet[term]; relevant && !seen[term] {
				df[term]++
				seen[term] = true
			}
		}
	}
	if len(entries) == 0 {
		return nil
	}
	avgLen := float64(totalLen) / float64(len(entries))
	if avgLen <= 0 {
		avgLen = 1
	}
	results := make([]Result, 0, len(entries))
	for i, entry := range entries {
		tf := map[string]int{}
		for _, term := range chunkTerms[i] {
			if _, relevant := querySet[term]; relevant {
				tf[term]++
			}
		}
		if len(tf) == 0 {
			continue
		}
		score := 0.0
		dl := float64(len(chunkTerms[i]))
		if dl <= 0 {
			dl = 1
		}
		for term := range tf {
			idf := math.Log(float64(len(entries)+1)/float64(df[term]+1)) + 1.0
			freq := float64(tf[term])
			score += idf * (freq * 2.2) / (freq + 1.2*(1-0.75+0.75*dl/avgLen))
		}
		results = append(results, Result{Chunk: entry.chunk, LexicalScore: score, Score: score})
	}
	sort.SliceStable(results, func(a, b int) bool {
		if results[a].Score != results[b].Score {
			return results[a].Score > results[b].Score
		}
		return results[a].Chunk.ID < results[b].Chunk.ID
	})
	return results
}

func semanticRanking(queryVector []float32, entries []indexedChunk) []Result {
	results := []Result{}
	for _, entry := range entries {
		if !entry.hasVector {
			continue
		}
		score := cosine(queryVector, entry.vector)
		if score <= 0 {
			continue
		}
		results = append(results, Result{Chunk: entry.chunk, SemanticScore: score, Score: score})
	}
	sort.SliceStable(results, func(a, b int) bool {
		if results[a].Score != results[b].Score {
			return results[a].Score > results[b].Score
		}
		return results[a].Chunk.ID < results[b].Chunk.ID
	})
	return results
}

// Search runs lexical, semantic or hybrid retrieval with mandatory workspace
// filtering, optional query rewrite (constraint-guarded) and conditional
// reranking.
func (i *Index) Search(ctx context.Context, query string, opts SearchOptions) (SearchResponse, error) {
	if strings.TrimSpace(query) == "" || len(query) > 2000 {
		return SearchResponse{}, errors.New("query empty or too large")
	}
	mode := opts.Mode
	if mode == "" {
		mode = ModeHybrid
	}
	if mode != ModeLexical && mode != ModeSemantic && mode != ModeHybrid {
		return SearchResponse{}, errors.New("unsupported retrieval mode")
	}
	topK := opts.TopK
	if topK == 0 {
		topK = 5
	}
	if topK < 1 || topK > 50 {
		return SearchResponse{}, errors.New("top_k must be 1-50")
	}
	candidateK := opts.CandidateK
	if candidateK == 0 {
		candidateK = topK * 5
		if candidateK < 30 {
			candidateK = 30
		}
	}
	if candidateK < topK || candidateK > 200 {
		return SearchResponse{}, errors.New("candidate_k out of range")
	}
	if opts.RerankPolicy.MinScore < 0 || opts.RerankPolicy.MinScoreGap < 0 {
		return SearchResponse{}, errors.New("invalid rerank policy")
	}
	filter := opts.Filter
	if filter.Workspace == "" {
		filter.Workspace = i.workspace
	}
	if filter.Workspace == "" {
		return SearchResponse{}, errors.New("workspace filter required")
	}
	originalQuery := query
	usedQuery := query
	rewriteApplied := false
	if opts.Rewrite && i.Rewriter != nil {
		rewritten, err := i.Rewriter.Rewrite(ctx, query, opts.History)
		if err != nil {
			return SearchResponse{}, err
		}
		guard := RewriteQuery(query, rewritten)
		if guard.Applied {
			usedQuery, rewriteApplied = rewritten, true
		}
	}
	i.mu.RLock()
	entries := make([]indexedChunk, 0, len(i.chunks))
	for _, entry := range i.chunks {
		if filter.Matches(entry.chunk) {
			entries = append(entries, entry)
		}
	}
	embedder := i.Embedder
	meta := i.meta
	i.mu.RUnlock()
	response := SearchResponse{OriginalQuery: originalQuery, UsedQuery: usedQuery, RewriteApplied: rewriteApplied, Candidates: len(entries)}
	if len(entries) == 0 {
		return response, nil
	}
	if meta != nil {
		response.EmbeddingProvider = meta.Provider
		response.EmbeddingModel = meta.Model
	}

	var lexical, semantic []Result
	if mode == ModeLexical || mode == ModeHybrid {
		lexical = lexicalRanking(usedQuery, entries)
	}
	if mode == ModeSemantic || mode == ModeHybrid {
		useSemantic := true
		if embedder == nil || meta == nil {
			useSemantic = false
		}
		if useSemantic {
			vectors, err := embedder.Embed(ctx, []string{usedQuery}, "query")
			if err != nil {
				return SearchResponse{}, err
			}
			if err := validateVectors(embedder.Meta(), vectors, 1); err != nil {
				return SearchResponse{}, err
			}
			if !meta.Compatible(embedder.Meta()) {
				return SearchResponse{}, errors.New("query embedding space does not match index")
			}
			semantic = semanticRanking(vectors[0], entries)
		}
		if !useSemantic {
			if mode == ModeSemantic {
				return SearchResponse{}, errors.New("semantic retrieval is not configured")
			}
			response.SemanticFallback = true
		}
	}
	var fused []Result
	switch mode {
	case ModeLexical:
		fused = lexical
	case ModeSemantic:
		fused = semantic
	case ModeHybrid:
		if len(semantic) == 0 {
			// Degrade cleanly when semantic results are unavailable, retaining
			// lexical ranking and explicitly marking fallback.
			response.SemanticFallback = true
			fused = lexical
		} else {
			fused = reciprocalRankFusion(lexical, semantic, candidateK)
		}
	}
	if len(fused) > candidateK {
		fused = fused[:candidateK]
	}
	reranked := false
	if opts.Rerank && i.Reranker != nil && shouldRerank(fused, opts.RerankPolicy) {
		updated, err := i.Reranker.Rerank(ctx, usedQuery, fused, topK)
		if err != nil {
			return SearchResponse{}, err
		}
		for index := range updated {
			updated[index].Reranked = true
		}
		fused = updated
		reranked = true
	}
	if len(fused) > topK {
		fused = fused[:topK]
	}
	response.Results = fused
	response.Reranked = reranked
	return response, nil
}

func reciprocalRankFusion(lexical, semantic []Result, limit int) []Result {
	const k = 60.0
	byID := map[string]*Result{}
	order := []string{}
	get := func(result Result) *Result {
		if existing, ok := byID[result.Chunk.ID]; ok {
			return existing
		}
		copyResult := result
		copyResult.Score = 0
		byID[result.Chunk.ID] = &copyResult
		order = append(order, result.Chunk.ID)
		return &copyResult
	}
	for index, result := range lexical {
		if index >= limit {
			break
		}
		entry := get(result)
		entry.LexicalScore, entry.LexicalRank = result.LexicalScore, index+1
		entry.Score += 1.0 / (k + float64(index+1))
	}
	for index, result := range semantic {
		if index >= limit {
			break
		}
		entry := get(result)
		entry.SemanticScore, entry.SemanticRank = result.SemanticScore, index+1
		entry.Score += 1.0 / (k + float64(index+1))
	}
	out := make([]Result, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Score != out[b].Score {
			return out[a].Score > out[b].Score
		}
		return out[a].Chunk.ID < out[b].Chunk.ID
	})
	return out
}

func shouldRerank(results []Result, policy RerankPolicy) bool {
	if len(results) < 2 {
		return false
	}
	if policy.Always {
		return true
	}
	minScore := policy.MinScore
	if minScore == 0 {
		minScore = 0.02
	}
	minGap := policy.MinScoreGap
	if minGap == 0 {
		minGap = 0.004
	}
	if results[0].Score < minScore {
		return true
	}
	return results[0].Score-results[1].Score < minGap
}

// OverlapReranker is a deterministic local reranker that boosts exact phrase
// and term coverage. It is useful when no external rerank provider is set.
type OverlapReranker struct{}

func (OverlapReranker) Rerank(_ context.Context, query string, candidates []Result, topK int) ([]Result, error) {
	terms := tokenize(query)
	if len(terms) == 0 {
		return candidates, nil
	}
	normalizedQuery := strings.ToLower(strings.TrimSpace(query))
	out := make([]Result, len(candidates))
	copy(out, candidates)
	for index := range out {
		content := strings.ToLower(out[index].Chunk.Content)
		matched := 0
		for _, term := range terms {
			if strings.Contains(content, term) {
				matched++
			}
		}
		coverage := float64(matched) / float64(len(terms))
		phrase := 0.0
		if len(normalizedQuery) >= 4 && strings.Contains(content, normalizedQuery) {
			phrase = 1.0
		}
		out[index].Score = out[index].Score*0.4 + coverage*0.8 + phrase*0.5
		out[index].Reranked = true
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Score != out[b].Score {
			return out[a].Score > out[b].Score
		}
		return out[a].Chunk.ID < out[b].Chunk.ID
	})
	if topK > 0 && len(out) > topK {
		out = out[:topK]
	}
	return out, nil
}
