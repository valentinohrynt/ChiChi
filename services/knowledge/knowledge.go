// Package knowledge persists advanced RAG documents/chunks, pluggable
// embeddings and website knowledge sources without replacing legacy indexes.
package knowledge

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/services/agent/providers"
	"app/services/rag"
	"app/services/runtimeoptions"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

var (
	documentIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	workspacePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
)

const maxChunksPerDocument = 2000

func normalizeWorkspace(workspace string) (string, error) {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		workspace = "default"
	}
	if !workspacePattern.MatchString(workspace) {
		return "", errors.New("invalid knowledge workspace")
	}
	return workspace, nil
}

func randomRevision() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func sealText(ctx context.Context, value string) (string, error) {
	if value == "" {
		value = ""
	}
	return crypt.EncryptString(ctx, value)
}

func openText(ctx context.Context, sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	return crypt.DecryptString(ctx, sealed)
}

func sealJSON(ctx context.Context, value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return sealText(ctx, string(raw))
}

func openJSON(ctx context.Context, sealed string, target any) error {
	raw, err := openText(ctx, sealed)
	if err != nil {
		return err
	}
	if strings.TrimSpace(raw) == "" || raw == "null" {
		return nil
	}
	return json.Unmarshal([]byte(raw), target)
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

type chunkRow struct {
	ID                  string    `db:"id"`
	DocumentID          string    `db:"document_id"`
	Workspace           string    `db:"workspace"`
	KnowledgeBase       string    `db:"knowledge_base"`
	Source              string    `db:"source"`
	Title               string    `db:"title"`
	Ordinal             int       `db:"ordinal"`
	ContentHash         string    `db:"content_hash"`
	ContentCiphertext   string    `db:"content_ciphertext"`
	BlockType           string    `db:"block_type"`
	Page                *int      `db:"page"`
	HeadingPath         *string   `db:"heading_path"`
	TokenEstimate       int       `db:"token_estimate"`
	Language            string    `db:"language"`
	Status              string    `db:"status"`
	TagsCiphertext      string    `db:"tags_ciphertext"`
	ACLCiphertext       string    `db:"acl_ciphertext"`
	MetadataCiphertext  string    `db:"metadata_ciphertext"`
	EmbeddingProvider   string    `db:"embedding_provider"`
	EmbeddingModel      string    `db:"embedding_model"`
	EmbeddingRevision   string    `db:"embedding_revision"`
	EmbeddingDimensions int       `db:"embedding_dimensions"`
	EmbeddingTaskType   string    `db:"embedding_task_type"`
	EmbeddingPreprocess string    `db:"embedding_preprocess"`
	EmbeddingCiphertext *string   `db:"embedding_ciphertext"`
	CreatedAt           time.Time `db:"created_at"`
	UpdatedAt           time.Time `db:"updated_at"`
}

const chunkColumns = "id,document_id,workspace,knowledge_base,source,title,ordinal,content_hash,content_ciphertext,block_type,page,heading_path,token_estimate,language,status,tags_ciphertext,acl_ciphertext,metadata_ciphertext,embedding_provider,embedding_model,embedding_revision,embedding_dimensions,embedding_task_type,embedding_preprocess,embedding_ciphertext,created_at,updated_at"

type documentRow struct {
	ID                 string    `db:"id"`
	Workspace          string    `db:"workspace"`
	KnowledgeBase      string    `db:"knowledge_base"`
	Source             string    `db:"source"`
	Title              string    `db:"title"`
	Language           string    `db:"language"`
	Status             string    `db:"status"`
	TagsCiphertext     string    `db:"tags_ciphertext"`
	ACLCiphertext      string    `db:"acl_ciphertext"`
	MetadataCiphertext string    `db:"metadata_ciphertext"`
	ContentCiphertext  string    `db:"content_ciphertext"`
	ContentHash        string    `db:"content_hash"`
	CreatedAt          time.Time `db:"created_at"`
	UpdatedAt          time.Time `db:"updated_at"`
}

// DefaultChunkOptions returns the structure-aware defaults used by ingestion.
func DefaultChunkOptions() rag.ChunkOptions {
	return rag.ChunkOptions{MaxRunes: 900, OverlapRunes: 100, PreserveTables: true, PreservePages: true}
}

// SaveDocument chunks and persists a document, replacing any previous chunks
// atomically. Embeddings are optional; without an embedder the document still
// supports lexical and metadata-filtered retrieval.
func SaveDocument(ctx context.Context, doc rag.SourceDocument, opts rag.ChunkOptions, embedder rag.EmbeddingProvider) (int, []rag.Chunk, error) {
	workspace, err := normalizeWorkspace(doc.Workspace)
	if err != nil {
		return 0, nil, err
	}
	doc.Workspace = workspace
	if !documentIDPattern.MatchString(doc.ID) {
		return 0, nil, errors.New("invalid knowledge document ID")
	}
	if len(doc.KnowledgeBase) > 64 || len(doc.Source) > 2048 || len(doc.Title) > 256 || len(doc.Language) > 16 {
		return 0, nil, errors.New("knowledge document metadata too large")
	}
	if strings.TrimSpace(doc.Title) == "" {
		doc.Title = doc.ID
	}
	if doc.Status == "" {
		doc.Status = "published"
	}
	if doc.CreatedAt.IsZero() {
		doc.CreatedAt = time.Now().UTC()
	}
	doc.UpdatedAt = time.Now().UTC()
	if opts == (rag.ChunkOptions{}) {
		opts = DefaultChunkOptions()
	}
	chunks, err := rag.ChunkDocument(doc, opts)
	if err != nil {
		return 0, nil, err
	}
	if len(chunks) > maxChunksPerDocument {
		return 0, nil, errors.New("document exceeds maximum advanced index chunks")
	}
	var vectors [][]float32
	var meta rag.EmbeddingMeta
	if embedder != nil {
		meta = embedder.Meta()
		if err := meta.Validate(); err != nil {
			return 0, nil, err
		}
		vectors = make([][]float32, 0, len(chunks))
		for start := 0; start < len(chunks); start += 16 {
			end := start + 16
			if end > len(chunks) {
				end = len(chunks)
			}
			texts := make([]string, end-start)
			for i := start; i < end; i++ {
				texts[i-start] = chunks[i].Content
			}
			batch, err := embedder.Embed(ctx, texts, "document")
			if err != nil {
				return 0, nil, err
			}
			vectors = append(vectors, batch...)
		}
		validation := rag.NewIndex(workspace, embedder)
		if err := validation.Add(chunks, vectors, meta); err != nil {
			return 0, nil, err
		}
	}
	tagsSealed, err := sealJSON(ctx, doc.Tags)
	if err != nil {
		return 0, nil, err
	}
	aclSealed, err := sealJSON(ctx, doc.ACL)
	if err != nil {
		return 0, nil, err
	}
	metadataSealed, err := sealJSON(ctx, doc.Metadata)
	if err != nil {
		return 0, nil, err
	}
	contentSealed, err := sealText(ctx, doc.Content)
	if err != nil {
		return 0, nil, err
	}
	contentHash := sha256Hex(doc.Content)
	type sealedChunk struct {
		chunk             rag.Chunk
		content           string
		metadata          string
		embedding         *string
		headingPath       *string
		embeddingProvider string
		embeddingModel    string
		embeddingRevision string
		embeddingDims     int
		embeddingTask     string
		embeddingPreproc  string
	}
	sealedChunks := make([]sealedChunk, len(chunks))
	for i, chunk := range chunks {
		sealedContent, err := sealText(ctx, chunk.Content)
		if err != nil {
			return 0, nil, err
		}
		sealedMetadata, err := sealJSON(ctx, chunk.Metadata)
		if err != nil {
			return 0, nil, err
		}
		item := sealedChunk{
			chunk: chunk, content: sealedContent, metadata: sealedMetadata,
			embeddingProvider: meta.Provider, embeddingModel: meta.Model, embeddingRevision: meta.Revision,
			embeddingDims: meta.Dimensions, embeddingTask: meta.TaskType, embeddingPreproc: meta.PreprocessVersion,
		}
		if len(chunk.HeadingPath) > 0 {
			encoded, _ := json.Marshal(chunk.HeadingPath)
			text := string(encoded)
			item.headingPath = &text
		}
		if len(vectors) > 0 {
			sealedVector, err := sealText(ctx, encodeVector(vectors[i]))
			if err != nil {
				return 0, nil, err
			}
			item.embedding = &sealedVector
		}
		sealedChunks[i] = item
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "delete from chichi_rag_chunks where workspace=? and document_id=?", workspace, doc.ID); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, "delete from chichi_rag_documents where workspace=? and id=?", workspace, doc.ID); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, "insert into chichi_rag_documents (id,workspace,knowledge_base,source,title,language,status,tags_ciphertext,acl_ciphertext,metadata_ciphertext,content_ciphertext,content_hash,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
			doc.ID, workspace, doc.KnowledgeBase, doc.Source, doc.Title, doc.Language, doc.Status,
			tagsSealed, aclSealed, metadataSealed, contentSealed, contentHash, doc.CreatedAt, doc.UpdatedAt); err != nil {
			return err
		}
		for _, item := range sealedChunks {
			if _, err := db.Exec(ctx, "insert into chichi_rag_chunks (id,document_id,workspace,knowledge_base,source,title,ordinal,content_hash,content_ciphertext,block_type,page,heading_path,token_estimate,language,status,tags_ciphertext,acl_ciphertext,metadata_ciphertext,embedding_provider,embedding_model,embedding_revision,embedding_dimensions,embedding_task_type,embedding_preprocess,embedding_ciphertext,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
				item.chunk.ID, item.chunk.DocumentID, workspace, item.chunk.KnowledgeBase, item.chunk.Source,
				item.chunk.Title, item.chunk.Ordinal, item.chunk.ContentHash, item.content, item.chunk.BlockType,
				item.chunk.Page, item.headingPath, item.chunk.TokenEstimate, item.chunk.Language, item.chunk.Status,
				tagsSealed, aclSealed, item.metadata, item.embeddingProvider, item.embeddingModel, item.embeddingRevision,
				item.embeddingDims, item.embeddingTask, item.embeddingPreproc, item.embedding, doc.CreatedAt, doc.UpdatedAt); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	return len(chunks), chunks, nil
}

