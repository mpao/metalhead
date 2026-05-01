package archive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"mh/internal/domain"
)

var allowedHosts = map[string]struct{}{
	"metal-archives.com":     {},
	"www.metal-archives.com": {},
}

var bandPathRegexp = regexp.MustCompile(`^/bands/[^/]+/(\d+)$`)
var discographyRowRegexp = regexp.MustCompile(
	`(?s)<tr>\s*<td[^>]*>.*?<a[^>]*>(.*?)</a>.*?</td>\s*<td[^>]*>(.*?)</td>\s*<td[^>]*>(.*?)</td>`,
)
var htmlTagRegexp = regexp.MustCompile(`<[^>]+>`)
var lineupRowRegexp = regexp.MustCompile(
	`(?is)<tr class="lineupRow">.*?<td[^>]*>(.*?)</td>\s*<td[^>]*>(.*?)</td>\s*</tr>`,
)
var currentLineupSectionRegexp = regexp.MustCompile(
	`(?is)<div id="band_tab_members_current".*?<table[^>]*>(.*?)</table>`,
)
var whitespaceRegexp = regexp.MustCompile(`\s+`)

// ErrBandNotFound indicates that a search did not produce any band candidate.
var ErrBandNotFound = errors.New("band not found")

// SearchResult contains either one unique candidate or a list for user disambiguation.
type SearchResult struct {
	Unique     *domain.BandCandidate
	Candidates []domain.BandCandidate
}

// BandSearcher defines search behavior used by the add command.
type BandSearcher interface {
	// SearchBand looks up a band by name on Metal Archives.
	SearchBand(ctx context.Context, name string) (SearchResult, error)
}

// LatestReleaseFetcher defines behavior used by the check command.
type LatestReleaseFetcher interface {
	// LatestRelease returns the latest release for a saved favorite band.
	LatestRelease(ctx context.Context, band domain.FavoriteBand) (domain.LatestRelease, error)
}

// BandInfoFetcher defines behavior used by the info command.
type BandInfoFetcher interface {
	// BandInfo returns country, status, lineup, and full discography for one band.
	BandInfo(ctx context.Context, band domain.FavoriteBand) (domain.BandInfo, error)
}

// BandService groups all archive operations used by application commands.
type BandService interface {
	BandSearcher
	LatestReleaseFetcher
	BandInfoFetcher
}

// Client provides Metal Archives search operations.
type Client struct {
	http      *http.Client
	baseURL   *url.URL
	userAgent string
}

// ClientConfig defines configurable values for the Metal Archives HTTP client.
type ClientConfig struct {
	BaseURL        string
	UserAgent      string
	TimeoutSeconds int
}

// NewClient creates a new Metal Archives client.
func NewClient(cfg ClientConfig) (*Client, error) {
	baseURL, err := parseAndValidateBaseURL(cfg.BaseURL)
	if err != nil {
		return nil, err
	}

	return &Client{
		http: &http.Client{
			Timeout: makeTimeout(cfg.TimeoutSeconds),
		},
		baseURL:   baseURL,
		userAgent: cfg.UserAgent,
	}, nil
}

// SearchBand performs the Metal Archives search flow and resolves unique/multi matches.
//
//nolint:gocyclo // Search flow has explicit branches for redirect/page/ajax behavior.
func (c *Client) SearchBand(ctx context.Context, name string) (SearchResult, error) {
	trimmedName, err := validateBandName(name)
	if err != nil {
		return SearchResult{}, err
	}

	req, err := c.newSearchRequest(ctx, trimmedName)
	if err != nil {
		return SearchResult{}, err
	}

	//nolint:bodyclose // Response body is always closed by deferred closeBody in this function.
	resp, err := c.executeRequest(req)
	if err != nil {
		return SearchResult{}, err
	}
	defer closeBody(resp.Body)

	result, err := c.parseSearchResponse(resp)
	if err != nil {
		return SearchResult{}, err
	}

	if result.Unique != nil || len(result.Candidates) > 0 {
		return result, nil
	}

	return c.searchBandAjax(ctx, trimmedName)
}

// LatestRelease retrieves the latest known release from the band discography table.
func (c *Client) LatestRelease(
	ctx context.Context,
	band domain.FavoriteBand,
) (domain.LatestRelease, error) {
	releases, err := c.fetchDiscography(ctx, band.ID)
	if err != nil {
		return domain.LatestRelease{}, err
	}

	if len(releases) == 0 {
		return domain.LatestRelease{}, fmt.Errorf("no releases found for band %s", band.ID)
	}

	return newestRelease(releases), nil
}

