package crawl

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"news_search/internal/domain/news"
)

type Fetcher interface {
	Fetch(ctx context.Context, rawURL string) (news.ExtractedPage, error)
}

type DocumentRepository interface {
	EnsureIndex(ctx context.Context) error
	LookupByURL(ctx context.Context, normalizedURL string) (URLState, error)
	Upsert(ctx context.Context, document news.Document) error
}

type Options struct {
	MaxPagesPerRun int
	Concurrency    int
	RecrawlAfter   time.Duration
	Scheduler      SchedulingPolicy
	AllowedHosts   []string
	Trace          TraceSink
}

type URLState struct {
	Exists    bool
	CrawledAt *time.Time
	OutLinks  []string
}

type TraceSink interface {
	RunStart(seedCount int, concurrency, maxPages int)
	WorkerStart(workerID int, url string)
	WorkerSkip(workerID int, url, reason string, duration time.Duration)
	WorkerSuccess(workerID int, url string, discoveredLinks int, duration time.Duration)
	WorkerFailure(workerID int, url, stage string, err error, duration time.Duration)
	RunComplete(result Result)
}

type Result struct {
	Attempted int `json:"attempted"`
	Indexed   int `json:"indexed"`
	Skipped   int `json:"skipped"`
	Failed    int `json:"failed"`
}

type Service struct {
	repository DocumentRepository
	fetcher    Fetcher
	options    Options
}

func NewService(repository DocumentRepository, fetcher Fetcher, options Options) *Service {
	return &Service{
		repository: repository,
		fetcher:    fetcher,
		options:    options,
	}
}

func (s *Service) Bootstrap(ctx context.Context, seeds []string) (Result, error) {
	result := Result{}
	if err := s.repository.EnsureIndex(ctx); err != nil {
		return result, err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	allowedHosts := buildAllowedHosts(seeds, s.options.AllowedHosts)
	scheduler := newFrontierScheduler(s.options.Scheduler)
	for _, seed := range seeds {
		scheduler.Enqueue(seed, allowedHosts)
	}
	maxPages := s.options.MaxPagesPerRun
	if maxPages <= 0 {
		maxPages = scheduler.ScheduledCount()
		if maxPages == 0 {
			maxPages = 1
		}
	}

	concurrency := s.options.Concurrency
	if concurrency <= 0 {
		concurrency = 1
	}

	if s.options.Trace != nil {
		s.options.Trace.RunStart(scheduler.ScheduledCount(), concurrency, maxPages)
	}

	jobs := make(chan string)
	results := make(chan workerResult, concurrency)

	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		workerID := i + 1
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case current, ok := <-jobs:
					if !ok {
						return
					}

					outcome := s.processURL(ctx, id, current)
					select {
					case results <- outcome:
					case <-ctx.Done():
						return
					}
				}
			}
		}(workerID)
	}
	defer wg.Wait()
	defer close(jobs)

	pending := 0
	for {
		for pending < concurrency && result.Attempted < maxPages {
			current, ok := scheduler.Next(time.Now().UTC())
			if !ok {
				break
			}
			result.Attempted++
			pending++

			select {
			case jobs <- current:
			case <-ctx.Done():
				return result, ctx.Err()
			}
		}

		if pending == 0 {
			break
		}

		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case outcome := <-results:
			pending--
			if outcome.FatalErr != nil {
				cancel()
				return result, outcome.FatalErr
			}

			scheduler.Complete(outcome.URL, outcome.Fetched, time.Now().UTC())
			result.Indexed += outcome.Indexed
			result.Skipped += outcome.Skipped
			result.Failed += outcome.Failed

			for _, link := range outcome.DiscoveredLinks {
				if scheduler.ScheduledCount() >= maxPages {
					break
				}
				scheduler.Enqueue(link, allowedHosts)
			}
		}
	}

	if s.options.Trace != nil {
		s.options.Trace.RunComplete(result)
	}

	return result, nil
}

