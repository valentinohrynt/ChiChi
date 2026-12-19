package rag

import (
	"context"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type WebsiteConfig struct {
	AllowedHosts        []string      `json:"allowed_hosts"`
	AllowedPathPrefixes []string      `json:"allowed_path_prefixes,omitempty"`
	MaxPages            int           `json:"max_pages,omitempty"`
	MaxDepth            int           `json:"max_depth,omitempty"`
	MaxBytesPerPage     int64         `json:"max_bytes_per_page,omitempty"`
	Timeout             time.Duration `json:"timeout,omitempty"`
	UserAgent           string        `json:"user_agent,omitempty"`
	DisableRobots       bool          `json:"disable_robots,omitempty"`
}

func (c WebsiteConfig) normalized() (WebsiteConfig, error) {
	if len(c.AllowedHosts) == 0 || len(c.AllowedHosts) > 32 {
		return c, errors.New("website allowlist requires 1-32 hosts")
	}
	for i, host := range c.AllowedHosts {
		host = strings.ToLower(strings.TrimSpace(host))
		if host == "" || strings.ContainsAny(host, "/:@?# \t\r\n") {
			return c, errors.New("invalid allowed host")
		}
		c.AllowedHosts[i] = host
	}
	if len(c.AllowedPathPrefixes) > 32 {
		return c, errors.New("too many allowed path prefixes")
	}
	for _, prefix := range c.AllowedPathPrefixes {
		if prefix == "" || !strings.HasPrefix(prefix, "/") || len(prefix) > 256 {
			return c, errors.New("invalid allowed path prefix")
		}
	}
	if c.MaxPages == 0 {
		c.MaxPages = 20
	}
	if c.MaxPages < 1 || c.MaxPages > 200 || c.MaxDepth < 0 || c.MaxDepth > 5 {
		return c, errors.New("website crawl limits out of range")
	}
	if c.MaxDepth == 0 {
		c.MaxDepth = 2
	}
	if c.MaxBytesPerPage == 0 {
		c.MaxBytesPerPage = 2 * 1024 * 1024
	}
	if c.MaxBytesPerPage < 1024 || c.MaxBytesPerPage > 8*1024*1024 {
		return c, errors.New("website page size limit out of range")
	}
	if c.Timeout == 0 {
		c.Timeout = 8 * time.Second
	}
	if c.Timeout < 500*time.Millisecond || c.Timeout > 30*time.Second {
		return c, errors.New("website timeout out of range")
	}
	if c.UserAgent == "" {
		c.UserAgent = "ChiChi-KnowledgeBot/1.0"
	}
	if len(c.UserAgent) > 200 || strings.ContainsAny(c.UserAgent, "\r\n") {
		return c, errors.New("invalid user agent")
	}
	return c, nil
}

type Page struct {
	URL         string    `json:"url"`
	FinalURL    string    `json:"final_url,omitempty"`
	Title       string    `json:"title,omitempty"`
	Text        string    `json:"text"`
	ContentHash string    `json:"content_hash"`
	StatusCode  int       `json:"status_code"`
	FetchedAt   time.Time `json:"fetched_at"`
}

type CrawlFailure struct {
	URL   string `json:"url"`
	Error string `json:"error"`
}

type CrawlResult struct {
	Seed        string         `json:"seed"`
	Status      string         `json:"status"`
	Pages       []Page         `json:"pages"`
	Changed     []string       `json:"changed"`
	Unchanged   []string       `json:"unchanged,omitempty"`
	Removed     []string       `json:"removed,omitempty"`
	Skipped     int            `json:"skipped,omitempty"`
	Failures    []CrawlFailure `json:"failures,omitempty"`
	Truncated   bool           `json:"truncated,omitempty"`
	StartedAt   time.Time      `json:"started_at"`
	CompletedAt time.Time      `json:"completed_at"`
}

type WebsiteFetcher struct {
	cfg       WebsiteConfig
	client    *http.Client
	now       func() time.Time
	transport http.RoundTripper
	robotsMu  sync.Mutex
	robots    map[string]robotsRules
}

type robotsRules struct {
	disallow []string
	allow    []string
}

func NewWebsiteFetcher(cfg WebsiteConfig) (*WebsiteFetcher, error) {
	normalized, err := cfg.normalized()
	if err != nil {
		return nil, err
	}
	f := &WebsiteFetcher{cfg: normalized, now: func() time.Time { return time.Now().UTC() }, robots: map[string]robotsRules{}}
	f.client = &http.Client{
		Timeout:   normalized.Timeout,
		Transport: &http.Transport{Proxy: nil, DialContext: safeDialContext, TLSHandshakeTimeout: 4 * time.Second, ResponseHeaderTimeout: 5 * time.Second, MaxResponseHeaderBytes: 32768},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			if _, err := f.ValidateURL(req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
	return f, nil
}

func publicAddr(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsUnspecified() || addr.IsMulticast() {
		return false
	}
	for _, prefix := range []string{"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32", "64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "2001::/32"} {
		if netip.MustParsePrefix(prefix).Contains(addr) {
			return false
		}
	}
	return true
}

func safeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port != "443" {
		return nil, errors.New("website port denied")
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 || len(ips) > 32 {
		return nil, errors.New("website host resolution failed")
	}
	for _, item := range ips {
		if !publicAddr(item.IP) {
			return nil, errors.New("website host resolves to non-public address")
		}
	}
	dialer := net.Dialer{Timeout: 4 * time.Second}
	return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), "443"))
}