// BandInfo retrieves detailed metadata, lineup, and complete discography for one band.
//
//nolint:gocyclo // Info retrieval is split across network, parsing, and fallback branches.
func (c *Client) BandInfo(ctx context.Context, band domain.FavoriteBand) (domain.BandInfo, error) {
	pageURL, err := c.resolveBandPageURL(band)
	if err != nil {
		return domain.BandInfo{}, err
	}

	pageReq, err := c.newBandPageRequest(ctx, pageURL)
	if err != nil {
		return domain.BandInfo{}, err
	}

	//nolint:bodyclose // Response body is always closed by deferred closeBody in this function.
	pageResp, err := c.executeRequest(pageReq)
	if err != nil {
		return domain.BandInfo{}, err
	}
	defer closeBody(pageResp.Body)

	if pageResp.StatusCode < http.StatusOK || pageResp.StatusCode >= http.StatusMultipleChoices {
		return domain.BandInfo{}, fmt.Errorf("band page request failed: %s", pageResp.Status)
	}

	body, err := readResponseBody(pageResp.Body)
	if err != nil {
		return domain.BandInfo{}, err
	}

	releases, err := c.fetchDiscography(ctx, band.ID)
	if err != nil {
		return domain.BandInfo{}, err
	}

	htmlBody := string(body)
	return domain.BandInfo{
		Discography: releases,
		Lineup:      parseCurrentLineupRows(htmlBody),
		Country:     parseBandMetadataField(htmlBody, "Country of origin:"),
		Status:      parseBandMetadataField(htmlBody, "Status:"),
	}, nil
}

// parseAndValidateBaseURL validates a configured base URL and enforces host allowlisting.
func parseAndValidateBaseURL(raw string) (*url.URL, error) {
	candidate := strings.TrimSpace(raw)
	if candidate == "" {
		candidate = "https://www.metal-archives.com"
	}

	baseURL, err := url.Parse(candidate)
	if err != nil {
		return nil, fmt.Errorf("parse base URL: %w", err)
	}

	if baseURL.Scheme != "https" {
		return nil, fmt.Errorf("base URL must use https scheme")
	}

	host := strings.ToLower(baseURL.Hostname())
	if _, ok := allowedHosts[host]; !ok {
		return nil, fmt.Errorf("unsupported base URL host: %s", host)
	}

	baseURL.Path = strings.TrimRight(baseURL.Path, "/")
	baseURL.RawQuery = ""
	baseURL.Fragment = ""

	return baseURL, nil
}

// validateBandName trims and validates the input band name.
func validateBandName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", fmt.Errorf("band name is required")
	}

	return trimmed, nil
}

// newSearchRequest builds an HTTP request for the Metal Archives search page.
func (c *Client) newSearchRequest(ctx context.Context, name string) (*http.Request, error) {
	searchURL := *c.baseURL
	searchURL.Path = "/search"

	query := searchURL.Query()
	query.Set("searchString", name)
	query.Set("type", "band_name")
	searchURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req.Header.Set("User-Agent", c.userAgent)
	return req, nil
}

// newDiscographyURL builds the discography endpoint URL for a band ID.
func (c *Client) newDiscographyURL(bandID string) (string, error) {
	trimmedID := strings.TrimSpace(bandID)
	if trimmedID == "" {
		return "", fmt.Errorf("band ID is required")
	}

	discographyURL := *c.baseURL
	discographyURL.Path = fmt.Sprintf("/band/discography/id/%s/tab/all", trimmedID)

	return discographyURL.String(), nil
}

// newDiscographyRequest creates an HTTP request for the discography page.
func (c *Client) newDiscographyRequest(ctx context.Context, rawURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build discography request: %w", err)
	}

	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "text/html")

	return req, nil
}

// newBandPageRequest creates an HTTP request for one band page.
func (c *Client) newBandPageRequest(ctx context.Context, rawURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build band page request: %w", err)
	}

	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "text/html")

	return req, nil
}

// newAjaxSearchRequest builds the Metal Archives AJAX band search request.
func (c *Client) newAjaxSearchRequest(ctx context.Context, name string) (*http.Request, error) {
	searchURL := *c.baseURL
	searchURL.Path = "/search/ajax-band-search/"

	query := searchURL.Query()
	query.Set("field", "name")
	query.Set("query", name)
	searchURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build ajax request: %w", err)
	}

	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	return req, nil
}

