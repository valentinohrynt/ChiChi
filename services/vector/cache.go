package vector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

type EmbeddingCacheKey struct {
	Workspace         string `json:"workspace,omitempty"`
	SourceHash        string `json:"source_hash"`
	Provider          string `json:"provider"`
	Model             string `json:"model"`
	Revision          string `json:"revision,omitempty"`
	Dimensions        int    `json:"dimensions"`
	PreprocessVersion string `json:"preprocess_version"`
	TaskType          string `json:"task_type"`
}

func (k EmbeddingCacheKey) Validate() error {
	if len(k.SourceHash) != 64 || k.Provider == "" || k.Model == "" || k.Dimensions < 1 || k.Dimensions > 8192 || k.PreprocessVersion == "" || k.TaskType == "" {
		return errors.New("invalid embedding cache key")
	}
	return nil
}

func (k EmbeddingCacheKey) Hash() string {
	raw, _ := json.Marshal(k)
	return sha256Hex(raw)
}

func (k EmbeddingCacheKey) space() EmbeddingSpace {
	return EmbeddingSpace{Provider: k.Provider, Model: k.Model, Revision: k.Revision, Dimensions: k.Dimensions, PreprocessVersion: k.PreprocessVersion, TaskType: k.TaskType}
}

type EmbeddingCache interface {
	Get(ctx context.Context, key EmbeddingCacheKey) ([]float32, bool, error)
	Put(ctx context.Context, key EmbeddingCacheKey, vector []float32) error
	Invalidate(ctx context.Context, provider, model string) error
}

type MemoryEmbeddingCache struct {
	mu      sync.RWMutex
	entries map[string]memoryCacheEntry
}

type memoryCacheEntry struct {
	vector   []float32
	provider string
	model    string
}

func NewMemoryEmbeddingCache() *MemoryEmbeddingCache {
	return &MemoryEmbeddingCache{entries: map[string]memoryCacheEntry{}}
}

func (m *MemoryEmbeddingCache) Get(_ context.Context, key EmbeddingCacheKey) ([]float32, bool, error) {
	if err := key.Validate(); err != nil {
		return nil, false, err
	}
	m.mu.RLock()
	entry, ok := m.entries[key.Hash()]
	m.mu.RUnlock()
	if !ok {
		return nil, false, nil
	}
	return append([]float32(nil), entry.vector...), true, nil
}

func (m *MemoryEmbeddingCache) Put(_ context.Context, key EmbeddingCacheKey, vector []float32) error {
	if err := key.Validate(); err != nil {
		return err
	}
	if err := validateEmbeddingVector(key.space(), vector); err != nil {
		return err
	}
	m.mu.Lock()
	if len(m.entries) > 10000 {
		m.entries = map[string]memoryCacheEntry{}
	}
	m.entries[key.Hash()] = memoryCacheEntry{vector: append([]float32(nil), vector...), provider: key.Provider, model: key.Model}
	m.mu.Unlock()
	return nil
}

func (m *MemoryEmbeddingCache) Invalidate(_ context.Context, provider, model string) error {
	m.mu.Lock()
	for key, entry := range m.entries {
		if entry.provider == provider && (model == "" || entry.model == model) {
			delete(m.entries, key)
		}
	}
	m.mu.Unlock()
	return nil
}

// DBEmbeddingCache stores encrypted cached vectors keyed by image hash,
// provider/model/revision, dimensions, preprocessing and task. Changing any
// of these dimensions automatically misses instead of reusing a stale vector.
type DBEmbeddingCache struct {
	TTL time.Duration
}

func NewDBEmbeddingCache() *DBEmbeddingCache { return &DBEmbeddingCache{TTL: 30 * 24 * time.Hour} }

type cacheRow struct {
	Ciphertext string    `db:"ciphertext"`
	ExpiresAt  time.Time `db:"expires_at"`
}

func (c *DBEmbeddingCache) Get(ctx context.Context, key EmbeddingCacheKey) ([]float32, bool, error) {
	if err := key.Validate(); err != nil {
		return nil, false, err
	}
	rows, err := db.Select[cacheRow](ctx, "select ciphertext,expires_at from chichi_embedding_cache where cache_key=? and expires_at>?", key.Hash(), time.Now().UTC())
	if err != nil {
		return nil, false, err
	}
	if len(rows) != 1 {
		return nil, false, nil
	}
	raw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if err != nil {
		return nil, false, err
	}
	var vector []float32
	if err := json.Unmarshal([]byte(raw), &vector); err != nil {
		return nil, false, errors.New("cached embedding corrupted")
	}
	if err := validateEmbeddingVector(key.space(), vector); err != nil {
		return nil, false, nil
	}
	return vector, true, nil
}

func (c *DBEmbeddingCache) Put(ctx context.Context, key EmbeddingCacheKey, vector []float32) error {
	if err := key.Validate(); err != nil {
		return err
	}
	if err := validateEmbeddingVector(key.space(), vector); err != nil {
		return err
	}
	raw, err := json.Marshal(vector)
	if err != nil {
		return err
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	ttl := c.TTL
	if ttl <= 0 || ttl > 180*24*time.Hour {
		ttl = 30 * 24 * time.Hour
	}
	acquired, err := cache.Lock("chichi:embedding-cache:"+key.Hash(), 10*time.Second).Run(ctx, func(ctx context.Context) error {
		_, err := db.Exec(ctx, "delete from chichi_embedding_cache where cache_key=?", key.Hash())
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, "insert into chichi_embedding_cache (cache_key,source_hash,provider,model,revision,dimensions,preprocess_version,task_type,ciphertext,expires_at,created_at) values (?,?,?,?,?,?,?,?,?,?,?)",
			key.Hash(), key.SourceHash, key.Provider, key.Model, key.Revision, key.Dimensions, key.PreprocessVersion, key.TaskType, sealed, now.Add(ttl), now)
		return err
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("embedding cache busy")
	}
	return nil
}

func (c *DBEmbeddingCache) Invalidate(ctx context.Context, provider, model string) error {
	if provider == "" || len(provider) > 64 || len(model) > 191 {
		return fmt.Errorf("invalid embedding cache invalidation key")
	}
	_, err := db.Exec(ctx, "delete from chichi_embedding_cache where provider=? and (?='' or model=?)", provider, model, model)
	return err
}

func (c *DBEmbeddingCache) PurgeExpired(ctx context.Context) error {
	_, err := db.Exec(ctx, "delete from chichi_embedding_cache where expires_at<?", time.Now().UTC())
	return err
}
