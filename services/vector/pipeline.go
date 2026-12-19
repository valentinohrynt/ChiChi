package vector

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
)

type ImageEmbedder interface {
	Space() EmbeddingSpace
	EmbedImage(ctx context.Context, image ProcessedImage) ([]float32, error)
}

// VoyageImageEmbedder wraps Voyage's multimodal embeddings endpoint without
// changing the legacy Config.Search path.
type VoyageImageEmbedder struct {
	Config Config
}

func (v VoyageImageEmbedder) Space() EmbeddingSpace {
	revision := v.Config.Revision
	return EmbeddingSpace{Provider: "voyage", Model: v.Config.Model, Revision: revision, Dimensions: dimension, PreprocessVersion: PreprocessVersion, TaskType: "query"}
}

func (v VoyageImageEmbedder) EmbedImage(ctx context.Context, image ProcessedImage) ([]float32, error) {
	space := v.Space()
	if err := space.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(v.Config.VoyageKey) == "" || strings.TrimSpace(v.Config.Model) == "" {
		return nil, errors.New("Voyage multimodal configuration required")
	}
	if len(image.SourceBytes) == 0 {
		return nil, errors.New("processed image source missing")
	}
	payload := map[string]any{
		"model": v.Config.Model, "input_type": "query", "truncation": false,
		"inputs": []any{map[string]any{"content": []any{map[string]any{"type": "image_base64", "image_base64": "data:" + image.MIME + ";base64," + base64.StdEncoding.EncodeToString(image.SourceBytes)}}}},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, "https://api.voyageai.com/v1/multimodalembeddings", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+v.Config.VoyageKey)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 20 * time.Second, Transport: v.Config.Transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("embedding redirects denied")
	}}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("image embedding request failed")
	}
	defer res.Body.Close()
	responseRaw, err := io.ReadAll(io.LimitReader(res.Body, 2*1024*1024+1))
	if err != nil || len(responseRaw) > 2*1024*1024 || res.StatusCode != 200 {
		return nil, fmt.Errorf("image embedding service returned HTTP %d", res.StatusCode)
	}
	var parsed struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(responseRaw, &parsed); err != nil || len(parsed.Data) != 1 || len(parsed.Data[0].Embedding) != dimension {
		return nil, errors.New("invalid image embedding response")
	}
	vector := make([]float32, dimension)
	norm := 0.0
	for i, value := range parsed.Data[0].Embedding {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, errors.New("invalid image embedding value")
		}
		norm += value * value
		vector[i] = float32(value)
	}
	if norm <= 0 || math.IsInf(norm, 0) {
		return nil, errors.New("invalid image embedding norm")
	}
	if err := validateEmbeddingVector(space, vector); err != nil {
		return nil, err
	}
	return vector, nil
}

type VisualSearchOptions struct {
	TopK           int     `json:"top_k,omitempty"`
	Candidates     int     `json:"candidates,omitempty"`
	PHashThreshold int     `json:"phash_threshold,omitempty"`
	MinVectorScore float64 `json:"min_vector_score,omitempty"`
	IncludeSimilar bool    `json:"include_similar,omitempty"`
}

type VisualMatch struct {
	Offering      Offering `json:"offering"`
	Score         float64  `json:"score"`
	Exact         bool     `json:"exact,omitempty"`
	Verification  string   `json:"verification"`
	PHashDistance int      `json:"phash_distance,omitempty"`
	VectorScore   float64  `json:"vector_score,omitempty"`
	Reranked      bool     `json:"reranked,omitempty"`
}

type VisualSearchResult struct {
	Matches         []VisualMatch  `json:"matches"`
	Image           ProcessedImage `json:"image"`
	ExactResolved   bool           `json:"exact_resolved"`
	EmbeddingCached bool           `json:"embedding_cached"`
	VectorUsed      bool           `json:"vector_used"`
	Reranked        bool           `json:"reranked"`
	Warnings        []string       `json:"warnings,omitempty"`
}