// SyncLegacyDocument mirrors an existing studio document into the advanced
// index. Legacy tables remain the source of truth for existing agents.
func SyncLegacyDocument(ctx context.Context, id, title, body string, embedder rag.EmbeddingProvider) (int, error) {
	count, _, err := SaveDocument(ctx, rag.SourceDocument{
		ID: id, Workspace: "default", Source: "legacy-document", Title: title, Content: body,
		Status: "published", Metadata: map[string]any{"legacy": true},
	}, DefaultChunkOptions(), embedder)
	return count, err
}

func HasDocument(ctx context.Context, workspace, id string) (bool, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return false, err
	}
	if !documentIDPattern.MatchString(id) {
		return false, errors.New("invalid knowledge document ID")
	}
	count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_rag_documents where workspace=? and id=?", workspace, id)
	return count > 0, err
}

func DeleteDocument(ctx context.Context, workspace, id string) error {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return err
	}
	if !documentIDPattern.MatchString(id) {
		return errors.New("invalid knowledge document ID")
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "delete from chichi_rag_chunks where workspace=? and document_id=?", workspace, id); err != nil {
			return err
		}
		_, err := db.Exec(ctx, "delete from chichi_rag_documents where workspace=? and id=?", workspace, id)
		return err
	})
}

type DocumentSummary struct {
	ID            string    `json:"id"`
	Workspace     string    `json:"workspace"`
	KnowledgeBase string    `json:"knowledge_base"`
	Source        string    `json:"source"`
	Title         string    `json:"title"`
	Language      string    `json:"language"`
	Status        string    `json:"status"`
	ContentHash   string    `json:"content_hash"`
	UpdatedAt     time.Time `json:"updated_at"`
	Chunks        int64     `json:"chunks"`
}

