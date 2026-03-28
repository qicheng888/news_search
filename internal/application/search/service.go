package search

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type Repository interface {
	Search(ctx context.Context, query Query) (ResultPage, error)
}

type Query struct {
	Text string
	Size int
	From int
}

type ResultItem struct {
	URL         string     `json:"url"`
	Title       string     `json:"title"`
	SiteName    string     `json:"site_name"`
	Summary     string     `json:"summary"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
	CrawledAt   time.Time  `json:"crawled_at"`
	PageRank    float64    `json:"pagerank"`
}

type ResultPage struct {
	Total  int64        `json:"total"`
	TookMs int          `json:"took_ms"`
	Items  []ResultItem `json:"items"`
}

type Service struct {
	repository  Repository
	defaultSize int
}

func NewService(repository Repository, defaultSize int) *Service {
	if defaultSize <= 0 {
		defaultSize = 10
	}
	return &Service{
		repository:  repository,
		defaultSize: defaultSize,
	}
}

func (s *Service) Search(ctx context.Context, query Query) (ResultPage, error) {
	query.Text = strings.TrimSpace(query.Text)
	if query.Size <= 0 {
		query.Size = s.defaultSize
	}
	if query.Size > 50 {
		query.Size = 50
	}
	if query.From < 0 {
		query.From = 0
	}
	if query.Text == "" && query.From > 0 {
		return ResultPage{}, fmt.Errorf("empty query cannot be paged")
	}
	return s.repository.Search(ctx, query)
}