type VisualPipeline struct {
	Workspace        string
	Collection       string
	Limits           ImageLimits
	HashEnabled      bool
	RerankEnabled    bool
	CacheEnabled     bool
	Embedder         ImageEmbedder
	VectorStore      VectorStore
	Cache            EmbeddingCache
	LookupExact      func(ctx context.Context, sourceHash, normalizedHash string) ([]Offering, error)
	LookupPerceptual func(ctx context.Context, phash, dhash uint64, threshold int) ([]Offering, error)
	LookupPublished  func(ctx context.Context, ids []int64) ([]Offering, error)
}

const visualColumns = "id,sku,kind,name,category,description,price_minor,currency,stock,image_hash,image_sha256,normalized_sha256,phash,dhash"

// AttachVisualImage validates/normalizes an image, stores the original for
// authorized operator preview, and records exact/perceptual hashes for the SKU.
func AttachVisualImage(ctx context.Context, sku string, raw []byte, limits ImageLimits) (ProcessedImage, error) {
	if strings.TrimSpace(sku) == "" {
		return ProcessedImage{}, errors.New("SKU required")
	}
	processed, err := PreprocessImage(raw, limits)
	if err != nil {
		return processed, err
	}
	hash, err := StoreImage(raw)
	if err != nil {
		return processed, err
	}
	res, err := db.Exec(ctx, "update chichi_offerings set image_hash=?,image_sha256=?,normalized_sha256=?,phash=?,dhash=?,updated_at=? where sku=?",
		hash, processed.SourceSHA256, processed.NormalizedSHA256, processed.PHashHex, processed.DHashHex, time.Now().UTC(), sku)
	if err != nil {
		return processed, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return processed, errors.New("SKU not found")
	}
	return processed, nil
}

func defaultLookupExact(ctx context.Context, sourceHash, normalizedHash string) ([]Offering, error) {
	return db.Select[Offering](ctx, "select "+visualColumns+" from chichi_offerings where published=? and (image_hash=? or image_sha256=? or normalized_sha256=?) order by id limit 10", true, sourceHash, sourceHash, normalizedHash)
}

func defaultLookupPerceptual(ctx context.Context, phash, dhash uint64, threshold int) ([]Offering, error) {
	rows, err := db.Select[Offering](ctx, "select "+visualColumns+" from chichi_offerings where published=? and phash is not null order by id limit 1000", true)
	if err != nil {
		return nil, err
	}
	out := []Offering{}
	for _, row := range rows {
		distance := 65
		if row.PHash != nil {
			if value, err := strconv.ParseUint(strings.TrimSpace(*row.PHash), 16, 64); err == nil {
				distance = HammingDistance(phash, value)
			}
		}
		if row.DHash != nil {
			if value, err := strconv.ParseUint(strings.TrimSpace(*row.DHash), 16, 64); err == nil {
				if d := HammingDistance(dhash, value); d < distance {
					distance = d
				}
			}
		}
		if distance <= threshold {
			out = append(out, row)
		}
	}
	return out, nil
}

func defaultLookupPublished(ctx context.Context, ids []int64) ([]Offering, error) {
	if len(ids) == 0 {
		return []Offering{}, nil
	}
	if len(ids) > 200 {
		ids = ids[:200]
	}
	return db.Select[Offering](ctx, "select "+visualColumns+" from chichi_offerings where published=? and id in (?) order by id limit 200", true, db.In(ids))
}

func hashDistanceToOffering(image ProcessedImage, offering Offering) int {
	distance := 65
	if offering.PHash != nil {
		if value, err := strconv.ParseUint(strings.TrimSpace(*offering.PHash), 16, 64); err == nil {
			distance = HammingDistance(image.PHash, value)
		}
	}
	if offering.DHash != nil {
		if value, err := strconv.ParseUint(strings.TrimSpace(*offering.DHash), 16, 64); err == nil {
			if d := HammingDistance(image.DHash, value); d < distance {
				distance = d
			}
		}
	}
	return distance
}

type visualCandidate struct {
	offering     *Offering
	exact        bool
	distance     int
	vector       float64
	score        float64
	verification string
}

