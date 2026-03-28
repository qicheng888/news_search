package crawl

import (
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"news_search/internal/domain/news"
)

type SchedulingPolicy struct {
	HostRecentWindow time.Duration
	HotHostThreshold int
	HotHostPenalty   float64
	NewHostBonus     float64
	MaxHostInFlight  int
}

type frontierScheduler struct {
	policy    SchedulingPolicy
	scheduled map[string]struct{}
	hosts     map[string]*hostQueue
	pending   int
	sequence  int64
}

type hostQueue struct {
	host          string
	pending       []scheduledURL
	inFlight      int
	processCount  int
	fetchCount    int
	recentFetches []time.Time
}

type scheduledURL struct {
	url string
	seq int64
}

func newFrontierScheduler(policy SchedulingPolicy) *frontierScheduler {
	return &frontierScheduler{
		policy:    normalizeSchedulingPolicy(policy),
		scheduled: make(map[string]struct{}),
		hosts:     make(map[string]*hostQueue),
	}
}

func (s *frontierScheduler) Enqueue(rawURL string, allowedHosts map[string]struct{}) bool {
	normalized, err := news.NormalizeURL(rawURL)
	if err != nil {
		return false
	}
	if !isAllowedHost(normalized, allowedHosts) {
		return false
	}
	if _, ok := s.scheduled[normalized]; ok {
		return false
	}

	host := hostFromURL(normalized)
	queue := s.hosts[host]
	if queue == nil {
		queue = &hostQueue{host: host}
		s.hosts[host] = queue
	}

	s.sequence++
	queue.pending = append(queue.pending, scheduledURL{
		url: normalized,
		seq: s.sequence,
	})
	s.scheduled[normalized] = struct{}{}
	s.pending++
	return true
}

func (s *frontierScheduler) Next(now time.Time) (string, bool) {
	queue := s.pickHost(now)
	if queue == nil {
		return "", false
	}

	item := queue.pending[0]
	queue.pending = queue.pending[1:]
	queue.inFlight++
	s.pending--
	return item.url, true
}

func (s *frontierScheduler) Complete(url string, fetched bool, finishedAt time.Time) {
	host := hostFromURL(url)
	queue := s.hosts[host]
	if queue == nil {
		return
	}

	if queue.inFlight > 0 {
		queue.inFlight--
	}
	queue.processCount++
	if !fetched {
		return
	}

	queue.fetchCount++
	queue.recentFetches = append(queue.recentFetches, finishedAt.UTC())
	queue.pruneRecent(finishedAt.UTC(), s.policy.HostRecentWindow)
}

func (s *frontierScheduler) Pending() int {
	return s.pending
}

func (s *frontierScheduler) ScheduledCount() int {
	return len(s.scheduled)
}

func (s *frontierScheduler) pickHost(now time.Time) *hostQueue {
	var best *hostQueue
	bestScore := 0.0
	bestRecentCount := 0
	bestSeq := int64(0)

	for _, queue := range s.hosts {
		if len(queue.pending) == 0 {
			continue
		}
		if queue.inFlight >= s.policy.MaxHostInFlight {
			continue
		}

		recentCount := queue.recentFetchCount(now.UTC(), s.policy.HostRecentWindow)
		score := queue.priority(recentCount, s.policy)
		seq := queue.pending[0].seq

		if best == nil ||
			score > bestScore ||
			(score == bestScore && recentCount < bestRecentCount) ||
			(score == bestScore && recentCount == bestRecentCount && queue.inFlight < best.inFlight) ||
			(score == bestScore && recentCount == bestRecentCount && queue.inFlight == best.inFlight && seq < bestSeq) {
			best = queue
			bestScore = score
			bestRecentCount = recentCount
			bestSeq = seq
		}
	}

	return best
}

func (q *hostQueue) priority(recentCount int, policy SchedulingPolicy) float64 {
	score := 0.0
	if q.processCount == 0 {
		score += policy.NewHostBonus
	}
	if recentCount > policy.HotHostThreshold {
		score -= float64(recentCount-policy.HotHostThreshold) * policy.HotHostPenalty
	}
	return score
}

func (q *hostQueue) recentFetchCount(now time.Time, window time.Duration) int {
	q.pruneRecent(now, window)
	return len(q.recentFetches)
}

func (q *hostQueue) pruneRecent(now time.Time, window time.Duration) {
	if window <= 0 || len(q.recentFetches) == 0 {
		return
	}

	cutoff := now.Add(-window)
	index := 0
	for index < len(q.recentFetches) && q.recentFetches[index].Before(cutoff) {
		index++
	}
	if index > 0 {
		q.recentFetches = append([]time.Time(nil), q.recentFetches[index:]...)
	}
}

func normalizeSchedulingPolicy(policy SchedulingPolicy) SchedulingPolicy {
	if policy.HostRecentWindow <= 0 {
		policy.HostRecentWindow = 10 * time.Minute
	}
	if policy.HotHostThreshold <= 0 {
		policy.HotHostThreshold = 5
	}
	if policy.HotHostPenalty <= 0 {
		policy.HotHostPenalty = 2
	}
	if policy.NewHostBonus <= 0 {
		policy.NewHostBonus = 5
	}
	if policy.MaxHostInFlight <= 0 {
		policy.MaxHostInFlight = 1
	}
	return policy
}

func hostFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(rawURL))
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return strings.ToLower(strings.TrimSpace(rawURL))
	}
	site, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err == nil && site != "" {
		return site
	}
	return host
}
