package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"app/services/rag"
	"app/services/runtimeoptions"

	"go.laravel.com/cache"
	"go.laravel.com/db"
)

var websiteSourceIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

type WebsiteSource struct {
	ID                  string     `json:"id"`
	Workspace           string     `json:"workspace"`
	KnowledgeBase       string     `json:"knowledge_base"`
	SeedURL             string     `json:"seed_url"`
	AllowedHosts        []string   `json:"allowed_hosts"`
	AllowedPathPrefixes []string   `json:"allowed_path_prefixes,omitempty"`
	MaxPages            int        `json:"max_pages"`
	MaxDepth            int        `json:"max_depth"`
	MaxBytesPerPage     int64      `json:"max_bytes_per_page"`
	TimeoutMS           int        `json:"timeout_ms"`
	IntervalMinutes     int        `json:"interval_minutes"`
	Status              string     `json:"status"`
	Revision            string     `json:"revision,omitempty"`
	LastCrawlAt         *time.Time `json:"last_crawl_at,omitempty"`
	LastError           string     `json:"last_error,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type websiteSourceRow struct {
	ID                  string     `db:"id"`
	Workspace           string     `db:"workspace"`
	KnowledgeBase       string     `db:"knowledge_base"`
	SeedURL             string     `db:"seed_url"`
	AllowedHosts        string     `db:"allowed_hosts"`
	AllowedPathPrefixes string     `db:"allowed_path_prefixes"`
	MaxPages            int        `db:"max_pages"`
	MaxDepth            int        `db:"max_depth"`
	MaxBytesPerPage     int64      `db:"max_bytes_per_page"`
	TimeoutMS           int        `db:"timeout_ms"`
	IntervalMinutes     int        `db:"interval_minutes"`
	Status              string     `db:"status"`
	Revision            string     `db:"revision"`
	LastCrawlAt         *time.Time `db:"last_crawl_at"`
	LastError           *string    `db:"last_error"`
	CreatedAt           time.Time  `db:"created_at"`
	UpdatedAt           time.Time  `db:"updated_at"`
}

const websiteSourceColumns = "id,workspace,knowledge_base,seed_url,allowed_hosts,allowed_path_prefixes,max_pages,max_depth,max_bytes_per_page,timeout_ms,interval_minutes,status,revision,last_crawl_at,last_error,created_at,updated_at"

func decodeWebsiteSource(row websiteSourceRow) (WebsiteSource, error) {
	source := WebsiteSource{
		ID: row.ID, Workspace: row.Workspace, KnowledgeBase: row.KnowledgeBase, SeedURL: row.SeedURL,
		MaxPages: row.MaxPages, MaxDepth: row.MaxDepth, MaxBytesPerPage: row.MaxBytesPerPage,
		TimeoutMS: row.TimeoutMS, IntervalMinutes: row.IntervalMinutes, Status: row.Status,
		Revision: row.Revision, LastCrawlAt: row.LastCrawlAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if row.LastError != nil {
		source.LastError = *row.LastError
	}
	if err := json.Unmarshal([]byte(row.AllowedHosts), &source.AllowedHosts); err != nil {
		return WebsiteSource{}, errors.New("website allowlist corrupted")
	}
	if row.AllowedPathPrefixes != "" {
		if err := json.Unmarshal([]byte(row.AllowedPathPrefixes), &source.AllowedPathPrefixes); err != nil {
			return WebsiteSource{}, errors.New("website path allowlist corrupted")
		}
	}
	return source, nil
}

func websiteFetcherConfig(source WebsiteSource) rag.WebsiteConfig {
	timeout := time.Duration(source.TimeoutMS) * time.Millisecond
	return rag.WebsiteConfig{
		AllowedHosts: source.AllowedHosts, AllowedPathPrefixes: source.AllowedPathPrefixes,
		MaxPages: source.MaxPages, MaxDepth: source.MaxDepth,
		MaxBytesPerPage: source.MaxBytesPerPage, Timeout: timeout,
	}
}

func normalizeWebsiteSource(source WebsiteSource) (WebsiteSource, error) {
	workspace, err := normalizeWorkspace(source.Workspace)
	if err != nil {
		return source, err
	}
	source.Workspace = workspace
	if !websiteSourceIDPattern.MatchString(source.ID) {
		return source, errors.New("invalid website source ID")
	}
	if len(source.SeedURL) > 2048 || len(source.KnowledgeBase) > 64 {
		return source, errors.New("website source metadata too large")
	}
	if source.TimeoutMS == 0 {
		source.TimeoutMS = 8000
	}
	if source.MaxBytesPerPage == 0 {
		source.MaxBytesPerPage = 2 * 1024 * 1024
	}
	if source.TimeoutMS < 500 || source.TimeoutMS > 30000 || source.IntervalMinutes != 0 && (source.IntervalMinutes < 5 || source.IntervalMinutes > 1440) {
		return source, errors.New("website crawl limits out of range")
	}
	config := websiteFetcherConfig(source)
	fetcher, err := rag.NewWebsiteFetcher(config)
	if err != nil {
		return source, err
	}
	normalizedURL, err := fetcher.ValidateURL(source.SeedURL)
	if err != nil {
		return source, err
	}
	source.SeedURL = normalizedURL.String()
	if source.Status == "" {
		source.Status = "idle"
	}
	return source, nil
}

func GetWebsiteSource(ctx context.Context, workspace, id string) (WebsiteSource, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return WebsiteSource{}, err
	}
	if !websiteSourceIDPattern.MatchString(id) {
		return WebsiteSource{}, errors.New("invalid website source ID")
	}
	rows, err := db.Select[websiteSourceRow](ctx, "select "+websiteSourceColumns+" from chichi_website_sources where workspace=? and id=?", workspace, id)
	if err != nil {
		return WebsiteSource{}, err
	}
	if len(rows) == 0 {
		return WebsiteSource{}, errors.New("website source not found")
	}
	return decodeWebsiteSource(rows[0])
}

func ListWebsiteSources(ctx context.Context, workspace string, limit int) ([]WebsiteSource, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := db.Select[websiteSourceRow](ctx, "select "+websiteSourceColumns+" from chichi_website_sources where workspace=? order by updated_at desc,id asc limit ?", workspace, limit)
	if err != nil {
		return nil, err
	}
	out := make([]WebsiteSource, 0, len(rows))
	for _, row := range rows {
		source, err := decodeWebsiteSource(row)
		if err != nil {
			return nil, err
		}
		out = append(out, source)
	}
	return out, nil
}

func SaveWebsiteSource(ctx context.Context, source WebsiteSource, expectedRevision string) (WebsiteSource, error) {
	source, err := normalizeWebsiteSource(source)
	if err != nil {
		return source, err
	}
	acquired, err := cache.Lock("chichi:website:sources", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		rows, err := db.Select[websiteSourceRow](ctx, "select "+websiteSourceColumns+" from chichi_website_sources where workspace=? and id=?", source.Workspace, source.ID)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if len(rows) == 0 {
			if expectedRevision != "" {
				return errors.New("stale website source revision")
			}
			count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_website_sources where workspace=?", source.Workspace)
			if err != nil || count >= 50 {
				return errors.New("website source limit reached")
			}
			revision, err := randomRevision()
			if err != nil {
				return err
			}
			source.Revision, source.Status, source.CreatedAt, source.UpdatedAt = revision, "idle", now, now
			hosts, _ := json.Marshal(source.AllowedHosts)
			paths, _ := json.Marshal(source.AllowedPathPrefixes)
			_, err = db.Exec(ctx, "insert into chichi_website_sources (id,workspace,knowledge_base,seed_url,allowed_hosts,allowed_path_prefixes,max_pages,max_depth,max_bytes_per_page,timeout_ms,interval_minutes,status,revision,last_crawl_at,last_error,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
				source.ID, source.Workspace, source.KnowledgeBase, source.SeedURL, string(hosts), string(paths),
				source.MaxPages, source.MaxDepth, source.MaxBytesPerPage, source.TimeoutMS, source.IntervalMinutes,
				source.Status, source.Revision, nil, nil, now, now)
			return err
		}
		existing, err := decodeWebsiteSource(rows[0])
		if err != nil {
			return err
		}
		if existing.Revision != expectedRevision {
			return errors.New("stale website source revision")
		}
		revision, err := randomRevision()
		if err != nil {
			return err
		}
		source.Revision, source.CreatedAt, source.UpdatedAt = revision, existing.CreatedAt, now
		source.Status, source.LastCrawlAt, source.LastError = existing.Status, existing.LastCrawlAt, existing.LastError
		hosts, _ := json.Marshal(source.AllowedHosts)
		paths, _ := json.Marshal(source.AllowedPathPrefixes)
		result, err := db.Exec(ctx, "update chichi_website_sources set knowledge_base=?,seed_url=?,allowed_hosts=?,allowed_path_prefixes=?,max_pages=?,max_depth=?,max_bytes_per_page=?,timeout_ms=?,interval_minutes=?,revision=?,updated_at=? where workspace=? and id=? and revision=?",
			source.KnowledgeBase, source.SeedURL, string(hosts), string(paths), source.MaxPages, source.MaxDepth,
			source.MaxBytesPerPage, source.TimeoutMS, source.IntervalMinutes, source.Revision, now,
			source.Workspace, source.ID, expectedRevision)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			return errors.New("stale website source revision")
		}
		return nil
	})
	if err != nil {
		return source, err
	}
	if !acquired {
		return source, errors.New("website source store busy")
	}
	return source, nil
}

type websitePageRow struct {
	ID          string    `db:"id"`
	SourceID    string    `db:"source_id"`
	Workspace   string    `db:"workspace"`
	URL         string    `db:"url"`
	DocumentID  string    `db:"document_id"`
	Title       string    `db:"title"`
	ContentHash string    `db:"content_hash"`
	Status      string    `db:"status"`
	FetchedAt   time.Time `db:"fetched_at"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

func pageRowID(sourceID, url string) string {
	return "wp-" + sha256Hex(sourceID + "|" + url)[:24]
}

func WebsitePageSources(ctx context.Context, workspace, sourceID string) ([]string, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	if !websiteSourceIDPattern.MatchString(sourceID) {
		return nil, errors.New("invalid website source ID")
	}
	rows, err := db.Select[struct {
		URL string `db:"url"`
	}](ctx, "select url from chichi_website_pages where workspace=? and source_id=? and status='active' order by url asc limit 2000", workspace, sourceID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, "website:"+row.URL)
	}
	return out, nil
}

