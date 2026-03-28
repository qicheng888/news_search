package crawl

import (
	"context"
	"sync"
	"testing"
	"time"

	"news_search/internal/domain/news"
)

type testFetcher struct {
	mu            sync.Mutex
	current       int
	maxConcurrent int
	delay         time.Duration
	fetchedURLs   []string
}

func (f *testFetcher) Fetch(_ context.Context, rawURL string) (news.ExtractedPage, error) {
	f.mu.Lock()
	f.current++
	if f.current > f.maxConcurrent {
		f.maxConcurrent = f.current
	}
	f.fetchedURLs = append(f.fetchedURLs, rawURL)
	f.mu.Unlock()

	time.Sleep(f.delay)

	f.mu.Lock()
	f.current--
	f.mu.Unlock()

	return news.ExtractedPage{
		URL:      rawURL,
		Title:    "title",
		SiteName: "site",
		Content:  "content",
	}, nil
}

type testRepository struct {
	states map[string]URLState
	mu     sync.Mutex
}

func (r *testRepository) EnsureIndex(context.Context) error {
	return nil
}

func (r *testRepository) LookupByURL(_ context.Context, url string) (URLState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.states[url], nil
}

func (r *testRepository) Upsert(_ context.Context, document news.Document) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	state := r.states[document.URL]
	state.Exists = true
	state.CrawledAt = &document.CrawledAt
	state.OutLinks = append([]string(nil), document.OutLinks...)
	r.states[document.URL] = state
	return nil
}

func TestBootstrapUsesConfiguredConcurrency(t *testing.T) {
	repository := &testRepository{states: map[string]URLState{}}
	fetcher := &testFetcher{delay: 40 * time.Millisecond}
	service := NewService(repository, fetcher, Options{
		MaxPagesPerRun: 5,
		Concurrency:    3,
	})

	seeds := []string{
		"https://alpha.test/1",
		"https://bravo.test/2",
		"https://charlie.test/3",
		"https://delta.test/4",
		"https://echo.test/5",
	}

	result, err := service.Bootstrap(context.Background(), seeds)
	if err != nil {
		t.Fatalf("Bootstrap returned error: %v", err)
	}

	if result.Attempted != 5 || result.Indexed != 5 {
		t.Fatalf("unexpected result: %+v", result)
	}

	if fetcher.maxConcurrent < 2 {
		t.Fatalf("expected concurrent fetches, got max=%d", fetcher.maxConcurrent)
	}
	if fetcher.maxConcurrent > 3 {
		t.Fatalf("expected max concurrency <= 3, got %d", fetcher.maxConcurrent)
	}
}

func TestBootstrapExpandsFreshCachedLinksWithoutRefetch(t *testing.T) {
	now := time.Now().UTC()
	root := "https://source.test/root"
	child := "https://source.test/child"

	repository := &testRepository{
		states: map[string]URLState{
			root: {
				Exists:    true,
				CrawledAt: &now,
				OutLinks:  []string{child},
			},
		},
	}
	fetcher := &testFetcher{}
	service := NewService(repository, fetcher, Options{
		MaxPagesPerRun: 10,
		Concurrency:    2,
		RecrawlAfter:   time.Hour,
	})

	result, err := service.Bootstrap(context.Background(), []string{root})
	if err != nil {
		t.Fatalf("Bootstrap returned error: %v", err)
	}

	if result.Attempted != 2 || result.Skipped != 1 || result.Indexed != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}

	if len(fetcher.fetchedURLs) != 1 || fetcher.fetchedURLs[0] != child {
		t.Fatalf("expected only child to be fetched, got %+v", fetcher.fetchedURLs)
	}
}

func TestBootstrapRecrawlsStaleDocument(t *testing.T) {
	staleAt := time.Now().Add(-2 * time.Hour).UTC()
	root := "https://stale.test/root"

	repository := &testRepository{
		states: map[string]URLState{
			root: {
				Exists:    true,
				CrawledAt: &staleAt,
			},
		},
	}
	fetcher := &testFetcher{}
	service := NewService(repository, fetcher, Options{
		MaxPagesPerRun: 10,
		Concurrency:    1,
		RecrawlAfter:   time.Hour,
	})

	result, err := service.Bootstrap(context.Background(), []string{root})
	if err != nil {
		t.Fatalf("Bootstrap returned error: %v", err)
	}

	if result.Attempted != 1 || result.Indexed != 1 || result.Skipped != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}

	if len(fetcher.fetchedURLs) != 1 || fetcher.fetchedURLs[0] != root {
		t.Fatalf("expected stale root to be refetched, got %+v", fetcher.fetchedURLs)
	}
}
