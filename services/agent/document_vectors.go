package agent

import (
	"app/services/knowledge"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

const embeddingSize = 1024

type DocumentEmbedding struct {
	Key, Model string
	transport  http.RoundTripper
}

func (c DocumentEmbedding) Ready() bool { return c.Key != "" && c.Model != "" }
func (c DocumentEmbedding) version() string {
	h := sha256.Sum256([]byte(c.Model + "|1024|chunk900-800|v1"))
	return hex.EncodeToString(h[:])
}
func (c DocumentEmbedding) embed(ctx context.Context, texts []string, query bool) ([][]float32, error) {
	if !c.Ready() || len(texts) == 0 || len(texts) > 16 {
		return nil, errors.New("document embeddings unavailable")
	}
	inputs := []any{}
	for _, text := range texts {
		inputs = append(inputs, map[string]any{"content": []any{map[string]string{"type": "text", "text": text}}})
	}
	mode := "document"
	if query {
		mode = "query"
	}
	raw, e := json.Marshal(map[string]any{"model": c.Model, "input_type": mode, "truncation": false, "inputs": inputs})
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", "https://api.voyageai.com/v1/multimodalembeddings", bytes.NewReader(raw))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: c.transport, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect denied") }}
	res, e := client.Do(req)
	if e != nil {
		return nil, errors.New("embedding request failed")
	}
	defer res.Body.Close()
	body, e := io.ReadAll(io.LimitReader(res.Body, 2*1024*1024+1))
	if e != nil || len(body) > 2*1024*1024 || res.StatusCode != 200 {
		return nil, errors.New("embedding response failed")
	}
	var out struct {
		Data []struct {
			Index     int
			Embedding []float32
		}
	}
	if json.Unmarshal(body, &out) != nil || len(out.Data) != len(texts) {
		return nil, errors.New("invalid embeddings")
	}
	result := make([][]float32, len(texts))
	for _, v := range out.Data {
		if v.Index < 0 || v.Index >= len(texts) || result[v.Index] != nil || !normalizeVector(v.Embedding) {
			return nil, errors.New("invalid embedding vector")
		}
		result[v.Index] = v.Embedding
	}
	return result, nil
}
func normalizeVector(v []float32) bool {
	if len(v) != embeddingSize {
		return false
	}
	norm := 0.0
	for _, x := range v {
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return false
		}
		norm += f * f
	}
	if norm <= 0 || math.IsInf(norm, 0) {
		return false
	}
	scale := math.Sqrt(norm)
	for i := range v {
		v[i] = float32(float64(v[i]) / scale)
	}
	return true
}
func vectorBytes(v []float32) string {
	b := make([]byte, len(v)*4)
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(x))
	}
	return base64.StdEncoding.EncodeToString(b)
}
func readVector(s string) ([]float32, error) {
	b, e := base64.StdEncoding.DecodeString(s)
	if e != nil || len(b) != embeddingSize*4 {
		return nil, errors.New("invalid stored vector")
	}
	v := make([]float32, embeddingSize)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	if !normalizeVector(v) {
		return nil, errors.New("invalid stored vector")
	}
	return v, nil
}
func similarity(a, b []float32) float64 {
	if len(a) != len(b) {
		return -1
	}
	v := 0.0
	for i, x := range a {
		v += float64(x) * float64(b[i])
	}
	return v
}

type vectorRow struct {
	Ordinal    int
	Ciphertext string
}