type WebsiteSyncResult struct {
	SourceID   string             `json:"source_id"`
	Status     string             `json:"status"`
	Pages      int                `json:"pages"`
	Indexed    int                `json:"indexed"`
	Changed    []string           `json:"changed,omitempty"`
	Unchanged  []string           `json:"unchanged,omitempty"`
	Removed    []string           `json:"removed,omitempty"`
	Failures   []rag.CrawlFailure `json:"failures,omitempty"`
	Result     rag.CrawlResult    `json:"result"`
	DurationMS int64              `json:"duration_ms"`
}

// WebsiteCrawler is the bounded crawler contract used by website sync.
type WebsiteCrawler interface {
	ValidateURL(raw string) (*url.URL, error)
	Crawl(ctx context.Context, seed string, previous map[string]string) (rag.CrawlResult, map[string]string, error)
}

func SyncWebsiteSource(ctx context.Context, workspace, id string) (WebsiteSyncResult, error) {
	return SyncWebsiteSourceWith(ctx, workspace, id, nil, DefaultEmbedderForWorkspace(ctx, workspace))
}

// SyncWebsiteSourceWith allows callers/tests to inject a bounded crawler and
// embedder. Passing nil crawler uses the SSRF-safe website fetcher.
func SyncWebsiteSourceWith(ctx context.Context, workspace, id string, crawler WebsiteCrawler, embedder rag.EmbeddingProvider) (WebsiteSyncResult, error) {
	started := time.Now().UTC()
	out := WebsiteSyncResult{SourceID: id, Changed: []string{}, Unchanged: []string{}, Removed: []string{}, Failures: []rag.CrawlFailure{}}
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return out, err
	}
	if runtimeoptions.Get("CHICHI_WEBSITE_KNOWLEDGE_ENABLED") != "true" {
		return out, errors.New("website knowledge is disabled")
	}
	acquired, err := cache.Lock("chichi:website:sync:"+workspace+":"+id, 120*time.Second).Run(ctx, func(ctx context.Context) error {
		source, err := GetWebsiteSource(ctx, workspace, id)
		if err != nil {
			return err
		}
		if source.Status == "running" {
			return errors.New("website crawl already running")
		}
		now := time.Now().UTC()
		if _, err := db.Exec(ctx, "update chichi_website_sources set status='running',last_error=null,updated_at=? where workspace=? and id=?", now, workspace, id); err != nil {
			return err
		}
		failSync := func(syncErr error, crawlResult rag.CrawlResult) error {
			message := syncErr.Error()
			if len(message) > 2000 {
				message = message[:2000]
			}
			_, _ = db.Exec(ctx, "update chichi_website_sources set status='failed',last_error=?,last_crawl_at=?,updated_at=? where workspace=? and id=?", message, now, time.Now().UTC(), workspace, id)
			out.Status = "failed"
			return syncErr
		}
		previousRows, err := db.Select[websitePageRow](ctx, "select id,source_id,workspace,url,document_id,title,content_hash,status,fetched_at,created_at,updated_at from chichi_website_pages where workspace=? and source_id=?", workspace, id)
		if err != nil {
			return failSync(errors.New("website state unavailable"), out.Result)
		}
		previous := map[string]string{}
		previousByURL := map[string]websitePageRow{}
		for _, row := range previousRows {
			previousByURL[row.URL] = row
			if row.Status == "active" {
				previous[row.URL] = row.ContentHash
			}
		}
		if crawler == nil {
			fetcher, err := rag.NewWebsiteFetcher(websiteFetcherConfig(source))
			if err != nil {
				return failSync(errors.New("invalid website crawler configuration"), out.Result)
			}
			crawler = fetcher
		}
		crawlResult, nextState, err := crawler.Crawl(ctx, source.SeedURL, previous)
		out.Result = crawlResult
		if err != nil {
			return failSync(errors.New("website crawl failed: "+maskSecrets(err.Error())), crawlResult)
		}
		hashToDocID := map[string]string{}
		hashToPage := map[string]rag.Page{}
		hashToTitle := map[string]string{}
		for _, page := range crawlResult.Pages {
			doc := rag.SourceMetadata(workspace, source.KnowledgeBase, page.URL, page)
			doc.Metadata["website_source_id"] = source.ID
			if _, _, saveErr := SaveDocument(ctx, doc, DefaultChunkOptions(), embedder); saveErr != nil {
				out.Failures = append(out.Failures, rag.CrawlFailure{URL: page.URL, Error: "document indexing failed"})
				continue
			}
			out.Indexed++
			hashToDocID[page.ContentHash] = doc.ID
			hashToPage[page.ContentHash] = page
			hashToTitle[page.ContentHash] = page.Title
		}
		urls := make([]string, 0, len(nextState))
		for pageURL := range nextState {
			urls = append(urls, pageURL)
		}
		sort.Strings(urls)
		for _, pageURL := range urls {
			hash := nextState[pageURL]
			documentID := hashToDocID[hash]
			title := hashToTitle[hash]
			fetchedAt := now
			if !fetchedAt.IsZero() {
				fetchedAt = now
			}
			if page, ok := hashToPage[hash]; ok {
				fetchedAt = page.FetchedAt
				title = page.Title
			}
			if documentID == "" {
				if existing, ok := previousByURL[pageURL]; ok && existing.ContentHash == hash {
					documentID, title = existing.DocumentID, existing.Title
				}
			}
			if documentID == "" {
				out.Failures = append(out.Failures, rag.CrawlFailure{URL: pageURL, Error: "page content not indexed"})
				continue
			}
			if title == "" {
				title = pageURL
			}
			if len(title) > 256 {
				title = title[:256]
			}
			if _, err := db.Exec(ctx, "delete from chichi_website_pages where source_id=? and url=?", id, pageURL); err != nil {
				return failSync(errors.New("website page state write failed"), crawlResult)
			}
			if _, err := db.Exec(ctx, "insert into chichi_website_pages (id,source_id,workspace,url,document_id,title,content_hash,status,fetched_at,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)",
				pageRowID(id, pageURL), id, workspace, pageURL, documentID, title, hash, "active", fetchedAt, now, now); err != nil {
				return failSync(errors.New("website page state write failed"), crawlResult)
			}
			out.Pages++
		}
		removed := map[string]bool{}
		for _, pageURL := range crawlResult.Removed {
			removed[pageURL] = true
		}
		if !crawlResult.Truncated {
			for oldURL := range previousByURL {
				if _, stillActive := nextState[oldURL]; !stillActive {
					removed[oldURL] = true
				}
			}
		}
		removedURLs := make([]string, 0, len(removed))
		for pageURL := range removed {
			removedURLs = append(removedURLs, pageURL)
		}
		sort.Strings(removedURLs)
		for _, pageURL := range removedURLs {
			existing, ok := previousByURL[pageURL]
			if !ok || existing.Status == "removed" {
				continue
			}
			if _, err := db.Exec(ctx, "update chichi_website_pages set status='removed',updated_at=? where source_id=? and url=?", time.Now().UTC(), id, pageURL); err != nil {
				return failSync(errors.New("website page removal write failed"), crawlResult)
			}
			if existing.DocumentID != "" {
				active, err := db.SelectOne[int64](ctx, "select count(*) from chichi_website_pages where workspace=? and document_id=? and status='active'", workspace, existing.DocumentID)
				if err != nil {
					return failSync(errors.New("website removal check failed"), crawlResult)
				}
				if active == 0 {
					if err := DeleteDocument(ctx, workspace, existing.DocumentID); err != nil {
						return failSync(errors.New("removed page document cleanup failed"), crawlResult)
					}
				}
			}
			out.Removed = append(out.Removed, pageURL)
		}
		out.Changed = append(out.Changed, crawlResult.Changed...)
		out.Unchanged = append(out.Unchanged, crawlResult.Unchanged...)
		out.Failures = append(out.Failures, crawlResult.Failures...)
		status := crawlResult.Status
		if len(out.Failures) > 0 {
			if out.Pages > 0 {
				status = "completed_with_errors"
			} else {
				status = "failed"
			}
		}
		out.Status = status
		errorSummary := ""
		if len(out.Failures) > 0 {
			parts := make([]string, 0, len(out.Failures))
			for i, failure := range out.Failures {
				if i >= 10 {
					break
				}
				parts = append(parts, failure.URL+": "+failure.Error)
			}
			errorSummary = strings.Join(parts, "; ")
			if len(errorSummary) > 2000 {
				errorSummary = errorSummary[:2000]
			}
		}
		var lastError any
		if errorSummary != "" {
			lastError = errorSummary
		}
		if _, err := db.Exec(ctx, "update chichi_website_sources set status=?,last_error=?,last_crawl_at=?,updated_at=? where workspace=? and id=?", status, lastError, time.Now().UTC(), time.Now().UTC(), workspace, id); err != nil {
			return err
		}
		return nil
	})
	out.DurationMS = time.Since(started).Milliseconds()
	if err != nil {
		return out, err
	}
	if !acquired {
		return out, errors.New("website crawl busy")
	}
	return out, nil
}