// executeRequest runs an outbound HTTP request for a trusted Metal Archives URL.
func (c *Client) executeRequest(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, fmt.Errorf("request is nil")
	}

	host := strings.ToLower(req.URL.Hostname())
	if _, ok := allowedHosts[host]; !ok {
		return nil, fmt.Errorf("request host is not allowed: %s", host)
	}

	//nolint:gosec // Destination host is validated against an allowlist just above.
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request search page: %w", err)
	}

	return resp, nil
}

// parseSearchResponse maps an HTTP response into a search result.
//
//nolint:gocyclo // Branches represent distinct protocol outcomes and keep intent explicit.
func (c *Client) parseSearchResponse(resp *http.Response) (SearchResult, error) {
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return SearchResult{}, fmt.Errorf("search request failed: %s", resp.Status)
	}

	if band, ok := bandFromURL(resp.Request.URL); ok {
		return SearchResult{Unique: &band}, nil
	}

	body, err := readResponseBody(resp.Body)
	if err != nil {
		return SearchResult{}, err
	}

	candidates := parseCandidates(string(body), c.baseURL.String())
	if len(candidates) == 0 {
		return SearchResult{}, nil
	}

	if len(candidates) == 1 {
		only := candidates[0]
		return SearchResult{Unique: &only}, nil
	}

	return SearchResult{Candidates: candidates}, nil
}

// searchBandAjax calls the AJAX endpoint used by Metal Archives to get actual band rows.
//
//nolint:gocyclo,funlen // Request/parse/outcome branches are kept explicit in one function.
func (c *Client) searchBandAjax(ctx context.Context, name string) (SearchResult, error) {
	req, err := c.newAjaxSearchRequest(ctx, name)
	if err != nil {
		return SearchResult{}, err
	}

	//nolint:bodyclose // Response body is always closed by deferred closeBody in this function.
	resp, err := c.executeRequest(req)
	if err != nil {
		return SearchResult{}, err
	}
	defer closeBody(resp.Body)

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return SearchResult{}, fmt.Errorf("ajax search request failed: %s", resp.Status)
	}

	body, err := readResponseBody(resp.Body)
	if err != nil {
		return SearchResult{}, err
	}

	candidates, err := parseAjaxCandidates(body, c.baseURL.String())
	if err != nil {
		return SearchResult{}, err
	}

	if len(candidates) == 0 {
		return SearchResult{}, ErrBandNotFound
	}

	if len(candidates) == 1 {
		only := candidates[0]
		return SearchResult{Unique: &only}, nil
	}

	return SearchResult{Candidates: candidates}, nil
}

// readResponseBody reads and bounds a response body to a safe size.
func readResponseBody(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, 4*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("read search response: %w", err)
	}

	return data, nil
}

// makeTimeout converts timeout seconds to a duration with a safe default.
func makeTimeout(timeoutSeconds int) (d time.Duration) {
	if timeoutSeconds <= 0 {
		return 10 * time.Second
	}

	return time.Duration(timeoutSeconds) * time.Second
}

// closeBody closes a response body and ignores close errors.
func closeBody(body io.ReadCloser) {
	if body == nil {
		return
	}

	_ = body.Close()
}

// bandFromURL attempts to extract a unique band candidate from the final URL.
func bandFromURL(u *url.URL) (domain.BandCandidate, bool) {
	if u == nil {
		return domain.BandCandidate{}, false
	}

	matches := bandPathRegexp.FindStringSubmatch(u.EscapedPath())
	if len(matches) != 2 {
		return domain.BandCandidate{}, false
	}

	name := nameFromPath(u.Path)
	return domain.BandCandidate{
		ID:   matches[1],
		Name: name,
		URL:  u.String(),
	}, true
}

// parseCandidates extracts candidate links from the search page HTML.
func parseCandidates(html string, baseURL string) []domain.BandCandidate {
	hrefs := hrefRegexp.FindAllStringSubmatch(html, -1)
	if len(hrefs) == 0 {
		return nil
	}

	byID := collectCandidates(hrefs, baseURL)

	result := make([]domain.BandCandidate, 0, len(byID))
	for _, candidate := range byID {
		result = append(result, candidate)
	}

	sort.Slice(result, func(i int, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})

	return result
}

var hrefRegexp = regexp.MustCompile(`href="([^"]+)"`)