func IndexDocument(ctx context.Context, id string, c DocumentEmbedding) (int, error) {
	if !studioID.MatchString(id) || !c.Ready() {
		return 0, errors.New("embedding configuration or document invalid")
	}
	// One explicit index action per installation; no extra permanent worker.
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	done := 0
	acquired, e := cache.Lock("chichi:document:index", 120*time.Second).Run(ctx, func(ctx context.Context) error {
		rows, e := db.Select[documentRow](ctx, "select id,title,ciphertext from chichi_agent_documents where id=?", id)
		if e != nil {
			return e
		}
		if len(rows) != 1 {
			return errors.New("document not found")
		}
		body, e := loadDocumentBody(ctx, rows[0])
		if e != nil {
			return e
		}
		chunks := allChunks(rows[0].Title, body)
		if _, e = db.Exec(ctx, "update chichi_agent_documents set chunk_count=? where id=?", len(chunks), id); e != nil {
			return e
		}
		if len(chunks) > 640 {
			return errors.New("semantic index limited to 640 chunks; split this document")
		}
		// Resume after interruption; immutable documents and versioned vectors.
		indexed, e := db.Select[struct{ Ordinal int }](ctx, "select ordinal from chichi_document_vectors where document_id=? and version=? order by ordinal", id, c.version())
		if e != nil {
			return e
		}
		have := map[int]bool{}
		for _, v := range indexed {
			have[v.Ordinal] = true
		}
		pending := []evidence{}
		for _, ch := range chunks {
			if !have[ch.Chunk] {
				pending = append(pending, ch)
			}
		}
		if len(pending) > 32 {
			pending = pending[:32]
		}
		for start := 0; start < len(pending); start += 16 {
			end := start + 16
			if end > len(pending) {
				end = len(pending)
			}
			texts := []string{}
			for _, ch := range pending[start:end] {
				texts = append(texts, ch.Text)
			}
			vs, e := c.embed(ctx, texts, false)
			if e != nil {
				return e
			}
			e = db.Transaction(ctx, func(ctx context.Context) error {
				n, e := db.SelectOne[int64](ctx, "select count(*) from chichi_agent_documents where id=?", id)
				if e != nil {
					return e
				}
				if n != 1 {
					return errors.New("document deleted")
				}
				for i, v := range vs {
					sealed, e := crypt.EncryptString(ctx, vectorBytes(v))
					if e != nil {
						return e
					}
					ord := pending[start+i].Chunk
					if _, e = db.Exec(ctx, "delete from chichi_document_vectors where document_id=? and ordinal=?", id, ord); e != nil {
						return e
					}
					if _, e = db.Exec(ctx, "insert into chichi_document_vectors (document_id,ordinal,version,ciphertext) values (?,?,?,?)", id, ord, c.version(), sealed); e != nil {
						return e
					}
				}
				return nil
			})
			if e != nil {
				return e
			}
			done += len(vs)
		}
		return nil
	})
	if e != nil {
		return done, e
	}
	if !acquired {
		return done, errors.New("document index busy")
	}
	if advancedRAGEnabled() {
		rows, e := db.Select[documentRow](ctx, "select id,title,ciphertext from chichi_agent_documents where id=?", id)
		if e == nil && len(rows) == 1 {
			body, e := loadDocumentBody(ctx, rows[0])
			if e == nil {
				if _, e = knowledge.SyncLegacyDocument(ctx, id, rows[0].Title, body, knowledge.DefaultEmbedder(ctx)); e != nil {
					return done, errors.New("advanced knowledge embedding failed")
				}
			}
		}
	}
	return done, nil
}
func allChunks(title, body string) []evidence {
	r := []rune(body)
	out := []evidence{}
	for start, n := 0, 1; start < len(r); start, n = start+800, n+1 {
		end := start + 900
		if end > len(r) {
			end = len(r)
		}
		text := strings.TrimSpace(string(r[start:end]))
		if text != "" {
			out = append(out, evidence{Title: title, Chunk: n, Text: text})
		}
		if end == len(r) {
			break
		}
	}
	return out
}
func scoreHybrid(ctx context.Context, rows []documentRow, query string, c DocumentEmbedding, mode string) ([]evidence, error) {
	if mode != "semantic" && mode != "hybrid" {
		return nil, errors.New("invalid retrieval mode")
	}
	if len(rows) == 0 {
		return nil, nil
	}
	ids := []string{}
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	count, e := db.SelectOne[int64](ctx, "select count(*) from chichi_document_vectors where document_id in (?) and version=?", db.In(ids), c.version())
	if e != nil {
		return nil, e
	}
	if count == 0 {
		return nil, errors.New("assigned documents have no semantic index")
	}
	vs, e := c.embed(ctx, []string{query}, true)
	if e != nil {
		return nil, e
	}
	candidates := []evidence{}
	q := terms(query)
	for _, r := range rows {
		body, e := loadDocumentBody(ctx, r)
		if e != nil {
			return nil, e
		}
		chunks := allChunks(r.Title, body)
		m := map[int]float64{}
		for last := 0; ; {
			vectors, e := db.Select[vectorRow](ctx, "select ordinal,ciphertext from chichi_document_vectors where document_id=? and version=? and ordinal>? order by ordinal limit 32", r.ID, c.version(), last)
			if e != nil {
				return nil, e
			}
			for _, v := range vectors {
				raw, e := crypt.DecryptString(ctx, v.Ciphertext)
				if e != nil {
					return nil, e
				}
				vec, e := readVector(raw)
				if e != nil {
					return nil, e
				}
				m[v.Ordinal] = similarity(vec, vs[0])
				last = v.Ordinal
			}
			if len(vectors) < 32 {
				break
			}
			if e = ctx.Err(); e != nil {
				return nil, e
			}
		}
		for _, ch := range chunks {
			sim := -1.0
			if v, ok := m[ch.Chunk]; ok {
				sim = v
			}
			lexical := 0
			words := terms(ch.Text)
			for term := range q {
				if words[term] {
					lexical++
				}
			}
			if sim < 0.35 && (mode == "semantic" || lexical == 0) {
				continue
			}
			if mode == "semantic" {
				ch.Score = int(sim * 1000)
			} else {
				ch.Score = int(math.Max(0, sim)*700) + int(float64(lexical)/float64(len(q))*300)
			}
			candidates = append(candidates, ch)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Score > candidates[j].Score })
	return candidates, nil
}
func DocumentProgress(ctx context.Context, c DocumentEmbedding) (map[string]int, error) {
	out := map[string]int{}
	if !c.Ready() {
		return out, nil
	}
	type row struct {
		DocumentID string
		Total      int
	}
	rows, e := db.Select[row](ctx, "select document_id,count(*) as total from chichi_document_vectors where version=? group by document_id", c.version())
	if e != nil {
		return nil, e
	}
	for _, r := range rows {
		out[r.DocumentID] = r.Total
	}
	return out, nil
}
