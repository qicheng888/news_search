package news

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

type ExtractedPage struct {
	URL         string
	Title       string
	SiteName    string
	Content     string
	Lang        string
	PublishedAt *time.Time
	Links       []string
}

type Document struct {
	ID          string     `json:"id"`
	URL         string     `json:"url"`
	Host        string     `json:"host"`
	Title       string     `json:"title"`
	SiteName    string     `json:"site_name"`
	Summary     string     `json:"summary"`
	Content     string     `json:"content"`
	Lang        string     `json:"lang"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
	CrawledAt   time.Time  `json:"crawled_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	OutLinks    []string   `json:"out_links"`
	PageRank    float64    `json:"pagerank"`
	ContentHash string     `json:"content_hash"`
}

func NewDocument(page ExtractedPage, crawledAt time.Time) (Document, error) {
	normalizedURL, err := NormalizeURL(page.URL)
	if err != nil {
		return Document{}, fmt.Errorf("normalize page url: %w", err)
	}

	title := normalizeSpace(page.Title)
	content := normalizeSpace(page.Content)
	if title == "" || content == "" {
		return Document{}, fmt.Errorf("missing title or content for %s", normalizedURL)
	}

	parsedURL, err := url.Parse(normalizedURL)
	if err != nil {
		return Document{}, fmt.Errorf("parse normalized url: %w", err)
	}

	outLinks := normalizeLinks(normalizedURL, page.Links)

	return Document{
		ID:          DocumentID(normalizedURL),
		URL:         normalizedURL,
		Host:        parsedURL.Hostname(),
		Title:       title,
		SiteName:    normalizeSpace(page.SiteName),
		Summary:     summarize(content, 240),
		Content:     content,
		Lang:        normalizeSpace(page.Lang),
		PublishedAt: page.PublishedAt,
		CrawledAt:   crawledAt.UTC(),
		UpdatedAt:   crawledAt.UTC(),
		OutLinks:    outLinks,
		PageRank:    0,
		ContentHash: contentHash(content),
	}, nil
}

func NormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty url")
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse url: %w", err)
	}

	if parsed.Scheme == "" {
		parsed.Scheme = "https"
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("unsupported scheme: %s", parsed.Scheme)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("missing host")
	}

	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Fragment = ""
	parsed.Host = trimDefaultPort(parsed.Host, parsed.Scheme)

	if parsed.Path == "" {
		parsed.Path = "/"
	}
	if parsed.Path != "/" {
		parsed.Path = strings.TrimSuffix(parsed.Path, "/")
	}

	queryValues := parsed.Query()
	for key := range queryValues {
		lowerKey := strings.ToLower(key)
		if strings.HasPrefix(lowerKey, "utm_") || lowerKey == "spm" || lowerKey == "from" || lowerKey == "ref" {
			queryValues.Del(key)
		}
	}
	parsed.RawQuery = queryValues.Encode()

	return parsed.String(), nil
}

func DocumentID(rawURL string) string {
	normalized := strings.TrimSpace(rawURL)
	if value, err := NormalizeURL(rawURL); err == nil {
		normalized = value
	}
	hash := sha1.Sum([]byte(normalized))
	return hex.EncodeToString(hash[:])
}

func trimDefaultPort(host, scheme string) string {
	hostName, port, err := net.SplitHostPort(host)
	if err != nil {
		return host
	}
	if scheme == "http" && port == "80" {
		return hostName
	}
	if scheme == "https" && port == "443" {
		return hostName
	}
	return host
}

func normalizeLinks(pageURL string, links []string) []string {
	seen := make(map[string]struct{}, len(links))
	result := make([]string, 0, len(links))
	for _, link := range links {
		normalized, err := NormalizeURL(link)
		if err != nil || normalized == pageURL {
			continue
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		result = append(result, normalized)
	}
	return result
}

func summarize(input string, maxRunes int) string {
	input = normalizeSpace(input)
	if input == "" || maxRunes <= 0 {
		return ""
	}
	runes := []rune(input)
	if len(runes) <= maxRunes {
		return input
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "..."
}

func normalizeSpace(input string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(input)), " ")
}

func contentHash(content string) string {
	hash := sha1.Sum([]byte(content))
	return hex.EncodeToString(hash[:])
}
