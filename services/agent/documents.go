package agent

import (
	"app/services/knowledge"
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"io"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxDocumentBytes = 512000
const maxUploadBytes = 8 * 1024 * 1024

type DocumentInfo struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	ChunkCount *int   `json:"chunk_count"`
}
type documentRow struct{ ID, Title, Ciphertext string }
type evidence struct {
	Title string
	Chunk int
	Text  string
	Score int
}

func ListDocuments(ctx context.Context) ([]DocumentInfo, error) {
	return db.Select[DocumentInfo](ctx, "select id,title,chunk_count from chichi_agent_documents order by title,id limit 100")
}
func SaveDocument(ctx context.Context, title, body string) (string, error) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" || len(title) > 180 || strings.ContainsAny(title, "\r\n") || body == "" || len(body) > maxDocumentBytes || !utf8.ValidString(body) {
		return "", errors.New("document must contain 1–512000 UTF-8 bytes of text")
	}
	id, e := randomID()
	if e != nil {
		return "", e
	}
	cipher, e := crypt.EncryptString(ctx, "")
	if e != nil {
		return "", e
	}
	now := time.Now().UTC()
	acquired, e := cache.Lock("chichi:settings:agent_studio", 15*time.Second).Run(ctx, func(ctx context.Context) error {
		n, e := db.SelectOne[int64](ctx, "select count(*) from chichi_agent_documents")
		if e != nil {
			return e
		}
		if n >= 100 {
			return errors.New("document limit reached")
		}
		return db.Transaction(ctx, func(ctx context.Context) error {
			if _, e = db.Exec(ctx, "insert into chichi_agent_documents (id,title,ciphertext,chunk_count,created_at,updated_at) values (?,?,?,?,?,?)", id, title, cipher, len(allChunks(title, body)), now, now); e != nil {
				return e
			}
			r := []rune(body)
			for start, n := 0, 0; start < len(r); start, n = start+5000, n+1 {
				end := start + 5000
				if end > len(r) {
					end = len(r)
				}
				sealed, e := crypt.EncryptString(ctx, string(r[start:end]))
				if e != nil {
					return e
				}
				if _, e = db.Exec(ctx, "insert into chichi_document_parts (document_id,ordinal,ciphertext) values (?,?,?)", id, n, sealed); e != nil {
					return e
				}
			}
			return nil
		})
	})
	if e != nil {
		return "", e
	}
	if !acquired {
		return "", errors.New("document store busy")
	}
	if advancedRAGEnabled() {
		if _, e := knowledge.SyncLegacyDocument(ctx, id, title, body, nil); e != nil {
			_, _ = db.Exec(ctx, "delete from chichi_document_vectors where document_id=?", id)
			_, _ = db.Exec(ctx, "delete from chichi_document_parts where document_id=?", id)
			_, _ = db.Exec(ctx, "delete from chichi_agent_documents where id=?", id)
			return "", errors.New("advanced knowledge ingestion failed")
		}
	}
	return id, nil
}
func DeleteDocument(ctx context.Context, id string) error {
	if !studioID.MatchString(id) {
		return errors.New("invalid document")
	}
	locked, e := cache.Lock("chichi:document:index", 120*time.Second).Run(ctx, func(ctx context.Context) error {
		acquired, e := cache.Lock("chichi:settings:agent_studio", 15*time.Second).Run(ctx, func(ctx context.Context) error {
			s, _, e := LoadStudio(ctx)
			if e != nil {
				return e
			}
			for _, p := range s.Agents {
				for _, v := range p.Documents {
					if v == id {
						return errors.New("remove document from agents first")
					}
				}
			}
			return db.Transaction(ctx, func(ctx context.Context) error {
				if _, e = db.Exec(ctx, "delete from chichi_document_vectors where document_id=?", id); e != nil {
					return e
				}
				if _, e = db.Exec(ctx, "delete from chichi_document_parts where document_id=?", id); e != nil {
					return e
				}
				_, e = db.Exec(ctx, "delete from chichi_agent_documents where id=?", id)
				return e
			})
		})
		if e != nil {
			return e
		}
		if !acquired {
			return errors.New("document store busy")
		}
		return nil
	})
	if e != nil {
		return e
	}
	if !locked {
		return errors.New("document indexing busy")
	}
	if advancedRAGEnabled() {
		if e := knowledge.DeleteDocument(ctx, "default", id); e != nil {
			return e
		}
	}
	return nil
}