func DeleteWebsiteSource(ctx context.Context, workspace, id, revision string) error {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return err
	}
	if !websiteSourceIDPattern.MatchString(id) {
		return errors.New("invalid website source ID")
	}
	acquired, err := cache.Lock("chichi:website:sources", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		source, err := GetWebsiteSource(ctx, workspace, id)
		if err != nil {
			return err
		}
		if source.Revision != revision {
			return errors.New("stale website source revision")
		}
		rows, err := db.Select[struct {
			DocumentID string `db:"document_id"`
		}](ctx, "select distinct document_id from chichi_website_pages where workspace=? and source_id=?", workspace, id)
		if err != nil {
			return err
		}
		if _, err := db.Exec(ctx, "delete from chichi_website_pages where workspace=? and source_id=?", workspace, id); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, "delete from chichi_website_sources where workspace=? and id=?", workspace, id); err != nil {
			return err
		}
		for _, row := range rows {
			if row.DocumentID == "" {
				continue
			}
			active, err := db.SelectOne[int64](ctx, "select count(*) from chichi_website_pages where workspace=? and document_id=? and status='active'", workspace, row.DocumentID)
			if err == nil && active == 0 {
				_ = DeleteDocument(ctx, workspace, row.DocumentID)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("website source store busy")
	}
	return nil
}

func maskSecrets(message string) string {
	if len(message) > 300 {
		message = message[:300]
	}
	return message
}

// Schedule runs at most one due website crawl per scheduler tick.
func Schedule(ctx context.Context) error {
	if runtimeoptions.Get("CHICHI_ADVANCED_RAG_ENABLED") != "true" || runtimeoptions.Get("CHICHI_WEBSITE_KNOWLEDGE_ENABLED") != "true" {
		return nil
	}
	now := time.Now().UTC()
	_, _ = db.Exec(ctx, "update chichi_website_sources set status='failed',last_error='interrupted crawl',updated_at=? where status='running' and updated_at<?", now, now.Add(-10*time.Minute))
	sources, err := ListWebsiteSources(ctx, "default", 100)
	if err != nil {
		return err
	}
	for _, source := range sources {
		if source.IntervalMinutes <= 0 || source.Status == "running" {
			continue
		}
		if source.LastCrawlAt != nil && now.Sub(*source.LastCrawlAt) < time.Duration(source.IntervalMinutes)*time.Minute {
			continue
		}
		_, err := SyncWebsiteSource(ctx, source.Workspace, source.ID)
		return err
	}
	return nil
}
