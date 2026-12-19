// Package rag implements advanced document and website retrieval: structure
// aware chunking, metadata filtering, hybrid lexical/semantic retrieval,
// query rewrite guards, optional reranking, pluggable embeddings and bounded
// website ingestion.
package rag

import (
	"errors"
	"strings"
	"time"
)

type SourceDocument struct {
	ID            string         `json:"id"`
	Workspace     string         `json:"workspace"`
	KnowledgeBase string         `json:"knowledge_base,omitempty"`
	Source        string         `json:"source"`
	Title         string         `json:"title"`
	Language      string         `json:"language,omitempty"`
	Tags          []string       `json:"tags,omitempty"`
	Status        string         `json:"status,omitempty"`
	ACL           []string       `json:"acl,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	CreatedAt     time.Time      `json:"created_at,omitempty"`
	UpdatedAt     time.Time      `json:"updated_at,omitempty"`
	Content       string         `json:"content"`
}

type Chunk struct {
	ID            string         `json:"id"`
	DocumentID    string         `json:"document_id"`
	Workspace     string         `json:"workspace"`
	KnowledgeBase string         `json:"knowledge_base,omitempty"`
	Source        string         `json:"source"`
	Title         string         `json:"title"`
	Content       string         `json:"content"`
	Ordinal       int            `json:"ordinal"`
	HeadingPath   []string       `json:"heading_path,omitempty"`
	Page          *int           `json:"page,omitempty"`
	Language      string         `json:"language,omitempty"`
	Tags          []string       `json:"tags,omitempty"`
	Status        string         `json:"status,omitempty"`
	ACL           []string       `json:"acl,omitempty"`
	CreatedAt     time.Time      `json:"created_at,omitempty"`
	UpdatedAt     time.Time      `json:"updated_at,omitempty"`
	ContentHash   string         `json:"content_hash"`
	TokenEstimate int            `json:"token_estimate"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	BlockType     string         `json:"block_type,omitempty"`
}

// MetadataFilter is evaluated before any retrieved content reaches an agent.
// It is a typed struct and never generated as raw SQL from model output.
type MetadataFilter struct {
	Workspace     string     `json:"workspace"`
	KnowledgeBase string     `json:"knowledge_base,omitempty"`
	DocumentIDs   []string   `json:"document_ids,omitempty"`
	Sources       []string   `json:"sources,omitempty"`
	Categories    []string   `json:"categories,omitempty"`
	Tags          []string   `json:"tags,omitempty"`
	Language      string     `json:"language,omitempty"`
	Status        string     `json:"status,omitempty"`
	ACL           []string   `json:"acl,omitempty"`
	RequireAllACL bool       `json:"require_all_acl,omitempty"`
	CreatedAfter  *time.Time `json:"created_after,omitempty"`
	CreatedBefore *time.Time `json:"created_before,omitempty"`
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func containsFold(list []string, value string) bool {
	for _, item := range list {
		if strings.EqualFold(item, value) {
			return true
		}
	}
	return false
}

// Matches enforces workspace isolation unconditionally and then optional
// metadata dimensions. A chunk lacking a required workspace never matches.
func (f MetadataFilter) Matches(chunk Chunk) bool {
	if f.Workspace == "" || chunk.Workspace != f.Workspace {
		return false
	}
	if f.KnowledgeBase != "" && chunk.KnowledgeBase != f.KnowledgeBase {
		return false
	}
	if len(f.DocumentIDs) > 0 && !containsString(f.DocumentIDs, chunk.DocumentID) {
		return false
	}
	if len(f.Sources) > 0 && !containsString(f.Sources, chunk.Source) {
		return false
	}
	if len(f.Categories) > 0 {
		category, _ := chunk.Metadata["category"].(string)
		if !containsString(f.Categories, category) {
			return false
		}
	}
	if len(f.Tags) > 0 {
		for _, tag := range f.Tags {
			if !containsString(chunk.Tags, tag) {
				return false
			}
		}
	}
	if f.Language != "" && !strings.EqualFold(f.Language, chunk.Language) {
		return false
	}
	if f.Status != "" && chunk.Status != f.Status {
		return false
	}
	if len(chunk.ACL) > 0 && len(f.ACL) == 0 {
		// Restricted chunks are never returned to a caller without principals.
		return false
	}
	if len(f.ACL) > 0 && len(chunk.ACL) > 0 {
		// ACL values are principals such as user/team/role IDs. By default a
		// caller must hold every ACL principal on the document; callers may
		// opt into any-principal matching for explicit shared collections.
		if f.RequireAllACL {
			for _, needed := range f.ACL {
				if !containsString(chunk.ACL, needed) {
					return false
				}
			}
		} else {
			allowed := false
			for _, principal := range f.ACL {
				if containsString(chunk.ACL, principal) {
					allowed = true
					break
				}
			}
			if !allowed {
				return false
			}
		}
	}
	if f.CreatedAfter != nil && chunk.CreatedAt.Before(*f.CreatedAfter) {
		return false
	}
	if f.CreatedBefore != nil && !chunk.CreatedAt.Before(*f.CreatedBefore) {
		return false
	}
	return true
}

type ChunkOptions struct {
	MaxRunes       int  `json:"max_runes"`
	OverlapRunes   int  `json:"overlap_runes"`
	PreserveTables bool `json:"preserve_tables"`
	PreservePages  bool `json:"preserve_pages"`
	PageAware      bool `json:"page_aware"`
}

func (o ChunkOptions) normalized() (ChunkOptions, error) {
	if o.MaxRunes == 0 {
		o.MaxRunes = 900
	}
	if o.OverlapRunes == 0 {
		o.OverlapRunes = 100
	}
	if o.MaxRunes < 64 || o.MaxRunes > 8000 || o.OverlapRunes < 0 || o.OverlapRunes >= o.MaxRunes/2 || o.OverlapRunes > 1000 {
		return o, errors.New("invalid chunk size or overlap")
	}
	return o, nil
}
