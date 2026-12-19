package vector

import (
	"context"
	"encoding/json"
	"errors"
)

// QdrantStore adapts the existing Qdrant config/request path to VectorStore so
// larger installations can opt into external vector storage without changing
// retrieval callers.
type QdrantStore struct {
	Config Config
}

func NewQdrantStore(cfg Config) *QdrantStore { return &QdrantStore{Config: cfg} }

var _ VectorStore = (*QdrantStore)(nil)

func (s *QdrantStore) ensure(ctx context.Context, space EmbeddingSpace) error {
	if err := space.Validate(); err != nil {
		return err
	}
	if !s.Config.valid() {
		return errors.New("Qdrant vector store disabled or invalid")
	}
	if space.Provider != "voyage" || space.Model != s.Config.Model || space.Revision != s.Config.Revision || space.Dimensions != dimension {
		return errors.New("vector space does not match configured Qdrant collection")
	}
	return s.Config.Setup(ctx)
}

func vectorPointID(workspace, collection, id string) string {
	h := digest(workspace + "|" + collection + "|" + id)
	return h[:8] + "-" + h[8:12] + "-4" + h[13:16] + "-8" + h[17:20] + "-" + h[20:32]
}

func payloadFilter(query VectorQuery) map[string]any {
	return map[string]any{
		"must": []any{
			map[string]any{"key": "workspace", "match": map[string]any{"value": query.Workspace}},
			map[string]any{"key": "collection", "match": map[string]any{"value": query.Collection}},
			map[string]any{"key": "provider", "match": map[string]any{"value": query.Space.Provider}},
			map[string]any{"key": "model", "match": map[string]any{"value": query.Space.Model}},
			map[string]any{"key": "revision", "match": map[string]any{"value": query.Space.Revision}},
			map[string]any{"key": "dimensions", "match": map[string]any{"value": query.Space.Dimensions}},
			map[string]any{"key": "preprocess_version", "match": map[string]any{"value": query.Space.PreprocessVersion}},
			map[string]any{"key": "task_type", "match": map[string]any{"value": query.Space.TaskType}},
		},
	}
}

func (s *QdrantStore) Upsert(ctx context.Context, records []VectorRecord) error {
	if len(records) == 0 || len(records) > 100 {
		return errors.New("Qdrant upsert requires 1-100 records")
	}
	for _, record := range records {
		if err := validateRecord(record); err != nil {
			return err
		}
		if err := s.ensure(ctx, record.Space); err != nil {
			return err
		}
	}
	points := make([]any, 0, len(records))
	for _, record := range records {
		points = append(points, map[string]any{
			"id": vectorPointID(record.Workspace, record.Collection, record.ID), "vector": record.Vector,
			"payload": map[string]any{
				"record_id": record.ID, "workspace": record.Workspace, "collection": record.Collection,
				"offering_id": record.OfferingID, "provider": record.Space.Provider, "model": record.Space.Model,
				"revision": record.Space.Revision, "dimensions": record.Space.Dimensions,
				"preprocess_version": record.Space.PreprocessVersion, "task_type": record.Space.TaskType,
				"payload_hash": record.PayloadHash, "version": s.Config.version(),
			},
		})
	}
	_, _, err := s.Config.q(ctx, "PUT", s.Config.path()+"/points?wait=true", map[string]any{"points": points})
	return err
}

func (s *QdrantStore) Query(ctx context.Context, query VectorQuery) ([]VectorMatch, error) {
	if query.Workspace == "" || query.Collection == "" || query.Limit < 1 || query.Limit > 200 {
		return nil, errors.New("invalid Qdrant vector query")
	}
	if err := validateEmbeddingVector(query.Space, query.Vector); err != nil {
		return nil, err
	}
	if err := s.ensure(ctx, query.Space); err != nil {
		return nil, err
	}
	body := map[string]any{"query": query.Vector, "limit": query.Limit, "with_payload": true, "filter": payloadFilter(query)}
	if len(query.OfferingIDs) > 0 {
		values := make([]any, len(query.OfferingIDs))
		for i, id := range query.OfferingIDs {
			values[i] = id
		}
		body["filter"] = map[string]any{"must": append(payloadFilter(query)["must"].([]any), map[string]any{"key": "offering_id", "match": map[string]any{"any": values}})}
	}
	res, _, err := s.Config.q(ctx, "POST", s.Config.path()+"/points/query", body)
	if err != nil {
		return nil, err
	}
	var result struct {
		Points []struct {
			ID      string  `json:"id"`
			Score   float64 `json:"score"`
			Payload struct {
				RecordID          string `json:"record_id"`
				Workspace         string `json:"workspace"`
				Collection        string `json:"collection"`
				OfferingID        int64  `json:"offering_id"`
				Provider          string `json:"provider"`
				Model             string `json:"model"`
				Revision          string `json:"revision"`
				Dimensions        int    `json:"dimensions"`
				PreprocessVersion string `json:"preprocess_version"`
				TaskType          string `json:"task_type"`
				PayloadHash       string `json:"payload_hash"`
			} `json:"payload"`
		} `json:"points"`
	}
	if json.Unmarshal(res.Result, &result) != nil {
		return nil, errors.New("invalid Qdrant search response")
	}
	matches := []VectorMatch{}
	for _, point := range result.Points {
		p := point.Payload
		space := EmbeddingSpace{Provider: p.Provider, Model: p.Model, Revision: p.Revision, Dimensions: p.Dimensions, PreprocessVersion: p.PreprocessVersion, TaskType: p.TaskType}
		if p.Workspace != query.Workspace || p.Collection != query.Collection || !space.Compatible(query.Space) {
			continue
		}
		matches = append(matches, VectorMatch{
			Record: VectorRecord{ID: p.RecordID, Workspace: p.Workspace, Collection: p.Collection, OfferingID: p.OfferingID, Space: space, PayloadHash: p.PayloadHash},
			Score:  point.Score,
		})
	}
	return matches, nil
}

func (s *QdrantStore) Delete(ctx context.Context, workspace, collection, id string) error {
	if workspace == "" || collection == "" || id == "" || !s.Config.valid() {
		return errors.New("invalid Qdrant delete")
	}
	if err := s.Config.Setup(ctx); err != nil {
		return err
	}
	_, _, err := s.Config.q(ctx, "POST", s.Config.path()+"/points/delete?wait=true", map[string]any{
		"points": []string{vectorPointID(workspace, collection, id)},
	})
	return err
}