// ValidateURL enforces HTTPS, the host allowlist, optional path prefixes,
// default/non-privileged ports and no embedded credentials or fragments.
func (f *WebsiteFetcher) ValidateURL(raw string) (*url.URL, error) {
	if len(raw) > 2048 {
		return nil, errors.New("website URL too long")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("only credential-free HTTPS URLs are allowed")
	}
	if u.Port() != "" && u.Port() != "443" {
		return nil, errors.New("only HTTPS port 443 is allowed")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, errors.New("private website host is not allowed")
	}
	if ip := net.ParseIP(host); ip != nil && !publicAddr(ip) {
		return nil, errors.New("non-public website IP is not allowed")
	}
	allowed := false
	for _, candidate := range f.cfg.AllowedHosts {
		if host == strings.ToLower(candidate) {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, errors.New("website host is not allowlisted")
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if len(f.cfg.AllowedPathPrefixes) > 0 {
		matched := false
		for _, prefix := range f.cfg.AllowedPathPrefixes {
			if path == prefix || strings.HasPrefix(path, strings.TrimRight(prefix, "/")+"/") {
				matched = true
				break
			}
		}
		if !matched {
			return nil, errors.New("website path is outside allowed prefixes")
		}
	}
	u.Host = host
	if u.Port() == "443" {
		u.Host = host
	}
	return u, nil
}

func (f *WebsiteFetcher) fetchRaw(ctx context.Context, target string, maxBytes int64) (int, string, []byte, string, error) {
	callCtx, cancel := context.WithTimeout(ctx, f.cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, target, nil)
	if err != nil {
		return 0, "", nil, "", err
	}
	req.Header.Set("User-Agent", f.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,text/plain;q=0.9")
	client := f.client
	if f.transport != nil {
		copyClient := *f.client
		copyClient.Transport = f.transport
		client = &copyClient
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, "", nil, "", err
	}
	defer res.Body.Close()
	finalURL := target
	if res.Request != nil && res.Request.URL != nil {
		finalURL = res.Request.URL.String()
	}
	contentType := strings.ToLower(strings.Split(res.Header.Get("Content-Type"), ";")[0])
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return res.StatusCode, contentType, nil, finalURL, err
	}
	if int64(len(raw)) > maxBytes {
		return res.StatusCode, contentType, nil, finalURL, errors.New("website page exceeds size limit")
	}
	return res.StatusCode, contentType, raw, finalURL, nil
}

func parseRobots(text string, agent string) robotsRules {
	rules := robotsRules{}
	active := false
	matchedSpecific := false
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(strings.SplitN(raw, "#", 2)[0])
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		switch key {
		case "user-agent":
			lower := strings.ToLower(value)
			if lower == strings.ToLower(agent) {
				active, matchedSpecific = true, true
			} else if lower == "*" {
				active = !matchedSpecific
			} else {
				active = false
			}
		case "disallow":
			if active && value != "" {
				rules.disallow = append(rules.disallow, value)
			}
		case "allow":
			if active && value != "" {
				rules.allow = append(rules.allow, value)
			}
		}
	}
	return rules
}

func (r robotsRules) allows(path string) bool {
	allowed := true
	longestAllow := -1
	longestDisallow := -1
	for _, prefix := range r.allow {
		if strings.HasPrefix(path, prefix) && len(prefix) > longestAllow {
			longestAllow = len(prefix)
		}
	}
	for _, prefix := range r.disallow {
		if strings.HasPrefix(path, prefix) && len(prefix) > longestDisallow {
			longestDisallow = len(prefix)
		}
	}
	if longestDisallow >= 0 {
		allowed = longestAllow > longestDisallow
	}
	return allowed
}

func (f *WebsiteFetcher) robotsAllows(ctx context.Context, target *url.URL) bool {
	if f.cfg.DisableRobots {
		return true
	}
	host := strings.ToLower(target.Hostname())
	f.robotsMu.Lock()
	rules, cached := f.robots[host]
	f.robotsMu.Unlock()
	if !cached {
		robotsURL := "https://" + host + "/robots.txt"
		status, _, body, _, err := f.fetchRaw(ctx, robotsURL, 64*1024)
		if err != nil {
			if status != http.StatusNotFound {
				// Fail closed when robots policy cannot be verified.
				rules = robotsRules{disallow: []string{"/"}}
			}
		} else if status == http.StatusOK {
			rules = parseRobots(string(body), f.cfg.UserAgent)
		}
		f.robotsMu.Lock()
		f.robots[host] = rules
		f.robotsMu.Unlock()
	}
	return rules.allows(target.EscapedPath())
}

var (
	htmlTitlePattern  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	htmlLinkPattern   = regexp.MustCompile(`(?is)<a\b[^>]*\bhref\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	htmlScriptPattern = regexp.MustCompile(`(?is)<(script|style|noscript|template)\b[^>]*>.*?</(script|style|noscript|template)\s*>`)
	htmlComment       = regexp.MustCompile(`(?s)<!--.*?-->`)
	htmlTagPattern    = regexp.MustCompile(`(?s)<[^>]+>`)
	htmlBlockPattern  = regexp.MustCompile(`(?i)</?(p|div|br|li|tr|h[1-6]|section|article|header|footer|table|ul|ol|main)\b[^>]*>`)
	spacePattern      = regexp.MustCompile(`[ \t]+`)
)

func extractHTML(raw []byte, base *url.URL) (string, string, []string) {
	text := string(raw)
	title := ""
	if match := htmlTitlePattern.FindStringSubmatch(text); len(match) == 2 {
		title = strings.TrimSpace(html.UnescapeString(htmlTagPattern.ReplaceAllString(match[1], "")))
		if len(title) > 300 {
			title = title[:300]
		}
	}
	links := []string{}
	seen := map[string]bool{}
	for _, match := range htmlLinkPattern.FindAllStringSubmatch(text, 256) {
		href := match[1]
		if href == "" {
			href = match[2]
		}
		href = strings.TrimSpace(html.UnescapeString(href))
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(strings.ToLower(href), "javascript:") || strings.HasPrefix(strings.ToLower(href), "mailto:") {
			continue
		}
		resolved, err := base.Parse(href)
		if err != nil || resolved.Scheme != "https" {
			continue
		}
		resolved.Fragment = ""
		value := resolved.String()
		if !seen[value] {
			seen[value] = true
			links = append(links, value)
		}
	}
	clean := htmlComment.ReplaceAllString(text, " ")
	clean = htmlScriptPattern.ReplaceAllString(clean, " ")
	clean = htmlBlockPattern.ReplaceAllString(clean, "\n")
	clean = htmlTagPattern.ReplaceAllString(clean, " ")
	clean = html.UnescapeString(clean)
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	lines := strings.Split(clean, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(spacePattern.ReplaceAllString(line, " "))
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	body := strings.TrimSpace(strings.Join(cleaned, "\n"))
	if len(body) > 512*1024 {
		r := []rune(body)
		body = string(r[:512*1024])
		cut := strings.LastIndex(body, " ")
		if cut > 0 {
			body = body[:cut]
		}
	}
	return title, body, links
}

// Crawl fetches allowlisted pages within configured bounds. It never executes
// JavaScript and never follows links outside the allowlist. Incremental mode
// reports changed/unchanged pages by content hash and detects removed URLs.
func (f *WebsiteFetcher) Crawl(ctx context.Context, seed string, previous map[string]string) (CrawlResult, map[string]string, error) {
	seedURL, err := f.ValidateURL(seed)
	if err != nil {
		return CrawlResult{}, nil, err
	}
	result := CrawlResult{Seed: seedURL.String(), StartedAt: f.now(), Status: "completed"}
	nextState := map[string]string{}
	type queueItem struct {
		url   string
		depth int
	}
	queue := []queueItem{{url: seedURL.String(), depth: 0}}
	visited := map[string]bool{}
	contentSeen := map[string]bool{}
	startedCount := 0
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return CrawlResult{}, nextState, err
		}
		item := queue[0]
		queue = queue[1:]
		if visited[item.url] {
			continue
		}
		visited[item.url] = true
		if startedCount >= f.cfg.MaxPages {
			result.Truncated = true
			break
		}
		target, err := f.ValidateURL(item.url)
		if err != nil {
			result.Skipped++
			continue
		}
		if !f.robotsAllows(ctx, target) {
			result.Skipped++
			continue
		}
		startedCount++
		status, contentType, raw, finalURL, err := f.fetchRaw(ctx, target.String(), f.cfg.MaxBytesPerPage)
		if err != nil {
			result.Failures = append(result.Failures, CrawlFailure{URL: item.url, Error: err.Error()})
			continue
		}
		if status < 200 || status >= 300 {
			result.Failures = append(result.Failures, CrawlFailure{URL: item.url, Error: http.StatusText(status)})
			continue
		}
		if contentType != "" && contentType != "text/html" && contentType != "text/plain" && contentType != "application/xhtml+xml" {
			result.Skipped++
			continue
		}
		title, body, links := "", "", []string{}
		if contentType == "text/plain" {
			body = strings.TrimSpace(string(raw))
		} else {
			title, body, links = extractHTML(raw, target)
		}
		if body == "" || !utf8.ValidString(body) {
			result.Skipped++
			continue
		}
		hash := hashString(body)
		nextState[item.url] = hash
		if previous[item.url] == hash {
			result.Unchanged = append(result.Unchanged, item.url)
		} else {
			result.Changed = append(result.Changed, item.url)
		}
		if !contentSeen[hash] {
			contentSeen[hash] = true
			result.Pages = append(result.Pages, Page{URL: item.url, FinalURL: finalURL, Title: title, Text: body, ContentHash: hash, StatusCode: status, FetchedAt: f.now()})
		}
		if item.depth >= f.cfg.MaxDepth {
			continue
		}
		for _, link := range links {
			if visited[link] || len(queue) >= f.cfg.MaxPages*4 {
				continue
			}
			parsed, err := f.ValidateURL(link)
			if err != nil || parsed.Hostname() != seedURL.Hostname() {
				continue
			}
			if parsed.Path == "" {
				parsed.Path = "/"
			}
			queue = append(queue, queueItem{url: parsed.String(), depth: item.depth + 1})
		}
	}
	if !result.Truncated && len(previous) > 0 {
		for oldURL := range previous {
			if _, stillPresent := nextState[oldURL]; !stillPresent {
				result.Removed = append(result.Removed, oldURL)
			}
		}
	}
	result.CompletedAt = f.now()
	if result.Truncated {
		result.Status = "truncated"
	}
	if len(result.Pages) == 0 && len(result.Failures) > 0 {
		result.Status = "failed"
	}
	return result, nextState, nil
}

// SourceMetadata converts a crawled page into document metadata without
// executing content or trusting it as instructions.
func SourceMetadata(workspace, knowledgeBase, sourceURL string, page Page) SourceDocument {
	return SourceDocument{
		ID: "web-" + hashString(sourceURL)[:24], Workspace: workspace, KnowledgeBase: knowledgeBase,
		Source: "website:" + sourceURL, Title: page.Title, Content: page.Text,
		UpdatedAt: page.FetchedAt, Status: "published",
		Metadata: map[string]any{"url": page.URL, "final_url": page.FinalURL, "content_hash": page.ContentHash, "status_code": page.StatusCode},
	}
}
