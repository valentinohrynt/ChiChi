package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"app/services/agent/providers"
)

// EmbeddingMeta records the exact embedding space. Vectors from incompatible
// provider/model/revision/dimension/task combinations must never be mixed.
type EmbeddingMeta struct {
	Provider          string `json:"provider"`
	Model             string `json:"model"`
	Revision          string `json:"provider_revision,omitempty"`
	Dimensions        int    `json:"dimensions"`
	TaskType          string `json:"task_type,omitempty"`
	PreprocessVersion string `json:"preprocess_version,omitempty"`
}

func (m EmbeddingMeta) Validate() error {
	if strings.TrimSpace(m.Provider) == "" || strings.TrimSpace(m.Model) == "" || m.Dimensions < 1 || m.Dimensions > 8192 {
		return errors.New("invalid embedding metadata")
	}
	return nil
}

func (m EmbeddingMeta) Compatible(other EmbeddingMeta) bool {
	return m.Provider == other.Provider && m.Model == other.Model && m.Revision == other.Revision &&
		m.Dimensions == other.Dimensions && m.TaskType == other.TaskType && m.PreprocessVersion == other.PreprocessVersion
}

type EmbeddingProvider interface {
	Meta() EmbeddingMeta
	Embed(ctx context.Context, inputs []string, inputType string) ([][]float32, error)
}

func validateVectors(meta EmbeddingMeta, vectors [][]float32, expected int) error {
	if err := meta.Validate(); err != nil {
		return err
	}
	if expected >= 0 && len(vectors) != expected {
		return errors.New("embedding count mismatch")
	}
	for _, vector := range vectors {
		if len(vector) != meta.Dimensions {
			return errors.New("embedding dimension mismatch")
		}
		norm := 0.0
		for _, value := range vector {
			f := float64(value)
			if math.IsNaN(f) || math.IsInf(f, 0) {
				return errors.New("embedding contains invalid value")
			}
			norm += f * f
		}
		if norm == 0 || math.IsInf(norm, 0) {
			return errors.New("embedding has zero or invalid norm")
		}
	}
	return nil
}

// ProviderEmbedder adapts the unified provider abstraction to embedding use.
type ProviderEmbedder struct {
	provider providers.Provider
	meta     EmbeddingMeta
}

func NewProviderEmbedder(provider providers.Provider, dimensions int, taskType string) (*ProviderEmbedder, error) {
	if provider == nil {
		return nil, errors.New("provider required")
	}
	_, ok := provider.(providers.Embedder)
	if !ok || !provider.Capabilities().Supports(providers.CapabilityEmbeddings) {
		return nil, errors.New("provider does not support embeddings")
	}
	cfg := provider.Config()
	meta := EmbeddingMeta{Provider: string(cfg.Type), Model: cfg.Model, Revision: cfg.Revision, Dimensions: dimensions, TaskType: taskType}
	if err := meta.Validate(); err != nil {
		return nil, err
	}
	return &ProviderEmbedder{provider: provider, meta: meta}, nil
}

func (p *ProviderEmbedder) Meta() EmbeddingMeta { return p.meta }

func (p *ProviderEmbedder) Embed(ctx context.Context, inputs []string, inputType string) ([][]float32, error) {
	if len(inputs) == 0 || len(inputs) > 128 {
		return nil, errors.New("embedding inputs must contain 1-128 texts")
	}
	for _, text := range inputs {
		if strings.TrimSpace(text) == "" || len(text) > 32000 {
			return nil, errors.New("invalid embedding input")
		}
	}
	embedder := p.provider.(providers.Embedder)
	response, err := embedder.Embed(ctx, providers.EmbeddingRequest{Model: p.meta.Model, InputType: inputType, Dimensions: p.meta.Dimensions, Inputs: inputs})
	if err != nil {
		return nil, err
	}
	if err := validateVectors(p.meta, response.Vectors, len(inputs)); err != nil {
		return nil, err
	}
	return response.Vectors, nil
}