// ExtractDocument accepts only bounded local files. PDF requires Poppler's
// pdftotext executable on PATH; scanned PDFs require prior OCR.
func ExtractDocument(ctx context.Context, name, encoded string) (string, error) {
	if len(encoded) > base64.StdEncoding.EncodedLen(maxUploadBytes) {
		return "", errors.New("file exceeds 8 MiB")
	}
	raw, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil || len(raw) > maxUploadBytes {
		return "", errors.New("invalid file")
	}
	var text string
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt", ".md":
		text = string(raw)
	case ".docx":
		z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if e != nil {
			return "", errors.New("invalid DOCX")
		}
		found := false
		for _, f := range z.File {
			if f.Name != "word/document.xml" {
				continue
			}
			found = true
			if f.UncompressedSize64 > 2*1024*1024 {
				return "", errors.New("DOCX XML exceeds limit")
			}
			r, e := f.Open()
			if e != nil {
				return "", e
			}
			dec := xml.NewDecoder(io.LimitReader(r, 2*1024*1024+1))
			var out strings.Builder
			inText := false
			for {
				tok, e := dec.Token()
				if e == io.EOF {
					break
				}
				if e != nil {
					r.Close()
					return "", errors.New("invalid DOCX XML")
				}
				switch v := tok.(type) {
				case xml.StartElement:
					if v.Name.Local == "t" {
						inText = true
					}
				case xml.EndElement:
					if v.Name.Local == "t" {
						inText = false
					}
					if v.Name.Local == "p" {
						out.WriteByte('\n')
					}
				case xml.CharData:
					if inText {
						out.Write(v)
					}
				}
				if out.Len() > maxDocumentBytes {
					r.Close()
					return "", errors.New("document text exceeds limit")
				}
			}
			r.Close()
			text = out.String()
			break
		}
		if !found {
			return "", errors.New("DOCX body missing")
		}
	case ".pdf":
		if !bytes.HasPrefix(raw, []byte("%PDF-")) {
			return "", errors.New("invalid PDF")
		}
		extractCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		path, e := exec.LookPath("pdftotext")
		if e != nil {
			return "", errors.New("PDF extraction needs Poppler pdftotext")
		}
		cmd := exec.CommandContext(extractCtx, path, "-enc", "UTF-8", "-", "-")
		cmd.Stdin = bytes.NewReader(raw)
		var out limitedDocumentWriter
		cmd.Stdout = &out
		if e = cmd.Run(); e != nil {
			return "", errors.New("PDF extraction failed or exceeded text limit")
		}
		text = out.b.String()
		if strings.TrimSpace(text) == "" {
			text, e = OCRPDF(ctx, raw)
			if e != nil {
				return "", e
			}
		}
	default:
		return "", errors.New("supported formats: TXT, MD, DOCX, PDF")
	}
	text = strings.TrimSpace(strings.TrimPrefix(text, "\uFEFF"))
	if text == "" || len(text) > maxDocumentBytes || !utf8.ValidString(text) {
		return "", errors.New("no usable text or document text exceeds 512000 bytes")
	}
	return text, nil
}

type limitedDocumentWriter struct{ b bytes.Buffer }