type workerResult struct {
	URL             string
	Fetched         bool
	Indexed         int
	Skipped         int
	Failed          int
	DiscoveredLinks []string
	FatalErr        error
}

func (s *Service) processURL(ctx context.Context, workerID int, current string) workerResult {
	startedAt := time.Now()
	if s.options.Trace != nil {
		s.options.Trace.WorkerStart(workerID, current)
	}

	state, err := s.repository.LookupByURL(ctx, current)
	if err != nil {
		s.traceFailure(workerID, current, "exists_check", err, startedAt)
		return workerResult{URL: current, FatalErr: err}
	}
	if state.Exists && !shouldRecrawl(state, startedAt, s.options.RecrawlAfter) {
		reason := "fresh_cached"
		if len(state.OutLinks) > 0 {
			reason = fmt.Sprintf("fresh_cached links=%d", len(state.OutLinks))
		}
		s.traceSkip(workerID, current, reason, startedAt)
		return workerResult{
			URL:             current,
			Skipped:         1,
			DiscoveredLinks: state.OutLinks,
		}
	}

	page, err := s.fetcher.Fetch(ctx, current)
	if err != nil {
		s.traceFailure(workerID, current, "fetch", err, startedAt)
		return workerResult{URL: current, Fetched: true, Failed: 1}
	}

	document, err := news.NewDocument(page, time.Now().UTC())
	if err != nil {
		s.traceFailure(workerID, current, "transform", err, startedAt)
		return workerResult{URL: current, Fetched: true, Failed: 1}
	}

	if err := s.repository.Upsert(ctx, document); err != nil {
		s.traceFailure(workerID, current, "index", err, startedAt)
		return workerResult{URL: current, Fetched: true, FatalErr: err}
	}

	if s.options.Trace != nil {
		s.options.Trace.WorkerSuccess(workerID, document.URL, len(document.OutLinks), time.Since(startedAt))
	}

	return workerResult{
		URL:             document.URL,
		Fetched:         true,
		Indexed:         1,
		DiscoveredLinks: document.OutLinks,
	}
}

func (s *Service) traceSkip(workerID int, url, reason string, startedAt time.Time) {
	if s.options.Trace == nil {
		return
	}
	s.options.Trace.WorkerSkip(workerID, url, reason, time.Since(startedAt))
}

func (s *Service) traceFailure(workerID int, url, stage string, err error, startedAt time.Time) {
	if s.options.Trace == nil {
		return
	}
	s.options.Trace.WorkerFailure(workerID, url, stage, err, time.Since(startedAt))
}

func shouldRecrawl(state URLState, now time.Time, recrawlAfter time.Duration) bool {
	if !state.Exists {
		return true
	}
	if state.CrawledAt == nil {
		return true
	}
	if recrawlAfter <= 0 {
		return true
	}
	return now.Sub(state.CrawledAt.UTC()) >= recrawlAfter
}

func buildAllowedHosts(seeds, configured []string) map[string]struct{} {
	targets := configured
	if len(targets) == 0 {
		targets = seeds
	}

	allowed := make(map[string]struct{}, len(targets))
	for _, candidate := range targets {
		if strings.TrimSpace(candidate) == "" {
			continue
		}

		if strings.Contains(candidate, "://") {
			parsed, err := url.Parse(candidate)
			if err != nil || parsed.Hostname() == "" {
				continue
			}
			allowed[strings.ToLower(parsed.Hostname())] = struct{}{}
			continue
		}

		allowed[strings.ToLower(strings.TrimSpace(candidate))] = struct{}{}
	}
	return allowed
}

func isAllowedHost(rawURL string, allowed map[string]struct{}) bool {
	if len(allowed) == 0 {
		return true
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}

	host := strings.ToLower(parsed.Hostname())
	for allowedHost := range allowed {
		if host == allowedHost || strings.HasSuffix(host, "."+allowedHost) {
			return true
		}
	}
	return false
}