type ajaxSearchResponse struct {
	Error  string     `json:"error"`
	AAData [][]string `json:"aaData"`
}

// parseAjaxCandidates extracts candidates from Metal Archives AJAX JSON payload.
func parseAjaxCandidates(raw []byte, baseURL string) ([]domain.BandCandidate, error) {
	var payload ajaxSearchResponse
	err := json.Unmarshal(raw, &payload)
	if err != nil {
		return nil, fmt.Errorf("decode ajax search response: %w", err)
	}

	if strings.TrimSpace(payload.Error) != "" {
		return nil, fmt.Errorf("ajax search error: %s", strings.TrimSpace(payload.Error))
	}

	byID := make(map[string]domain.BandCandidate)
	for _, row := range payload.AAData {
		for _, candidate := range candidatesFromRow(row, baseURL) {
			byID[candidate.ID] = candidate
		}
	}

	return sortCandidates(byID), nil
}

// candidatesFromRow parses all band links embedded in one AJAX row.
func candidatesFromRow(row []string, baseURL string) []domain.BandCandidate {
	if len(row) == 0 {
		return nil
	}

	matches := hrefRegexp.FindAllStringSubmatch(row[0], -1)
	if len(matches) == 0 {
		return nil
	}

	candidates := make([]domain.BandCandidate, 0, len(matches))
	for _, match := range matches {
		candidate, ok := candidateFromMatch(match, baseURL)
		if !ok {
			continue
		}

		candidate.Genre = ajaxColumnValue(row, 1)
		candidate.Country = ajaxColumnValue(row, 2)

		candidates = append(candidates, candidate)
	}

	return candidates
}

// ajaxColumnValue returns a trimmed value from a row column if it exists.
func ajaxColumnValue(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}

	return strings.TrimSpace(row[index])
}

// sortCandidates converts a map of unique candidates into deterministic order.
func sortCandidates(byID map[string]domain.BandCandidate) []domain.BandCandidate {
	result := make([]domain.BandCandidate, 0, len(byID))
	for _, candidate := range byID {
		result = append(result, candidate)
	}

	sort.Slice(result, func(i int, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})

	return result
}

// bandFromHref resolves a single href into a band candidate.
func bandFromHref(href string, baseURL string) (domain.BandCandidate, bool) {
	if href == "" {
		return domain.BandCandidate{}, false
	}

	resolved, err := resolveURL(href, baseURL)
	if err != nil {
		return domain.BandCandidate{}, false
	}

	return bandFromURL(resolved)
}

// collectCandidates scans href matches and deduplicates bands by ID.
func collectCandidates(hrefs [][]string, baseURL string) map[string]domain.BandCandidate {
	byID := make(map[string]domain.BandCandidate)
	for _, href := range hrefs {
		candidate, ok := candidateFromMatch(href, baseURL)
		if !ok {
			continue
		}

		byID[candidate.ID] = candidate
	}

	return byID
}

// candidateFromMatch resolves a regexp href match into a candidate band.
func candidateFromMatch(match []string, baseURL string) (domain.BandCandidate, bool) {
	if len(match) != 2 {
		return domain.BandCandidate{}, false
	}

	return bandFromHref(match[1], baseURL)
}

// resolveURL turns relative links into absolute links.
func resolveURL(raw string, baseURL string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}

	if u.IsAbs() {
		return u, nil
	}

	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}

	return base.ResolveReference(u), nil
}

// nameFromPath infers the band name from a canonical /bands/<name>/<id> path.
func nameFromPath(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 3 {
		return ""
	}

	rawName := strings.ReplaceAll(parts[1], "_", " ")
	unescaped, err := url.PathUnescape(rawName)
	if err != nil {
		return rawName
	}

	return unescaped
}

// parseDiscographyRows extracts release rows from a discography HTML table.
func parseDiscographyRows(raw string) []domain.LatestRelease {
	matches := discographyRowRegexp.FindAllStringSubmatch(raw, -1)
	if len(matches) == 0 {
		return nil
	}

	releases := make([]domain.LatestRelease, 0, len(matches))
	for _, match := range matches {
		release, ok := releaseFromRowMatch(match)
		if !ok {
			continue
		}

		releases = append(releases, release)
	}

	return releases
}