func (w *limitedDocumentWriter) Write(p []byte) (int, error) {
	if w.b.Len()+len(p) > maxDocumentBytes {
		return 0, errors.New("extraction limit")
	}
	return w.b.Write(p)
}
func terms(s string) map[string]bool {
	out := map[string]bool{}
	for _, t := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		if utf8.RuneCountInString(t) >= 2 {
			out[t] = true
		}
	}
	return out
}
func rankDocument(title, body, query string) []evidence {
	q := terms(query)
	if len(q) == 0 {
		return nil
	}
	r := []rune(body)
	out := []evidence{}
	for start, n := 0, 1; start < len(r); start, n = start+800, n+1 {
		end := start + 900
		if end > len(r) {
			end = len(r)
		}
		snippet := strings.TrimSpace(string(r[start:end]))
		words := terms(snippet)
		score := 0
		for t := range q {
			if words[t] {
				score++
			}
		}
		if score > 0 {
			out = append(out, evidence{Title: title, Chunk: n, Text: snippet, Score: score})
		}
		if end == len(r) {
			break
		}
	}
	return out
}
func loadDocumentBody(ctx context.Context, r documentRow) (string, error) {
	raw, e := crypt.DecryptString(ctx, r.Ciphertext)
	if e != nil {
		return "", e
	}
	if raw != "" {
		if len(raw) > maxDocumentBytes {
			return "", errors.New("document exceeds limit")
		}
		return raw, nil
	}
	parts, e := db.Select[vectorRow](ctx, "select ordinal,ciphertext from chichi_document_parts where document_id=? order by ordinal limit 104", r.ID)
	if e != nil {
		return "", e
	}
	var b strings.Builder
	for i, p := range parts {
		if p.Ordinal != i {
			return "", errors.New("document part missing")
		}
		v, e := crypt.DecryptString(ctx, p.Ciphertext)
		if e != nil {
			return "", e
		}
		b.WriteString(v)
		if b.Len() > maxDocumentBytes {
			return "", errors.New("document exceeds limit")
		}
	}
	if b.Len() == 0 {
		return "", errors.New("document content missing")
	}
	return b.String(), nil
}
func SearchDocuments(ctx context.Context, ids []string, query string) (string, []string, error) {
	return RetrieveDocuments(ctx, ids, query, DocumentEmbedding{}, "lexical")
}
func RetrieveDocuments(ctx context.Context, ids []string, query string, embedding DocumentEmbedding, mode string) (string, []string, error) {
	if len(ids) == 0 || len(ids) > 8 || len(query) > 500 || len(terms(query)) == 0 {
		return "", nil, errors.New("invalid document search")
	}
	for _, id := range ids {
		if !studioID.MatchString(id) {
			return "", nil, errors.New("invalid document scope")
		}
	}
	rows, e := db.Select[documentRow](ctx, "select id,title,ciphertext from chichi_agent_documents where id in (?) order by id limit 8", db.In(ids))
	if e != nil {
		return "", nil, e
	}
	legacyStart := time.Now()
	legacyText, legacySources, legacyErr := retrieveLegacyEvidence(ctx, rows, query, embedding, mode)
	legacyMS := time.Since(legacyStart).Milliseconds()
	if !advancedRAGEnabled() {
		return legacyText, legacySources, legacyErr
	}
	advancedStart := time.Now()
	advanced, advancedErr := advancedRetrieveDocuments(ctx, rows, query, mode)
	advancedMS := time.Since(advancedStart).Milliseconds()
	rollout := advancedRAGRollout()
	selected := "legacy"
	if rollout == "primary" && advancedErr == nil && (len(advanced.Sources) > 0 || legacyErr != nil || len(legacySources) == 0) {
		selected = "advanced"
		recordRetrievalComparison(ctx, mode, rollout, legacySources, legacyErr, legacyMS, advanced, advancedErr, advancedMS, selected)
		return advanced.Evidence, advanced.Sources, nil
	}
	if rollout == "primary" && advancedErr == nil && len(advanced.Sources) == 0 && len(legacySources) > 0 {
		selected = "legacy_fallback_empty_advanced"
	}
	recordRetrievalComparison(ctx, mode, rollout, legacySources, legacyErr, legacyMS, advanced, advancedErr, advancedMS, selected)
	return legacyText, legacySources, legacyErr
}
func retrieveLegacyEvidence(ctx context.Context, rows []documentRow, query string, embedding DocumentEmbedding, mode string) (string, []string, error) {
	candidates := []evidence{}
	var e error
	if mode == "semantic" || mode == "hybrid" {
		if embedding.Ready() {
			candidates, e = scoreHybrid(ctx, rows, query, embedding, mode)
			if e != nil && mode == "semantic" {
				return "", nil, e
			}
			if e == nil && mode == "semantic" {
				return renderEvidence(candidates)
			}
		} else if mode == "semantic" {
			return "", nil, errors.New("semantic retrieval not configured")
		}
		if e == nil && len(candidates) > 0 {
			return renderEvidence(candidates)
		}
	}
	for _, r := range rows {
		body, e := loadDocumentBody(ctx, r)
		if e != nil {
			return "", nil, e
		}
		candidates = append(candidates, rankDocument(r.Title, body, query)...)
	}
	return renderEvidence(candidates)
}
func renderEvidence(candidates []evidence) (string, []string, error) {
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Score > candidates[j].Score })
	if len(candidates) == 0 {
		return "No matching document evidence was found.", nil, nil
	}
	if len(candidates) > 3 {
		candidates = candidates[:3]
	}
	parts := []string{}
	sources := []string{}
	for _, v := range candidates {
		label := fmt.Sprintf("Source: %s (chunk %d)", v.Title, v.Chunk)
		sources = append(sources, label)
		parts = append(parts, label+"\n"+v.Text)
	}
	return strings.Join(parts, "\n\n"), sources, nil
}