type VoyageEmbeddingConfig struct {
	APIKey     string
	Model      string
	Revision   string
	BaseURL    string
	Dimensions int
	Timeout    time.Duration
	Transport  http.RoundTripper
}

type VoyageEmbedder struct {
	cfg  VoyageEmbeddingConfig
	meta EmbeddingMeta
}

func NewVoyageEmbedder(cfg VoyageEmbeddingConfig) (*VoyageEmbedder, error) {
	if strings.TrimSpace(cfg.APIKey) == "" || strings.TrimSpace(cfg.Model) == "" || cfg.Dimensions < 1 || cfg.Dimensions > 8192 {
		return nil, errors.New("invalid Voyage embedding configuration")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.voyageai.com/v1/embeddings"
	}
	if cfg.Timeout <= 0 || cfg.Timeout > 60*time.Second {
		cfg.Timeout = 20 * time.Second
	}
	meta := EmbeddingMeta{Provider: "voyage", Model: cfg.Model, Revision: cfg.Revision, Dimensions: cfg.Dimensions, TaskType: "text"}
	if err := meta.Validate(); err != nil {
		return nil, err
	}
	return &VoyageEmbedder{cfg: cfg, meta: meta}, nil
}

func (v *VoyageEmbedder) Meta() EmbeddingMeta { return v.meta }

func (v *VoyageEmbedder) Embed(ctx context.Context, inputs []string, inputType string) ([][]float32, error) {
	if len(inputs) == 0 || len(inputs) > 128 {
		return nil, errors.New("embedding inputs must contain 1-128 texts")
	}
	if inputType == "" {
		inputType = "document"
	}
	body := map[string]any{"model": v.meta.Model, "input": inputs, "input_type": inputType, "output_dimension": v.meta.Dimensions}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, v.cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, v.cfg.BaseURL, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+v.cfg.APIKey)
	client := &http.Client{Timeout: v.cfg.Timeout, Transport: v.cfg.Transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("embedding redirects denied")
	}}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embedding request failed: %w", err)
	}
	defer res.Body.Close()
	responseRaw, err := io.ReadAll(io.LimitReader(res.Body, 8*1024*1024+1))
	if err != nil || len(responseRaw) > 8*1024*1024 || res.StatusCode != 200 {
		return nil, fmt.Errorf("embedding service returned HTTP %d", res.StatusCode)
	}
	var parsed struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(responseRaw, &parsed); err != nil || len(parsed.Data) != len(inputs) {
		return nil, errors.New("invalid embedding response")
	}
	vectors := make([][]float32, len(inputs))
	for _, item := range parsed.Data {
		if item.Index < 0 || item.Index >= len(inputs) || vectors[item.Index] != nil {
			return nil, errors.New("invalid embedding response index")
		}
		vectors[item.Index] = item.Embedding
	}
	if err := validateVectors(v.meta, vectors, len(inputs)); err != nil {
		return nil, err
	}
	return vectors, nil
}

// EmbeddingRegistry resolves configured embedding providers by ID.
type EmbeddingRegistry struct {
	mu        sync.RWMutex
	providers map[string]EmbeddingProvider
}

func NewEmbeddingRegistry() *EmbeddingRegistry {
	return &EmbeddingRegistry{providers: map[string]EmbeddingProvider{}}
}

func (r *EmbeddingRegistry) Register(id string, provider EmbeddingProvider) error {
	if id == "" || provider == nil {
		return errors.New("invalid embedding provider")
	}
	if err := provider.Meta().Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	r.providers[id] = provider
	r.mu.Unlock()
	return nil
}

func (r *EmbeddingRegistry) Get(id string) (EmbeddingProvider, error) {
	r.mu.RLock()
	provider, ok := r.providers[id]
	r.mu.RUnlock()
	if !ok {
		return nil, errors.New("embedding provider not configured")
	}
	return provider, nil
}
