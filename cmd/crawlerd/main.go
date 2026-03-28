package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"news_search/internal/application/crawl"
	"news_search/internal/infrastructure/crawltrace"
	elasticsearchstore "news_search/internal/infrastructure/elasticsearch"
	"news_search/internal/infrastructure/playwrightfetcher"
	"news_search/internal/infrastructure/rotatinglog"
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

	logger, closeLogger, err := buildCrawlerLogger()
	if err != nil {
		log.Fatalf("build crawler logger: %v", err)
	}
	defer closeLogger()

	client, err := elasticsearchstore.NewClient(cfg.Elasticsearch.Addresses)
	if err != nil {
		logger.Fatalf("new elasticsearch client: %v", err)
	}

	store := elasticsearchstore.NewStore(client, cfg.Elasticsearch.IndexName)
	fetcher, err := playwrightfetcher.New(time.Duration(cfg.Crawl.RequestTimeoutSeconds)*time.Second, cfg.Crawl.UserAgent)
	if err != nil {
		logger.Fatalf("new playwright fetcher: %v", err)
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
		Trace:        crawltrace.New(logger),
	})

	runner := workerhttp.New(
		"crawlerd",
		cfg.HTTP.Addr,
		time.Duration(cfg.Crawl.IntervalSeconds)*time.Second,
		func(ctx context.Context) (any, error) {
			seeds, err := config.LoadSeeds(cfg.Crawl.SeedsFile)
			if err != nil {
				return nil, err
			}
			return service.Bootstrap(ctx, seeds)
		},
		logger,
	)

	logger.Printf("crawlerd listening on %s", cfg.HTTP.Addr)
	if err := runner.Run(context.Background()); err != nil {
		logger.Fatalf("crawlerd exited: %v", err)
	}
}

func buildCrawlerLogger() (*log.Logger, func(), error) {
	logPath := os.Getenv("NEWS_SEARCH_CRAWLERD_LOG_PATH")
	if logPath == "" {
		logPath = filepath.Join(".runtime", "logs", "crawlerd.log")
	}

	maxMB := 20
	if value := os.Getenv("NEWS_SEARCH_CRAWLERD_LOG_MAX_MB"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			maxMB = parsed
		}
	}

	maxBackups := 7
	if value := os.Getenv("NEWS_SEARCH_CRAWLERD_LOG_MAX_BACKUPS"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			maxBackups = parsed
		}
	}

	writer, err := rotatinglog.New(logPath, int64(maxMB)*1024*1024, maxBackups)
	if err != nil {
		return nil, nil, err
	}

	logger := log.New(writer, "", log.LstdFlags|log.Lmicroseconds|log.LUTC)
	return logger, func() {
		_ = writer.Close()
	}, nil
}