func ListDocuments(ctx context.Context, workspace, knowledgeBase string, limit int) ([]DocumentSummary, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	if len(knowledgeBase) > 64 {
		return nil, errors.New("invalid knowledge base")
	}
	type row struct {
		ID            string    `db:"id"`
		Workspace     string    `db:"workspace"`
		KnowledgeBase string    `db:"knowledge_base"`
		Source        string    `db:"source"`
		Title         string    `db:"title"`
		Language      string    `db:"language"`
		Status        string    `db:"status"`
		ContentHash   string    `db:"content_hash"`
		UpdatedAt     time.Time `db:"updated_at"`
		Chunks        int64     `db:"chunks"`
	}
	query := "select d.id,d.workspace,d.knowledge_base,d.source,d.title,d.language,d.status,d.content_hash,d.updated_at,(select count(*) from chichi_rag_chunks c where c.workspace=d.workspace and c.document_id=d.id) as chunks from chichi_rag_documents d where d.workspace=?"
	args := []any{workspace}
	if knowledgeBase != "" {
		query += " and d.knowledge_base=?"
		args = append(args, knowledgeBase)
	}
	query += " order by d.updated_at desc,d.id asc limit ?"
	args = append(args, limit)
	rows, err := db.Select[row](ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := make([]DocumentSummary, 0, len(rows))
	for _, item := range rows {
		out = append(out, DocumentSummary{
			ID: item.ID, Workspace: item.Workspace, KnowledgeBase: item.KnowledgeBase, Source: item.Source,
			Title: item.Title, Language: item.Language, Status: item.Status, ContentHash: item.ContentHash,
			UpdatedAt: item.UpdatedAt, Chunks: item.Chunks,
		})
	}
	return out, nil
}

type SearchRequest struct {
	Workspace    string
	Query        string
	Mode         rag.SearchMode
	TopK         int
	Filter       rag.MetadataFilter
	Rerank       bool
	RerankPolicy rag.RerankPolicy
	Rewrite      bool
	History      []string
	Embedder     rag.EmbeddingProvider
	Rewriter     rag.QueryRewriter
}

type SearchResult struct {
	Response rag.SearchResponse
	Chunks   []rag.Chunk
	Evidence string
	Sources  []string
}

func rowToChunk(ctx context.Context, row chunkRow) (rag.Chunk, []float32, *rag.EmbeddingMeta, error) {
	content, err := openText(ctx, row.ContentCiphertext)
	if err != nil {
		return rag.Chunk{}, nil, nil, err
	}
	var tags, acl []string
	if err := openJSON(ctx, row.TagsCiphertext, &tags); err != nil {
		return rag.Chunk{}, nil, nil, err
	}
	if err := openJSON(ctx, row.ACLCiphertext, &acl); err != nil {
		return rag.Chunk{}, nil, nil, err
	}
	var metadata map[string]any
	if err := openJSON(ctx, row.MetadataCiphertext, &metadata); err != nil {
		return rag.Chunk{}, nil, nil, err
	}
	var headingPath []string
	if row.HeadingPath != nil {
		_ = json.Unmarshal([]byte(*row.HeadingPath), &headingPath)
	}
	chunk := rag.Chunk{
		ID: row.ID, DocumentID: row.DocumentID, Workspace: row.Workspace, KnowledgeBase: row.KnowledgeBase,
		Source: row.Source, Title: row.Title, Content: content, Ordinal: row.Ordinal, HeadingPath: headingPath,
		Page: row.Page, Language: row.Language, Tags: tags, Status: row.Status, ACL: acl,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, ContentHash: row.ContentHash,
		TokenEstimate: row.TokenEstimate, Metadata: metadata, BlockType: row.BlockType,
	}
	var vector []float32
	var meta *rag.EmbeddingMeta
	if row.EmbeddingCiphertext != nil && *row.EmbeddingCiphertext != "" && row.EmbeddingDimensions > 0 {
		sealedVector, err := openText(ctx, *row.EmbeddingCiphertext)
		if err == nil {
			if decoded, decodeErr := decodeVector(sealedVector, row.EmbeddingDimensions); decodeErr == nil {
				vector = decoded
				meta = &rag.EmbeddingMeta{
					Provider: row.EmbeddingProvider, Model: row.EmbeddingModel, Revision: row.EmbeddingRevision,
					Dimensions: row.EmbeddingDimensions, TaskType: row.EmbeddingTaskType, PreprocessVersion: row.EmbeddingPreprocess,
				}
			}
		}
	}
	return chunk, vector, meta, nil
}

// Search loads workspace-filtered chunks into the advanced hybrid index.
// ACL filtering happens before any chunk is scored or returned.
func Search(ctx context.Context, req SearchRequest) (SearchResult, error) {
	workspace, err := normalizeWorkspace(req.Workspace)
	if err != nil {
		return SearchResult{}, err
	}
	req.Filter.Workspace = workspace
	if req.Filter.Status == "" {
		req.Filter.Status = "published"
	}
	if req.TopK <= 0 {
		req.TopK = 5
	}
	if req.TopK > 50 {
		return SearchResult{}, errors.New("top_k must be 1-50")
	}
	if req.Mode == "" {
		req.Mode = rag.ModeHybrid
	}
	if len(req.Filter.DocumentIDs) > 100 || len(req.Filter.Sources) > 100 || len(req.Filter.Tags) > 16 || len(req.Filter.Categories) > 16 {
		return SearchResult{}, errors.New("knowledge filter too large")
	}
	query := "select " + chunkColumns + " from chichi_rag_chunks where workspace=?"
	args := []any{workspace}
	if req.Filter.KnowledgeBase != "" {
		query += " and knowledge_base=?"
		args = append(args, req.Filter.KnowledgeBase)
	}
	if req.Filter.Status != "" {
		query += " and status=?"
		args = append(args, req.Filter.Status)
	}
	if len(req.Filter.DocumentIDs) > 0 {
		query += " and document_id in (?)"
		args = append(args, db.In(req.Filter.DocumentIDs))
	}
	if len(req.Filter.Sources) > 0 {
		query += " and source in (?)"
		args = append(args, db.In(req.Filter.Sources))
	}
	query += " order by updated_at desc,id asc limit 2000"
	rows, err := db.Select[chunkRow](ctx, query, args...)
	if err != nil {
		return SearchResult{}, err
	}
	index := rag.NewIndex(workspace, req.Embedder)
	lexicalChunks := []rag.Chunk{}
	vectorChunks := []rag.Chunk{}
	vectorValues := [][]float32{}
	var expectedMeta *rag.EmbeddingMeta
	if req.Embedder != nil {
		meta := req.Embedder.Meta()
		expectedMeta = &meta
	}
	for _, row := range rows {
		chunk, vector, meta, err := rowToChunk(ctx, row)
		if err != nil {
			return SearchResult{}, err
		}
		if !req.Filter.Matches(chunk) {
			continue
		}
		if vector != nil && meta != nil && expectedMeta != nil && *meta == *expectedMeta {
			vectorChunks = append(vectorChunks, chunk)
			vectorValues = append(vectorValues, vector)
		} else {
			lexicalChunks = append(lexicalChunks, chunk)
		}
	}
	if len(vectorChunks) > 0 && expectedMeta != nil {
		if err := index.Add(vectorChunks, vectorValues, *expectedMeta); err != nil {
			return SearchResult{}, err
		}
	}
	if len(lexicalChunks) > 0 {
		if err := index.Add(lexicalChunks, nil, rag.EmbeddingMeta{}); err != nil {
			return SearchResult{}, err
		}
	}
	mode := req.Mode
	if mode == rag.ModeSemantic && len(vectorChunks) == 0 {
		mode = rag.ModeLexical
	}
	if req.Rerank {
		index.Reranker = rag.OverlapReranker{}
	}
	if req.Rewrite && req.Rewriter != nil {
		index.Rewriter = req.Rewriter
	}
	response, err := index.Search(ctx, req.Query, rag.SearchOptions{
		Mode: mode, TopK: req.TopK, Filter: req.Filter, Rerank: req.Rerank,
		RerankPolicy: req.RerankPolicy, Rewrite: req.Rewrite && req.Rewriter != nil, History: req.History,
	})
	if err != nil {
		return SearchResult{}, err
	}
	out := SearchResult{Response: response, Sources: []string{}}
	labels := make([]string, 0, len(response.Results))
	for _, result := range response.Results {
		out.Chunks = append(out.Chunks, result.Chunk)
		label := fmt.Sprintf("Source: %s (chunk %d)", result.Chunk.Title, result.Chunk.Ordinal)
		if result.Chunk.Source != "" && !strings.HasPrefix(result.Chunk.Source, "legacy-document") {
			label += " [" + result.Chunk.Source + "]"
		}
		out.Sources = append(out.Sources, label)
		labels = append(labels, label+"\n"+result.Chunk.Content)
	}
	out.Evidence = strings.Join(labels, "\n\n")
	return out, nil
}

type legacyBackfillState struct {
	Fingerprint string
}

// DefaultEmbedder builds the configured text embedding provider for the
// default workspace.
func DefaultEmbedder(ctx context.Context) rag.EmbeddingProvider {
	return DefaultEmbedderForWorkspace(ctx, "default")
}

// DefaultEmbedderForWorkspace builds the configured text embedding provider:
// either a workspace-owned unified provider with embeddings capability, or
// Voyage when CHICHI_EMBEDDING_MODEL and VOYAGE_API_KEY are configured.
func DefaultEmbedderForWorkspace(ctx context.Context, workspace string) rag.EmbeddingProvider {
	dimensions := 1024
	if raw := runtimeoptions.Get("CHICHI_EMBEDDING_DIMENSIONS"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 8192 {
			dimensions = parsed
		}
	}
	if providerID := strings.TrimSpace(runtimeoptions.Get("CHICHI_EMBEDDING_PROVIDER_ID")); providerID != "" && runtimeoptions.Get("CHICHI_UNIFIED_PROVIDER_ENABLED") == "true" {
		registry, err := providers.LoadRegistryForWorkspace(ctx, workspace)
		if err == nil {
			if provider, err := registry.Resolve(providerID); err == nil && provider.Config().Enabled && provider.Capabilities().Supports(providers.CapabilityEmbeddings) {
				if embedder, err := rag.NewProviderEmbedder(provider, dimensions, "text"); err == nil {
					return embedder
				}
			}
		}
	}
	if key := strings.TrimSpace(runtimeoptions.Get("VOYAGE_API_KEY")); key != "" {
		if model := strings.TrimSpace(runtimeoptions.Get("CHICHI_EMBEDDING_MODEL")); model != "" {
			embedder, err := rag.NewVoyageEmbedder(rag.VoyageEmbeddingConfig{
				APIKey: key, Model: model, Revision: runtimeoptions.Get("CHICHI_EMBEDDING_REVISION"),
				BaseURL:    strings.TrimSpace(runtimeoptions.Get("CHICHI_EMBEDDING_BASE_URL")),
				Dimensions: dimensions, Timeout: 20 * time.Second,
			})
			if err == nil {
				return embedder
			}
		}
	}
	return nil
}
