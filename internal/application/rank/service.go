package rank

import (
	"context"

	"news_search/internal/domain/ranking"
)

type GraphRepository interface {
	EnsureIndex(ctx context.Context) error
	LoadLinkGraph(ctx context.Context, pageSize int) ([]ranking.Node, error)
	SavePageRanks(ctx context.Context, scores map[string]float64) error
}

type Result struct {
	Nodes   int `json:"nodes"`
	Updated int `json:"updated"`
}

type Service struct {
	repository GraphRepository
	damping    float64
	iterations int
	pageSize   int
}

func NewService(repository GraphRepository, damping float64, iterations, pageSize int) *Service {
	if damping <= 0 || damping >= 1 {
		damping = 0.85
	}
	if iterations <= 0 {
		iterations = 20
	}
	if pageSize <= 0 {
		pageSize = 500
	}
	return &Service{
		repository: repository,
		damping:    damping,
		iterations: iterations,
		pageSize:   pageSize,
	}
}

func (s *Service) Recalculate(ctx context.Context) (Result, error) {
	result := Result{}
	if err := s.repository.EnsureIndex(ctx); err != nil {
		return result, err
	}

	nodes, err := s.repository.LoadLinkGraph(ctx, s.pageSize)
	if err != nil {
		return result, err
	}
	result.Nodes = len(nodes)
	if len(nodes) == 0 {
		return result, nil
	}

	scores := ranking.Calculate(nodes, s.damping, s.iterations)
	if err := s.repository.SavePageRanks(ctx, scores); err != nil {
		return result, err
	}
	result.Updated = len(scores)
	return result, nil
}
