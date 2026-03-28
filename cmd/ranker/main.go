package main

import (
	"context"
	"log"
	"os"

	"news_search/internal/application/rank"
	elasticsearchstore "news_search/internal/infrastructure/elasticsearch"
	"news_search/internal/shared/config"
)

func main() {
	cfgPath := os.Getenv("APP_CONFIG")
	if cfgPath == "" {
		cfgPath = "./configs/app.yaml"
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	client, err := elasticsearchstore.NewClient(cfg.Elasticsearch.Addresses)
	if err != nil {
		log.Fatalf("new elasticsearch client: %v", err)
	}

	store := elasticsearchstore.NewStore(client, cfg.Elasticsearch.IndexName)
	service := rank.NewService(store, cfg.Rank.DampingFactor, cfg.Rank.Iterations, cfg.Rank.GraphPageSize)

	result, err := service.Recalculate(context.Background())
	if err != nil {
		log.Fatalf("recalculate pagerank failed: %v", err)
	}

	log.Printf("pagerank finished nodes=%d updated=%d", result.Nodes, result.Updated)
}
