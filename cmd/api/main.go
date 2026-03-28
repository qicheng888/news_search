package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"

	appsearch "news_search/internal/application/search"
	elasticsearchstore "news_search/internal/infrastructure/elasticsearch"
	"news_search/internal/interfaces/httpapi"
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
	if err := store.EnsureIndex(context.Background()); err != nil {
		log.Fatalf("ensure index: %v", err)
	}

	searchService := appsearch.NewService(store, cfg.Search.DefaultSize)
	server := httpapi.NewServer(cfg.HTTP.Addr, searchService)

	log.Printf("api listening on %s", cfg.HTTP.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("listen and serve: %v", err)
	}
}
