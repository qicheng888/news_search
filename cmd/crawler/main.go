package main

import (
	"context"
	"log"
	"os"
	"time"

	"news_search/internal/application/crawl"
	elasticsearchstore "news_search/internal/infrastructure/elasticsearch"
	"news_search/internal/infrastructure/playwrightfetcher"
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

	seeds, err := config.LoadSeeds(cfg.Crawl.SeedsFile)
	if err != nil {
		log.Fatalf("load seeds: %v", err)
	}

	client, err := elasticsearchstore.NewClient(cfg.Elasticsearch.Addresses)
	if err != nil {
		log.Fatalf("new elasticsearch client: %v", err)
	}

	store := elasticsearchstore.NewStore(client, cfg.Elasticsearch.IndexName)
	fetcher, err := playwrightfetcher.New(time.Duration(cfg.Crawl.RequestTimeoutSeconds)*time.Second, cfg.Crawl.UserAgent)
	if err != nil {
		log.Fatalf("new playwright fetcher: %v", err)
	}
	defer fetcher.Close()

	service := crawl.NewService(store, fetcher, crawl.Options{
		MaxPagesPerRun: cfg.Crawl.MaxPagesPerRun,
		Concurrency:    cfg.Crawl.Concurrency,
		RecrawlAfter:   time.Duration(cfg.Crawl.RecrawlAfterSeconds) * time.Second,
		Scheduler: crawl.SchedulingPolicy{
			HostRecentWindow: time.Duration(cfg.Crawl.Scheduler.HostRecentWindowSeconds) * time.Second,
			HotHostThreshold: cfg.Crawl.Scheduler.HotHostThreshold,
			HotHostPenalty:   cfg.Crawl.Scheduler.HotHostPenalty,
			NewHostBonus:     cfg.Crawl.Scheduler.NewHostBonus,
			MaxHostInFlight:  cfg.Crawl.Scheduler.MaxHostInFlight,
		},
		AllowedHosts: cfg.Crawl.AllowedHosts,
	})

	result, err := service.Bootstrap(context.Background(), seeds)
	if err != nil {
		log.Fatalf("crawl bootstrap failed: %v", err)
	}

	log.Printf("crawl finished attempted=%d indexed=%d skipped=%d failed=%d", result.Attempted, result.Indexed, result.Skipped, result.Failed)
}
