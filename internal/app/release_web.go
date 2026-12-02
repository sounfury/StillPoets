package app

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

const (
	GitHubRepoURL = "https://github.com/sounfury/StillPoets"
)

var (
	reExpandedAssetHref = regexp.MustCompile(`href="([^"]+/releases/download/[^"]+)"`)
	reHTMLTag           = regexp.MustCompile(`<[^>]+>`)
	reMultiBlankLines   = regexp.MustCompile(`\n{3,}`)
)

type atomFeed struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	ID      string     `xml:"id"`
	Title   string     `xml:"title"`
	Updated string     `xml:"updated"`
	Links   []atomLink `xml:"link"`
	Content string     `xml:"content"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

func (rc *ReleaseChecker) webBase() string {
	if rc != nil && strings.TrimSpace(rc.WebBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(rc.WebBaseURL), "/")
	}
	if rc.apiBase() == GitHubAPIBaseURL {
		return GitHubRepoURL
	}
	return ""
}

func isRateLimitStatus(status int) bool {
	return status == http.StatusForbidden || status == http.StatusTooManyRequests
}

// fetchLatestReleaseViaWeb 通过 GitHub 公开页面通道获取最新版本与下载资产，规避 api.github.com 60 次/小时 IP 限流。
func (rc *ReleaseChecker) fetchLatestReleaseViaWeb(ctx context.Context) (*ReleaseInfo, error) {
	base := rc.webBase()
	if base == "" {
		return nil, errors.New("未配置公开页面降级地址")
	}
	tag, htmlURL, err := rc.resolveLatestTagViaWeb(ctx, base)
	if err != nil {
		return nil, err
	}
	info := &ReleaseInfo{
		TagName: tag,
		Name:    tag,
		HTMLURL: htmlURL,
	}
	if assets, assetErr := rc.fetchExpandedAssetsViaWeb(ctx, base, tag); assetErr == nil && len(assets) > 0 {
		info.Assets = assets
	}
	if entries, atomErr := rc.fetchReleasesViaAtom(ctx, 5); atomErr == nil {
		mergeAtomMetadata(info, entries)
	}
	return info, nil
}

func mergeAtomMetadata(info *ReleaseInfo, entries []ReleaseInfo) {
	for _, item := range entries {
		if !strings.EqualFold(strings.TrimSpace(item.TagName), strings.TrimSpace(info.TagName)) {
			continue
		}
		if strings.TrimSpace(item.Name) != "" {
			info.Name = item.Name
		}
		if !item.PublishedAt.IsZero() {
			info.PublishedAt = item.PublishedAt
		}
		if strings.TrimSpace(item.Body) != "" {
			info.Body = item.Body
		}
		if strings.TrimSpace(item.HTMLURL) != "" {
			info.HTMLURL = item.HTMLURL
		}
		return
	}
}

func (rc *ReleaseChecker) resolveLatestTagViaWeb(ctx context.Context, base string) (string, string, error) {
	endpoint := base + "/releases/latest"
	client := rc.noRedirectClient()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", rc.userAgent())
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("公开页面请求失败：%w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusNotFound {
		return "", "", errNoReleasesFound
	}
	targetURL := resp.Request.URL
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := strings.TrimSpace(resp.Header.Get("Location"))
		if loc == "" {
			return "", "", fmt.Errorf("公开页面重定向缺少 Location (HTTP %d)", resp.StatusCode)
		}
		parsed, parseErr := resp.Request.URL.Parse(loc)
		if parseErr != nil {
			return "", "", fmt.Errorf("解析重定向地址失败：%w", parseErr)
		}
		targetURL = parsed
	} else if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("公开页面返回 HTTP %d", resp.StatusCode)
	}

	tag, ok := extractTagFromReleasePath(targetURL.Path)
	if !ok {
		if strings.HasSuffix(strings.TrimRight(targetURL.Path, "/"), "/releases") {
			return "", "", errNoReleasesFound
		}
		return "", "", fmt.Errorf("无法从公开页面解析最新版本号：%s", targetURL.Path)
	}
	return tag, targetURL.String(), nil
}

func (rc *ReleaseChecker) noRedirectClient() *http.Client {
	base := rc.HTTPClient
	if base == nil {
		base = &http.Client{Timeout: 12 * time.Second}
	}
	cp := *base
	cp.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &cp
}

func extractTagFromReleasePath(rawPath string) (string, bool) {
	const marker = "/releases/tag/"
	idx := strings.Index(rawPath, marker)
	if idx < 0 {
		return "", false
	}
	rest := strings.Trim(rawPath[idx+len(marker):], "/")
	if rest == "" {
		return "", false
	}
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		rest = rest[:slash]
	}
	if decoded, err := url.PathUnescape(rest); err == nil && strings.TrimSpace(decoded) != "" {
		return strings.TrimSpace(decoded), true
	}
	return strings.TrimSpace(rest), true
}

func (rc *ReleaseChecker) fetchExpandedAssetsViaWeb(ctx context.Context, base, tag string) ([]ReleaseAsset, error) {
	endpoint := base + "/releases/expanded_assets/" + url.PathEscape(tag)
	body, status, err := rc.doRawGET(ctx, endpoint, "text/html,application/xhtml+xml")
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("公开资产页返回 HTTP %d", status)
	}
	return parseExpandedAssetsHTML(base, string(body)), nil
}

func parseExpandedAssetsHTML(base, doc string) []ReleaseAsset {
	baseURL, err := url.Parse(base + "/")
	if err != nil {
		return nil
	}
	matches := reExpandedAssetHref.FindAllStringSubmatch(doc, -1)
	seen := make(map[string]bool, len(matches))
	assets := make([]ReleaseAsset, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		href := html.UnescapeString(strings.TrimSpace(m[1]))
		resolved, parseErr := baseURL.Parse(href)
		if parseErr != nil {
			continue
		}
		dl := resolved.String()
		if seen[dl] {
			continue
		}
		seen[dl] = true
		name := path.Base(resolved.Path)
		if unescaped, decErr := url.PathUnescape(name); decErr == nil && unescaped != "" {
			name = unescaped
		}
		if name == "" || name == "." || name == "/" {
			continue
		}
		assets = append(assets, ReleaseAsset{
			Name:        name,
			DownloadURL: dl,
		})
	}
	return assets
}

// fetchReleasesViaAtom 通过公开 releases.atom 订阅源拉取最近发布记录，不消耗 REST API 配额。
func (rc *ReleaseChecker) fetchReleasesViaAtom(ctx context.Context, limit int) ([]ReleaseInfo, error) {
	base := rc.webBase()
	if base == "" {
		return nil, errors.New("未配置公开订阅降级地址")
	}
	if limit <= 0 || limit > 30 {
		limit = 10
	}
	endpoint := base + "/releases.atom"
	body, status, err := rc.doRawGET(ctx, endpoint, "application/atom+xml,application/xml,text/xml")
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, errNoReleasesFound
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("公开订阅源返回 HTTP %d", status)
	}
	return parseReleasesAtom(body, base, limit)
}

func parseReleasesAtom(raw []byte, base string, limit int) ([]ReleaseInfo, error) {
	var feed atomFeed
	if err := xml.Unmarshal(raw, &feed); err != nil {
		return nil, fmt.Errorf("解析公开订阅源失败：%w", err)
	}
	out := make([]ReleaseInfo, 0, min(len(feed.Entries), limit))
	for _, e := range feed.Entries {
		if len(out) >= limit {
			break
		}
		info, ok := convertAtomEntry(e, base)
		if !ok {
			continue
		}
		out = append(out, info)
	}
	return out, nil
}

func convertAtomEntry(e atomEntry, base string) (ReleaseInfo, bool) {
	htmlURL := pickAtomAlternateLink(e.Links)
	tag := extractTagFromAtom(htmlURL, e.ID)
	if tag == "" {
		return ReleaseInfo{}, false
	}
	if htmlURL == "" {
		htmlURL = base + "/releases/tag/" + url.PathEscape(tag)
	}
	var pub time.Time
	if ts := strings.TrimSpace(e.Updated); ts != "" {
		if parsed, err := time.Parse(time.RFC3339, ts); err == nil {
			pub = parsed
		}
	}
	name := strings.TrimSpace(e.Title)
	if name == "" {
		name = tag
	}
	return ReleaseInfo{
		TagName:     tag,
		Name:        name,
		Body:        atomHTMLToMarkdown(e.Content),
		HTMLURL:     htmlURL,
		PublishedAt: pub,
	}, true
}

func pickAtomAlternateLink(links []atomLink) string {
	for _, l := range links {
		if strings.EqualFold(strings.TrimSpace(l.Rel), "alternate") && strings.TrimSpace(l.Href) != "" {
			return strings.TrimSpace(l.Href)
		}
	}
	for _, l := range links {
		if strings.TrimSpace(l.Href) != "" {
			return strings.TrimSpace(l.Href)
		}
	}
	return ""
}

func extractTagFromAtom(htmlURL, entryID string) string {
	if u, err := url.Parse(htmlURL); err == nil {
		if tag, ok := extractTagFromReleasePath(u.Path); ok {
			return tag
		}
	}
	if idx := strings.LastIndexByte(entryID, '/'); idx >= 0 && idx+1 < len(entryID) {
		return strings.TrimSpace(entryID[idx+1:])
	}
	return ""
}

var atomHTMLReplacer = strings.NewReplacer(
	"\r\n", "\n",
	"<h1>", "\n# ", "</h1>", "\n\n",
	"<h2>", "\n## ", "</h2>", "\n\n",
	"<h3>", "\n### ", "</h3>", "\n\n",
	"<h4>", "\n#### ", "</h4>", "\n\n",
	"<ul>", "\n", "</ul>", "\n",
	"<ol>", "\n", "</ol>", "\n",
	"<li>", "- ", "</li>", "\n",
	"<p>", "", "</p>", "\n\n",
	"<br>", "\n", "<br/>", "\n", "<br />", "\n",
	"<strong>", "**", "</strong>", "**",
	"<b>", "**", "</b>", "**",
	"<em>", "*", "</em>", "*",
	"<i>", "*", "</i>", "*",
	"<code>", "`", "</code>", "`",
)

// atomHTMLToMarkdown 将 GitHub releases.atom 中的简单 HTML 片段转换为可读 Markdown。
func atomHTMLToMarkdown(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = atomHTMLReplacer.Replace(s)
	s = reHTMLTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	cleaned := strings.Join(lines, "\n")
	cleaned = reMultiBlankLines.ReplaceAllString(cleaned, "\n\n")
	return strings.TrimSpace(cleaned)
}
