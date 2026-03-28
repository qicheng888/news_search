package playwrightfetcher

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/playwright-community/playwright-go"

	"news_search/internal/domain/news"
)

const extractionScript = `(() => {
  const readMeta = (name, attr = 'name') => {
    const selector = 'meta[' + attr + '="' + name + '"]';
    const element = document.querySelector(selector);
    return element ? (element.getAttribute('content') || '') : '';
  };

  const body = document.body;
  const candidates = [
    'article',
    'main',
    '[role="main"]',
    '.article',
    '.article-body',
    '.story-body',
    '.post-content',
    '.entry-content',
    '.content',
    '#content'
  ];

  let root = null;
  for (const selector of candidates) {
    const element = document.querySelector(selector);
    if (element && element.innerText && element.innerText.trim().length > 180) {
      root = element;
      break;
    }
  }
  if (!root) {
    root = body;
  }

  const links = Array.from(document.querySelectorAll('a[href]'))
    .map((anchor) => {
      try {
        return new URL(anchor.getAttribute('href'), location.href).href;
      } catch (error) {
        return '';
      }
    })
    .filter((href) => href.startsWith('http'));

  const publishedAt =
    readMeta('article:published_time', 'property') ||
    readMeta('og:published_time', 'property') ||
    (document.querySelector('time[datetime]') ? document.querySelector('time[datetime]').getAttribute('datetime') : '') ||
    '';

  return {
    url: location.href,
    title: readMeta('og:title', 'property') || document.title || '',
    siteName: readMeta('og:site_name', 'property') || readMeta('application-name') || location.hostname,
    content: (root.innerText || body.innerText || '').trim(),
    lang: document.documentElement.lang || '',
    publishedAt,
    links: Array.from(new Set(links)).slice(0, 500)
  };
})()`

type Fetcher struct {
	pw        *playwright.Playwright
	browser   playwright.Browser
	timeout   time.Duration
	userAgent string
}

type extractedPayload struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	SiteName    string   `json:"siteName"`
	Content     string   `json:"content"`
	Lang        string   `json:"lang"`
	PublishedAt string   `json:"publishedAt"`
	Links       []string `json:"links"`
}

func New(timeout time.Duration, userAgent string) (*Fetcher, error) {
	pw, err := playwright.Run()
	if err != nil {
		return nil, fmt.Errorf("start playwright: %w", err)
	}

	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
	})
	if err != nil {
		_ = pw.Stop()
		return nil, fmt.Errorf("launch chromium: %w", err)
	}

	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "NewsSearchBot/0.1"
	}

	return &Fetcher{
		pw:        pw,
		browser:   browser,
		timeout:   timeout,
		userAgent: userAgent,
	}, nil
}

func (f *Fetcher) Close() error {
	var firstErr error
	if f.browser != nil {
		if err := f.browser.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if f.pw != nil {
		if err := f.pw.Stop(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (f *Fetcher) Fetch(ctx context.Context, rawURL string) (news.ExtractedPage, error) {
	normalizedURL, err := news.NormalizeURL(rawURL)
	if err != nil {
		return news.ExtractedPage{}, err
	}

	browserContext, err := f.browser.NewContext(playwright.BrowserNewContextOptions{
		UserAgent: playwright.String(f.userAgent),
		Locale:    playwright.String("zh-CN"),
	})
	if err != nil {
		return news.ExtractedPage{}, fmt.Errorf("new browser context: %w", err)
	}
	defer browserContext.Close()

	page, err := browserContext.NewPage()
	if err != nil {
		return news.ExtractedPage{}, fmt.Errorf("new page: %w", err)
	}
	defer page.Close()

	page.SetDefaultNavigationTimeout(float64(f.timeout.Milliseconds()))
	page.SetDefaultTimeout(float64(f.timeout.Milliseconds()))

	if _, err := page.Goto(normalizedURL, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(float64(f.timeout.Milliseconds())),
	}); err != nil {
		return news.ExtractedPage{}, fmt.Errorf("goto %s: %w", normalizedURL, err)
	}

	select {
	case <-ctx.Done():
		return news.ExtractedPage{}, ctx.Err()
	case <-time.After(800 * time.Millisecond):
	}

	rawPayload, err := page.Evaluate(extractionScript)
	if err != nil {
		return news.ExtractedPage{}, fmt.Errorf("evaluate extraction script: %w", err)
	}

	payload, err := decodePayload(rawPayload)
	if err != nil {
		return news.ExtractedPage{}, err
	}

	var publishedAt *time.Time
	if value := parseTime(payload.PublishedAt); value != nil {
		publishedAt = value
	}

	return news.ExtractedPage{
		URL:         payload.URL,
		Title:       payload.Title,
		SiteName:    payload.SiteName,
		Content:     payload.Content,
		Lang:        payload.Lang,
		PublishedAt: publishedAt,
		Links:       payload.Links,
	}, nil
}

func decodePayload(raw any) (extractedPayload, error) {
	data, err := json.Marshal(raw)
	if err != nil {
		return extractedPayload{}, fmt.Errorf("marshal playwright payload: %w", err)
	}

	var payload extractedPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return extractedPayload{}, fmt.Errorf("unmarshal playwright payload: %w", err)
	}
	return payload, nil
}

func parseTime(value string) *time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}

	layouts := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02 15:04:05",
		"2006-01-02",
		time.RFC1123Z,
		time.RFC1123,
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			candidate := parsed.UTC()
			return &candidate
		}
	}
	return nil
}
