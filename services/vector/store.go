package vector

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math"
	"sort"
	"sync"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

type EmbeddingSpace struct {
	Provider          string `json:"provider"`
	Model             string `json:"model"`
	Revision          string `json:"revision,omitempty"`
	Dimensions        int    `json:"dimensions"`
	PreprocessVersion string `json:"preprocess_version"`
	TaskType          string `json:"task_type"`
}

func (s EmbeddingSpace) Validate() error {
	if s.Provider == "" || s.Model == "" || s.Dimensions < 1 || s.Dimensions > 8192 || s.PreprocessVersion == "" || s.TaskType == "" {
		return errors.New("invalid embedding space metadata")
	}
	return nil
}

func (s EmbeddingSpace) Compatible(other EmbeddingSpace) bool {
	return s == other
}

func validateEmbeddingVector(space EmbeddingSpace, vector []float32) error {
	if err := space.Validate(); err != nil {
		return err
	}
	if len(vector) != space.Dimensions {
		return errors.New("vector dimension mismatch")
	}
	norm := 0.0
	for _, value := range vector {
		f := float64(value)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return errors.New("vector contains invalid value")
		}
		norm += f * f
	}
	if norm == 0 || math.IsInf(norm, 0) {
		return errors.New("vector has zero or invalid norm")
	}
	return nil
}