// Search runs the visual pipeline: validation/preprocessing, exact SHA match,
// optional perceptual hash candidates, embedding cache, vector retrieval,
// authoritative SQL product verification and optional visual reranking.
func (p *VisualPipeline) Search(ctx context.Context, imageRaw []byte, opts VisualSearchOptions) (VisualSearchResult, error) {
	if p == nil {
		return VisualSearchResult{}, errors.New("visual pipeline not configured")
	}
	topK := opts.TopK
	if topK == 0 {
		topK = 5
	}
	if topK < 1 || topK > 50 {
		return VisualSearchResult{}, errors.New("top_k out of range")
	}
	candidatesCount := opts.Candidates
	if candidatesCount == 0 {
		candidatesCount = 30
	}
	if candidatesCount < topK || candidatesCount > 200 {
		return VisualSearchResult{}, errors.New("candidates out of range")
	}
	threshold := opts.PHashThreshold
	if threshold == 0 {
		threshold = 8
	}
	if threshold < 1 || threshold > 20 {
		return VisualSearchResult{}, errors.New("phash threshold out of range")
	}
	minVectorScore := opts.MinVectorScore
	if minVectorScore == 0 {
		minVectorScore = 0.35
	}
	if minVectorScore < 0 || minVectorScore > 1 {
		return VisualSearchResult{}, errors.New("vector score threshold out of range")
	}
	image, err := PreprocessImage(imageRaw, p.Limits)
	if err != nil {
		return VisualSearchResult{}, err
	}
	result := VisualSearchResult{Image: image}
	exactLookup := p.LookupExact
	if exactLookup == nil {
		exactLookup = defaultLookupExact
	}
	exact, err := exactLookup(ctx, image.SourceSHA256, image.NormalizedSHA256)
	if err != nil {
		return result, err
	}
	candidates := map[int64]*visualCandidate{}
	for i := range exact {
		offering := exact[i]
		if !offeringPublished(offering) {
			continue
		}
		candidates[offering.ID] = &visualCandidate{offering: &offering, exact: true, score: 1, verification: "exact_hash"}
	}
	if len(candidates) > 0 && !opts.IncludeSimilar {
		result.ExactResolved = true
		result.Matches = buildVisualMatches(candidates, topK, false)
		return result, nil
	}
	if p.HashEnabled {
		perceptualLookup := p.LookupPerceptual
		if perceptualLookup == nil {
			perceptualLookup = defaultLookupPerceptual
		}
		rows, err := perceptualLookup(ctx, image.PHash, image.DHash, threshold)
		if err != nil {
			return result, err
		}
		for i := range rows {
			offering := rows[i]
			if !offeringPublished(offering) {
				continue
			}
			distance := hashDistanceToOffering(image, offering)
			if distance > threshold {
				continue
			}
			score := 1.0 - float64(distance)/64.0
			if existing, ok := candidates[offering.ID]; ok {
				if score > existing.score {
					existing.score = score
				}
				existing.distance = distance
			} else {
				candidates[offering.ID] = &visualCandidate{offering: &offering, distance: distance, score: score, verification: "perceptual_hash"}
			}
		}
	}
	if p.Embedder != nil && p.VectorStore != nil {
		space := p.Embedder.Space()
		if err := space.Validate(); err != nil {
			return result, err
		}
		workspace := p.Workspace
		if workspace == "" {
			workspace = "default"
		}
		var vector []float32
		cacheKey := EmbeddingCacheKey{Workspace: workspace, SourceHash: image.NormalizedSHA256, Provider: space.Provider, Model: space.Model, Revision: space.Revision, Dimensions: space.Dimensions, PreprocessVersion: space.PreprocessVersion, TaskType: space.TaskType}
		if p.CacheEnabled && p.Cache != nil {
			if cached, ok, err := p.Cache.Get(ctx, cacheKey); err == nil && ok {
				vector, result.EmbeddingCached = cached, true
			}
		}
		if vector == nil {
			vector, err = p.Embedder.EmbedImage(ctx, image)
			if err != nil {
				return result, err
			}
			if err := validateEmbeddingVector(space, vector); err != nil {
				return result, err
			}
			if p.CacheEnabled && p.Cache != nil {
				if err := p.Cache.Put(ctx, cacheKey, vector); err != nil {
					result.Warnings = append(result.Warnings, "embedding cache write failed")
				}
			}
		}
		collection := p.Collection
		if collection == "" {
			collection = "chichi_products"
		}
		matches, err := p.VectorStore.Query(ctx, VectorQuery{Workspace: workspace, Collection: collection, Vector: vector, Space: space, Limit: candidatesCount})
		if err != nil {
			if len(candidates) == 0 {
				return result, err
			}
			result.Warnings = append(result.Warnings, "vector retrieval unavailable; returning hash candidates")
		} else {
			result.VectorUsed = true
			for _, match := range matches {
				if match.Score < minVectorScore {
					continue
				}
				offeringID := match.Record.OfferingID
				if existing, ok := candidates[offeringID]; ok {
					existing.vector = match.Score
					if existing.distance <= 64 {
						combined := 0.65*match.Score + 0.35*(1.0-float64(existing.distance)/64.0)
						if combined > existing.score {
							existing.score = combined
						}
					} else if match.Score > existing.score {
						existing.score = match.Score
					}
				} else {
					candidates[offeringID] = &visualCandidate{vector: match.Score, score: match.Score, distance: 65, verification: "vector_similarity"}
				}
			}
		}
	}
	if len(candidates) == 0 {
		return result, nil
	}
	ids := make([]int64, 0, len(candidates))
	for id := range candidates {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	publishedLookup := p.LookupPublished
	if publishedLookup == nil {
		publishedLookup = defaultLookupPublished
	}
	authoritative, err := publishedLookup(ctx, ids)
	if err != nil {
		return result, err
	}
	byID := map[int64]Offering{}
	for _, offering := range authoritative {
		if offeringPublished(offering) {
			byID[offering.ID] = offering
		}
	}
	for id, candidate := range candidates {
		offering, ok := byID[id]
		if !ok {
			delete(candidates, id)
			continue
		}
		candidate.offering = &offering
		if candidate.distance == 0 && !candidate.exact {
			candidate.distance = hashDistanceToOffering(image, offering)
		}
	}
	reranked := false
	if p.RerankEnabled && len(candidates) > 1 {
		for _, candidate := range candidates {
			if candidate.distance <= 64 {
				hashScore := 1.0 - float64(candidate.distance)/64.0
				if candidate.vector > 0 {
					candidate.score = 0.45*hashScore + 0.55*candidate.vector
				} else if candidate.score < hashScore {
					candidate.score = hashScore
				}
			}
			candidate.verification += "+visual_rerank"
		}
		reranked = true
	}
	result.Reranked = reranked
	result.Matches = buildVisualMatches(candidates, topK, reranked)
	return result, nil
}

func offeringPublished(offering Offering) bool {
	// Offering struct does not always load the published column in legacy
	// callers. Default lookups already filter published=true; overrides supply
	// only published records. A zero ID is invalid.
	return offering.ID > 0
}

func buildVisualMatches(candidates map[int64]*visualCandidate, topK int, reranked bool) []VisualMatch {
	matches := make([]VisualMatch, 0, len(candidates))
	seen := map[int64]bool{}
	for _, candidate := range candidates {
		if candidate == nil || candidate.offering == nil || seen[candidate.offering.ID] {
			continue
		}
		seen[candidate.offering.ID] = true
		matches = append(matches, VisualMatch{
			Offering: *candidate.offering, Score: candidate.score, Exact: candidate.exact,
			Verification: candidate.verification, PHashDistance: candidate.distance, VectorScore: candidate.vector, Reranked: reranked,
		})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score > matches[j].Score
		}
		return matches[i].Offering.ID < matches[j].Offering.ID
	})
	if len(matches) > topK {
		matches = matches[:topK]
	}
	return matches
}
