package main

import (
	"context"
	"log"
	"os"
	"time"

	"news_search/internal/application/rank"
	elasticsearchstore "news_search/internal/infrastructure/elasticsearch"
	"news_search/internal/interfaces/workerhttp"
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

	runner := workerhttp.New(
		"rankerd",
		cfg.HTTP.Addr,
		time.Duration(cfg.Rank.IntervalSeconds)*time.Second,
		func(ctx context.Context) (any, error) {
			return service.Recalculate(ctx)
		},
		log.Default(),
	)

	log.Printf("rankerd listening on %s", cfg.HTTP.Addr)
	if err := runner.Run(context.Background()); err != nil {
		log.Fatalf("rankerd exited: %v", err)
	}
}