// releaseFromRowMatch converts a discography row regexp match into a release.
func releaseFromRowMatch(match []string) (domain.LatestRelease, bool) {
	if len(match) < 4 {
		return domain.LatestRelease{}, false
	}

	release := domain.LatestRelease{
		AlbumName: cleanHTMLText(match[1]),
		Type:      cleanHTMLText(match[2]),
		Year:      cleanHTMLText(match[3]),
	}

	if release.AlbumName == "" {
		return domain.LatestRelease{}, false
	}

	return release, true
}

// newestRelease returns the release with the most recent year.
func newestRelease(releases []domain.LatestRelease) domain.LatestRelease {
	best := releases[0]
	bestYear := parseReleaseYear(best.Year)

	for _, release := range releases[1:] {
		year := parseReleaseYear(release.Year)
		if year >= bestYear {
			best = release
			bestYear = year
		}
	}

	return best
}

// parseReleaseYear converts a year string to an integer for ordering.
func parseReleaseYear(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return -1
	}

	var value int
	_, err := fmt.Sscanf(trimmed, "%d", &value)
	if err != nil {
		return -1
	}

	return value
}

// cleanHTMLText strips tags, unescapes entities, and trims whitespace.
func cleanHTMLText(raw string) string {
	withoutTags := htmlTagRegexp.ReplaceAllString(raw, "")
	unescaped := html.UnescapeString(withoutTags)
	normalizedSpaces := strings.ReplaceAll(unescaped, "\u00a0", " ")
	normalizedSpaces = whitespaceRegexp.ReplaceAllString(normalizedSpaces, " ")
	return strings.TrimSpace(normalizedSpaces)
}

// fetchDiscography requests and parses the complete discography list by band ID.
//
//nolint:gocyclo // Branches reflect request/response/parse error handling stages.
func (c *Client) fetchDiscography(
	ctx context.Context,
	bandID string,
) ([]domain.LatestRelease, error) {
	discographyURL, err := c.newDiscographyURL(bandID)
	if err != nil {
		return nil, err
	}

	req, err := c.newDiscographyRequest(ctx, discographyURL)
	if err != nil {
		return nil, err
	}

	//nolint:bodyclose // Response body is always closed by deferred closeBody in this function.
	resp, err := c.executeRequest(req)
	if err != nil {
		return nil, err
	}
	defer closeBody(resp.Body)

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("discography request failed: %s", resp.Status)
	}

	body, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, err
	}

	return parseDiscographyRows(string(body)), nil
}

// resolveBandPageURL returns a safe absolute URL for one favorite band page.
func (c *Client) resolveBandPageURL(band domain.FavoriteBand) (string, error) {
	trimmedURL := strings.TrimSpace(band.URL)
	if trimmedURL != "" {
		parsed, err := url.Parse(trimmedURL)
		if err == nil && parsed.IsAbs() {
			return parsed.String(), nil
		}
	}

	trimmedID := strings.TrimSpace(band.ID)
	if trimmedID == "" {
		return "", fmt.Errorf("band ID is required")
	}

	bandURL := *c.baseURL
	bandURL.Path = fmt.Sprintf("/bands/_/%s", trimmedID)
	return bandURL.String(), nil
}

// parseBandMetadataField extracts one metadata value by label from the band page.
func parseBandMetadataField(raw string, label string) string {
	pattern := fmt.Sprintf(
		`(?is)<dt>\s*%s\s*</dt>\s*<dd[^>]*>(.*?)</dd>`,
		regexp.QuoteMeta(label),
	)

	compiled, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}

	match := compiled.FindStringSubmatch(raw)
	if len(match) != 2 {
		return ""
	}

	return cleanHTMLText(match[1])
}

// parseCurrentLineupRows extracts the current lineup rows from one band page.
//
//nolint:gocyclo // Parsing loop keeps validation and filtering close to extraction.
func parseCurrentLineupRows(raw string) []domain.LineupMember {
	sectionMatch := currentLineupSectionRegexp.FindStringSubmatch(raw)
	if len(sectionMatch) != 2 {
		return nil
	}

	rowMatches := lineupRowRegexp.FindAllStringSubmatch(sectionMatch[1], -1)
	if len(rowMatches) == 0 {
		return nil
	}

	lineup := make([]domain.LineupMember, 0, len(rowMatches))
	for _, row := range rowMatches {
		if len(row) != 3 {
			continue
		}

		member := domain.LineupMember{
			Name:  cleanHTMLText(row[1]),
			Roles: cleanHTMLText(row[2]),
		}

		if member.Name == "" {
			continue
		}

		lineup = append(lineup, member)
	}

	return lineup
}