func encodeVector(vector []float32) string {
	raw := make([]byte, len(vector)*4)
	for i, value := range vector {
		binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(value))
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func decodeVector(encoded string, dimensions int) ([]float32, error) {
	if dimensions < 1 || dimensions > 8192 {
		return nil, errors.New("invalid vector dimensions")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) != dimensions*4 {
		return nil, errors.New("invalid stored vector")
	}
	vector := make([]float32, dimensions)
	for i := range vector {
		vector[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return vector, nil
}

func vectorCosine(a, b []float32) float64 {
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

type VectorRecord struct {
	ID          string         `json:"id"`
	Workspace   string         `json:"workspace"`
	Collection  string         `json:"collection"`
	OfferingID  int64          `json:"offering_id"`
	Vector      []float32      `json:"-"`
	Space       EmbeddingSpace `json:"space"`
	PayloadHash string         `json:"payload_hash,omitempty"`
}

type VectorQuery struct {
	Workspace   string         `json:"workspace"`
	Collection  string         `json:"collection"`
	Vector      []float32      `json:"-"`
	Space       EmbeddingSpace `json:"space"`
	Limit       int            `json:"limit,omitempty"`
	OfferingIDs []int64        `json:"offering_ids,omitempty"`
}

type VectorMatch struct {
	Record VectorRecord `json:"record"`
	Score  float64      `json:"score"`
}

// VectorStore is the pluggable vector persistence/search contract. Qdrant and
// the embedded local store implement it; SQL product data remains
// authoritative regardless of vector score.
type VectorStore interface {
	Upsert(ctx context.Context, records []VectorRecord) error
	Query(ctx context.Context, query VectorQuery) ([]VectorMatch, error)
	Delete(ctx context.Context, workspace, collection, id string) error
}

// MemoryVectorStore is used in tests and small embedded experiments.
type MemoryVectorStore struct {
	mu      sync.RWMutex
	records map[string]VectorRecord
}

func NewMemoryVectorStore() *MemoryVectorStore {
	return &MemoryVectorStore{records: map[string]VectorRecord{}}
}

func vectorRecordKey(workspace, collection, id string) string {
	return workspace + "\x00" + collection + "\x00" + id
}

func validateRecord(record VectorRecord) error {
	if record.ID == "" || record.Workspace == "" || record.Collection == "" || record.OfferingID <= 0 {
		return errors.New("invalid vector record")
	}
	return validateEmbeddingVector(record.Space, record.Vector)
}

func (m *MemoryVectorStore) Upsert(_ context.Context, records []VectorRecord) error {
	if len(records) == 0 || len(records) > 1000 {
		return errors.New("upsert requires 1-1000 records")
	}
	for _, record := range records {
		if err := validateRecord(record); err != nil {
			return err
		}
	}
	m.mu.Lock()
	for _, record := range records {
		copyRecord := record
		copyRecord.Vector = append([]float32(nil), record.Vector...)
		m.records[vectorRecordKey(record.Workspace, record.Collection, record.ID)] = copyRecord
	}
	m.mu.Unlock()
	return nil
}

func (m *MemoryVectorStore) Query(_ context.Context, query VectorQuery) ([]VectorMatch, error) {
	if query.Workspace == "" || query.Collection == "" || query.Limit < 1 || query.Limit > 200 {
		return nil, errors.New("invalid vector query")
	}
	if err := validateEmbeddingVector(query.Space, query.Vector); err != nil {
		return nil, err
	}
	allowed := map[int64]bool{}
	for _, id := range query.OfferingIDs {
		allowed[id] = true
	}
	m.mu.RLock()
	matches := []VectorMatch{}
	for _, record := range m.records {
		if record.Workspace != query.Workspace || record.Collection != query.Collection || !record.Space.Compatible(query.Space) {
			continue
		}
		if len(allowed) > 0 && !allowed[record.OfferingID] {
			continue
		}
		score := vectorCosine(query.Vector, record.Vector)
		if score <= 0 {
			continue
		}
		copyRecord := record
		copyRecord.Vector = append([]float32(nil), record.Vector...)
		matches = append(matches, VectorMatch{Record: copyRecord, Score: score})
	}
	m.mu.RUnlock()
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score > matches[j].Score
		}
		return matches[i].Record.ID < matches[j].Record.ID
	})
	if len(matches) > query.Limit {
		matches = matches[:query.Limit]
	}
	return matches, nil
}

func (m *MemoryVectorStore) Delete(_ context.Context, workspace, collection, id string) error {
	m.mu.Lock()
	delete(m.records, vectorRecordKey(workspace, collection, id))
	m.mu.Unlock()
	return nil
}

type LocalVectorStore struct{}

func NewLocalVectorStore() *LocalVectorStore { return &LocalVectorStore{} }

var _ VectorStore = (*LocalVectorStore)(nil)

type localVectorRow struct {
	ID                string    `db:"id"`
	Workspace         string    `db:"workspace"`
	Collection        string    `db:"collection"`
	OfferingID        int64     `db:"offering_id"`
	Provider          string    `db:"provider"`
	Model             string    `db:"model"`
	Revision          string    `db:"revision"`
	Dimensions        int       `db:"dimensions"`
	PreprocessVersion string    `db:"preprocess_version"`
	TaskType          string    `db:"task_type"`
	PayloadHash       string    `db:"payload_hash"`
	Ciphertext        string    `db:"ciphertext"`
	UpdatedAt         time.Time `db:"updated_at"`
}

func (s *LocalVectorStore) Upsert(ctx context.Context, records []VectorRecord) error {
	if len(records) == 0 || len(records) > 500 {
		return errors.New("upsert requires 1-500 records")
	}
	for _, record := range records {
		if err := validateRecord(record); err != nil {
			return err
		}
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, record := range records {
			sealed, err := crypt.EncryptString(ctx, encodeVector(record.Vector))
			if err != nil {
				return err
			}
			if _, err := db.Exec(ctx, "delete from chichi_local_vectors where workspace=? and collection=? and id=?", record.Workspace, record.Collection, record.ID); err != nil {
				return err
			}
			_, err = db.Exec(ctx, "insert into chichi_local_vectors (id,workspace,collection,offering_id,provider,model,revision,dimensions,preprocess_version,task_type,payload_hash,ciphertext,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?,?)",
				record.ID, record.Workspace, record.Collection, record.OfferingID, record.Space.Provider, record.Space.Model, record.Space.Revision, record.Space.Dimensions, record.Space.PreprocessVersion, record.Space.TaskType, record.PayloadHash, sealed, time.Now().UTC())
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *LocalVectorStore) Query(ctx context.Context, query VectorQuery) ([]VectorMatch, error) {
	if query.Workspace == "" || query.Collection == "" || query.Limit < 1 || query.Limit > 200 {
		return nil, errors.New("invalid vector query")
	}
	if err := validateEmbeddingVector(query.Space, query.Vector); err != nil {
		return nil, err
	}
	rows, err := db.Select[localVectorRow](ctx, "select id,workspace,collection,offering_id,provider,model,revision,dimensions,preprocess_version,task_type,payload_hash,ciphertext,updated_at from chichi_local_vectors where workspace=? and collection=? and provider=? and model=? and revision=? and dimensions=? and preprocess_version=? and task_type=? order by updated_at desc limit 5000",
		query.Workspace, query.Collection, query.Space.Provider, query.Space.Model, query.Space.Revision, query.Space.Dimensions, query.Space.PreprocessVersion, query.Space.TaskType)
	if err != nil {
		return nil, err
	}
	allowed := map[int64]bool{}
	for _, id := range query.OfferingIDs {
		allowed[id] = true
	}
	matches := []VectorMatch{}
	for _, row := range rows {
		if len(allowed) > 0 && !allowed[row.OfferingID] {
			continue
		}
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		vector, err := decodeVector(raw, row.Dimensions)
		if err != nil {
			return nil, err
		}
		score := vectorCosine(query.Vector, vector)
		if score <= 0 {
			continue
		}
		space := EmbeddingSpace{Provider: row.Provider, Model: row.Model, Revision: row.Revision, Dimensions: row.Dimensions, PreprocessVersion: row.PreprocessVersion, TaskType: row.TaskType}
		record := VectorRecord{ID: row.ID, Workspace: row.Workspace, Collection: row.Collection, OfferingID: row.OfferingID, Vector: vector, Space: space, PayloadHash: row.PayloadHash}
		matches = append(matches, VectorMatch{Record: record, Score: score})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score > matches[j].Score
		}
		return matches[i].Record.ID < matches[j].Record.ID
	})
	if len(matches) > query.Limit {
		matches = matches[:query.Limit]
	}
	return matches, nil
}

func (s *LocalVectorStore) Delete(ctx context.Context, workspace, collection, id string) error {
	_, err := db.Exec(ctx, "delete from chichi_local_vectors where workspace=? and collection=? and id=?", workspace, collection, id)
	return err
}
