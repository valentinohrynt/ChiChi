package rag

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

type block struct {
	kind  string
	text  string
	level int
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func tokenEstimate(s string) int {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	if n == 0 {
		return 0
	}
	return (n + 3) / 4
}

// ChunkDocument preserves headings, paragraphs, tables, fenced code blocks
// and optional page boundaries. Tables/code are split only when they exceed
// MaxRunes; page markers (form feed) optionally create page-scoped chunks.
func ChunkDocument(doc SourceDocument, opts ChunkOptions) ([]Chunk, error) {
	opts, err := opts.normalized()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(doc.ID) == "" || strings.TrimSpace(doc.Workspace) == "" {
		return nil, errors.New("document ID and workspace required")
	}
	content := strings.TrimSpace(strings.ReplaceAll(doc.Content, "\r\n", "\n"))
	if content == "" || len(content) > 2*1024*1024 {
		return nil, errors.New("document content empty or too large")
	}
	pages := strings.Split(content, "\f")
	if len(pages) == 1 || !opts.PreservePages && !opts.PageAware {
		pages = []string{strings.Join(pages, "\n\n")}
		if opts.PageAware && len(pages) > 1 {
			// Kept for clarity: page-aware callers keep form-feed boundaries.
		}
	}
	chunks := []Chunk{}
	headingPath := []string{}
	pageHasMarker := strings.Contains(content, "\f")
	for pageIndex, pageText := range pages {
		if strings.TrimSpace(pageText) == "" {
			continue
		}
		blocks := parseBlocks(pageText, headingPath)
		// parseBlocks updates headingPath by value; carry last headings forward.
		if len(blocks) > 0 {
			for i := len(blocks) - 1; i >= 0; i-- {
				if blocks[i].kind == "heading" {
					headingPath = headingStackAfterPage(headingPath, blocks)
					break
				}
			}
		}
		var page *int
		if pageHasMarker && (opts.PreservePages || opts.PageAware) {
			p := pageIndex + 1
			page = &p
		}
		docChunks := combineBlocks(blocks, doc, opts, page)
		chunks = append(chunks, docChunks...)
	}
	if len(chunks) == 0 {
		return nil, errors.New("document produced no usable chunks")
	}
	if len(chunks) > 10000 {
		return nil, errors.New("document exceeds maximum chunk count")
	}
	for i := range chunks {
		chunks[i].Ordinal = i + 1
		chunks[i].ID = doc.ID + "-" + hashString(doc.ID + "|" + strconv.Itoa(i+1))[:16]
	}
	return chunks, nil
}

// headingStackAfterPage returns the heading stack implied by a page's final
// heading sequence so page-spanning sections keep their context.
func headingStackAfterPage(previous []string, blocks []block) []string {
	stack := append([]string{}, previous...)
	for _, b := range blocks {
		if b.kind != "heading" {
			continue
		}
		level := b.level
		if level < 1 {
			level = 1
		}
		for len(stack) >= level {
			stack = stack[:len(stack)-1]
		}
		for len(stack) < level-1 {
			stack = append(stack, "")
		}
		stack = append(stack, strings.TrimSpace(b.text))
	}
	return stack
}

func parseBlocks(text string, inherited []string) []block {
	lines := strings.Split(text, "\n")
	blocks := []block{}
	stack := append([]string{}, inherited...)
	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			marker := trimmed[:3]
			var code []string
			code = append(code, line)
			i++
			for i < len(lines) {
				code = append(code, lines[i])
				if strings.HasPrefix(strings.TrimSpace(lines[i]), marker) {
					i++
					break
				}
				i++
			}
			blocks = append(blocks, block{kind: "code", text: strings.Join(code, "\n")})
			continue
		}
		if level, title, ok := markdownHeading(line); ok {
			for len(stack) >= level {
				stack = stack[:len(stack)-1]
			}
			for len(stack) < level-1 {
				stack = append(stack, "")
			}
			stack = append(stack, title)
			blocks = append(blocks, block{kind: "heading", text: strings.Join(stack, " / "), level: level})
			i++
			continue
		}
		if isTableLine(line) {
			var table []string
			for i < len(lines) && isTableLine(lines[i]) {
				table = append(table, lines[i])
				i++
			}
			blocks = append(blocks, block{kind: "table", text: strings.Join(table, "\n")})
			continue
		}
		var paragraph []string
		for i < len(lines) {
			if strings.TrimSpace(lines[i]) == "" {
				break
			}
			if _, _, ok := markdownHeading(lines[i]); ok {
				break
			}
			if strings.HasPrefix(strings.TrimSpace(lines[i]), "```") || strings.HasPrefix(strings.TrimSpace(lines[i]), "~~~") {
				break
			}
			if isTableLine(lines[i]) {
				break
			}
			paragraph = append(paragraph, strings.TrimSpace(lines[i]))
			i++
		}
		if len(paragraph) > 0 {
			blocks = append(blocks, block{kind: "paragraph", text: strings.Join(paragraph, "\n")})
		}
	}
	return blocks
}

func markdownHeading(line string) (int, string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "#") {
		return 0, "", false
	}
	level := 0
	for level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level >= len(trimmed) || trimmed[level] != ' ' {
		return 0, "", false
	}
	title := strings.TrimSpace(trimmed[level:])
	if title == "" {
		return 0, "", false
	}
	return level, title, true
}

func isTableLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") && strings.Count(trimmed, "|") >= 2
}

func combineBlocks(blocks []block, doc SourceDocument, opts ChunkOptions, page *int) []Chunk {
	out := []Chunk{}
	current := strings.Builder{}
	currentType := "paragraph"
	flush := func() {
		text := strings.TrimSpace(current.String())
		if text != "" {
			out = append(out, makeChunk(text, doc, page, currentType, opts))
		}
		current.Reset()
	}
	for _, b := range blocks {
		if b.kind == "heading" {
			flush()
			currentType = "heading"
			current.WriteString(b.text)
			flush()
			currentType = "paragraph"
			continue
		}
		if b.kind == "table" || b.kind == "code" {
			flush()
			if utf8.RuneCountInString(b.text) <= opts.MaxRunes {
				out = append(out, makeChunk(b.text, doc, page, b.kind, opts))
			} else {
				for _, part := range splitStructured(b.text, b.kind, opts) {
					out = append(out, makeChunk(part, doc, page, b.kind, opts))
				}
			}
			currentType = "paragraph"
			continue
		}
		bText := strings.TrimSpace(b.text)
		if utf8.RuneCountInString(bText) > opts.MaxRunes {
			flush()
			for _, part := range splitLongText(bText, opts) {
				out = append(out, makeChunk(part, doc, page, "paragraph", opts))
			}
			continue
		}
		if current.Len() == 0 {
			currentType = "paragraph"
			current.WriteString(bText)
			continue
		}
		candidate := current.String() + "\n\n" + bText
		if utf8.RuneCountInString(candidate) <= opts.MaxRunes {
			current.Reset()
			current.WriteString(candidate)
		} else {
			prefix := overlapTail(current.String(), opts.OverlapRunes)
			flush()
			if prefix != "" {
				current.WriteString(prefix)
				current.WriteString("\n\n")
			}
			current.WriteString(bText)
		}
	}
	flush()
	return out
}

func makeChunk(text string, doc SourceDocument, page *int, blockType string, opts ChunkOptions) Chunk {
	text = strings.TrimSpace(text)
	meta := map[string]any{}
	for k, v := range doc.Metadata {
		meta[k] = v
	}
	meta["source"] = doc.Source
	if page != nil {
		meta["page"] = *page
	}
	meta["block_type"] = blockType
	return Chunk{
		DocumentID: doc.ID, Workspace: doc.Workspace, KnowledgeBase: doc.KnowledgeBase, Source: doc.Source,
		Title: doc.Title, Content: text, Page: page, Language: doc.Language, Tags: append([]string(nil), doc.Tags...),
		Status: doc.Status, ACL: append([]string(nil), doc.ACL...), CreatedAt: doc.CreatedAt, UpdatedAt: doc.UpdatedAt,
		ContentHash: hashString(text), TokenEstimate: tokenEstimate(text), Metadata: meta, BlockType: blockType,
	}
}

func overlapTail(text string, runes int) string {
	if runes <= 0 {
		return ""
	}
	r := []rune(strings.TrimSpace(text))
	if len(r) <= runes {
		return string(r)
	}
	tail := r[len(r)-runes:]
	// Prefer starting at a sentence/word boundary.
	for i := 0; i < len(tail); i++ {
		if tail[i] == ' ' || tail[i] == '\n' || tail[i] == '.' {
			return strings.TrimSpace(string(tail[i+1:]))
		}
	}
	return string(tail)
}

func splitLongText(text string, opts ChunkOptions) []string {
	return splitWithOverlap(text, opts.MaxRunes, opts.OverlapRunes)
}

func splitWithOverlap(text string, maxRunes, overlap int) []string {
	r := []rune(strings.TrimSpace(text))
	out := []string{}
	for start := 0; start < len(r); {
		end := start + maxRunes
		if end >= len(r) {
			part := strings.TrimSpace(string(r[start:]))
			if part != "" {
				out = append(out, part)
			}
			break
		}
		cut := end
		// Avoid cutting in the middle of a word/sentence when possible.
		for i := end; i > start+maxRunes/2; i-- {
			if r[i-1] == '\n' || r[i-1] == ' ' || r[i-1] == '.' || r[i-1] == '。' {
				cut = i
				break
			}
		}
		part := strings.TrimSpace(string(r[start:cut]))
		if part != "" {
			out = append(out, part)
		}
		next := cut - overlap
		if next <= start {
			next = cut
		}
		start = next
	}
	return out
}

func splitStructured(text, kind string, opts ChunkOptions) []string {
	lines := strings.Split(text, "\n")
	if kind == "table" && len(lines) >= 2 {
		header := strings.Join(lines[:2], "\n")
		out := []string{}
		current := header
		for _, row := range lines[2:] {
			candidate := current + "\n" + row
			if utf8.RuneCountInString(candidate) <= opts.MaxRunes {
				current = candidate
				continue
			}
			if current != header {
				out = append(out, current)
				current = header + "\n" + row
			} else {
				for _, part := range splitWithOverlap(current, opts.MaxRunes, opts.OverlapRunes) {
					out = append(out, part)
				}
				current = row
			}
		}
		if strings.TrimSpace(current) != "" {
			out = append(out, current)
		}
		return out
	}
	return splitWithOverlap(text, opts.MaxRunes, opts.OverlapRunes)
}
