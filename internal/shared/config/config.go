package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	HTTP          HTTPConfig          `yaml:"http"`
	Elasticsearch ElasticsearchConfig `yaml:"elasticsearch"`
	Crawl         CrawlConfig         `yaml:"crawl"`
	Search        SearchConfig        `yaml:"search"`
	Rank          RankConfig          `yaml:"rank"`
}

type HTTPConfig struct {
	Addr string `yaml:"addr"`
}

type ElasticsearchConfig struct {
	Addresses []string `yaml:"addresses"`
	IndexName string   `yaml:"index_name"`
}

type CrawlConfig struct {
	SeedsFile             string               `yaml:"seeds_file"`
	UserAgent             string               `yaml:"user_agent"`
	RequestTimeoutSeconds int                  `yaml:"request_timeout_seconds"`
	Concurrency           int                  `yaml:"concurrency"`
	MaxPagesPerRun        int                  `yaml:"max_pages_per_run"`
	IntervalSeconds       int                  `yaml:"interval_seconds"`
	RecrawlAfterSeconds   int                  `yaml:"recrawl_after_seconds"`
	AllowedHosts          []string             `yaml:"allowed_hosts"`
	Scheduler             CrawlSchedulerConfig `yaml:"scheduler"`
}

type CrawlSchedulerConfig struct {
	HostRecentWindowSeconds int     `yaml:"host_recent_window_seconds"`
	HotHostThreshold        int     `yaml:"hot_host_threshold"`
	HotHostPenalty          float64 `yaml:"hot_host_penalty"`
	NewHostBonus            float64 `yaml:"new_host_bonus"`
	MaxHostInFlight         int     `yaml:"max_host_inflight"`
}

type SearchConfig struct {
	DefaultSize int `yaml:"default_size"`
}

type RankConfig struct {
	DampingFactor   float64 `yaml:"damping_factor"`
	Iterations      int     `yaml:"iterations"`
	GraphPageSize   int     `yaml:"graph_page_size"`
	IntervalSeconds int     `yaml:"interval_seconds"`
}

type seedsFile struct {
	URLs []string `yaml:"urls"`
}

func Load(path string) (Config, error) {
	cfg := defaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config %s: %w", path, err)
	}

	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("unmarshal config %s: %w", path, err)
	}

	cfg.applyEnvOverrides()
	cfg.normalize()
	return cfg, nil
}

func LoadSeeds(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read seeds %s: %w", path, err)
	}

	var payload seedsFile
	if err := yaml.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("unmarshal seeds %s: %w", path, err)
	}

	seen := make(map[string]struct{}, len(payload.URLs))
	urls := make([]string, 0, len(payload.URLs))
	for _, item := range payload.URLs {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		urls = append(urls, item)
	}

	return urls, nil
}

func defaultConfig() Config {
	return Config{
		HTTP: HTTPConfig{
			Addr: ":9941",
		},
		Elasticsearch: ElasticsearchConfig{
			Addresses: []string{"http://localhost:9200"},
			IndexName: "news_documents",
		},
		Crawl: CrawlConfig{
			SeedsFile:             "./configs/seeds.yaml",
			UserAgent:             "NewsSearchBot/0.1",
			RequestTimeoutSeconds: 20,
			Concurrency:           10,
			MaxPagesPerRun:        1000,
			IntervalSeconds:       300,
			RecrawlAfterSeconds:   86400,
			Scheduler: CrawlSchedulerConfig{
				HostRecentWindowSeconds: 600,
				HotHostThreshold:        5,
				HotHostPenalty:          2,
				NewHostBonus:            5,
				MaxHostInFlight:         1,
			},
		},
		Search: SearchConfig{
			DefaultSize: 10,
		},
		Rank: RankConfig{
			DampingFactor:   0.85,
			Iterations:      20,
			GraphPageSize:   500,
			IntervalSeconds: 600,
		},
	}
}

func (c *Config) applyEnvOverrides() {
	if value := strings.TrimSpace(os.Getenv("NEWS_SEARCH_HTTP_ADDR")); value != "" {
		c.HTTP.Addr = value
	}
	if value := strings.TrimSpace(os.Getenv("NEWS_SEARCH_ES_ADDRESSES")); value != "" {
		c.Elasticsearch.Addresses = splitCommaList(value)
	}
	if value := strings.TrimSpace(os.Getenv("NEWS_SEARCH_ES_INDEX_NAME")); value != "" {
		c.Elasticsearch.IndexName = value
	}
	if value := strings.TrimSpace(os.Getenv("NEWS_SEARCH_CRAWL_SEEDS_FILE")); value != "" {
		c.Crawl.SeedsFile = value
	}
	if value, ok := envInt("NEWS_SEARCH_CRAWL_MAX_PAGES_PER_RUN"); ok {
		c.Crawl.MaxPagesPerRun = value
	}
	if value, ok := envInt("NEWS_SEARCH_CRAWL_CONCURRENCY"); ok {
		c.Crawl.Concurrency = value
	}
	if value, ok := envInt("NEWS_SEARCH_CRAWL_INTERVAL_SECONDS"); ok {
		c.Crawl.IntervalSeconds = value
	}
	if value, ok := envInt("NEWS_SEARCH_CRAWL_RECRAWL_AFTER_SECONDS"); ok {
		c.Crawl.RecrawlAfterSeconds = value
	}
	if value := strings.TrimSpace(os.Getenv("NEWS_SEARCH_CRAWL_ALLOWED_HOSTS")); value != "" {
		c.Crawl.AllowedHosts = splitCommaList(value)
	}
	if value, ok := envInt("NEWS_SEARCH_CRAWL_SCHEDULER_HOST_RECENT_WINDOW_SECONDS"); ok {
		c.Crawl.Scheduler.HostRecentWindowSeconds = value
	}
	if value, ok := envInt("NEWS_SEARCH_CRAWL_SCHEDULER_HOT_HOST_THRESHOLD"); ok {
		c.Crawl.Scheduler.HotHostThreshold = value
	}
	if value, ok := envFloat("NEWS_SEARCH_CRAWL_SCHEDULER_HOT_HOST_PENALTY"); ok {
		c.Crawl.Scheduler.HotHostPenalty = value
	}
	if value, ok := envFloat("NEWS_SEARCH_CRAWL_SCHEDULER_NEW_HOST_BONUS"); ok {
		c.Crawl.Scheduler.NewHostBonus = value
	}
	if value, ok := envInt("NEWS_SEARCH_CRAWL_SCHEDULER_MAX_HOST_INFLIGHT"); ok {
		c.Crawl.Scheduler.MaxHostInFlight = value
	}
	if value, ok := envInt("NEWS_SEARCH_RANK_INTERVAL_SECONDS"); ok {
		c.Rank.IntervalSeconds = value
	}
}

func (c *Config) normalize() {
	if c.HTTP.Addr == "" {
		c.HTTP.Addr = ":9941"
	}
	if len(c.Elasticsearch.Addresses) == 0 {
		c.Elasticsearch.Addresses = []string{"http://localhost:9200"}
	}
	if c.Elasticsearch.IndexName == "" {
		c.Elasticsearch.IndexName = "news_documents"
	}
	if c.Crawl.SeedsFile == "" {
		c.Crawl.SeedsFile = "./configs/seeds.yaml"
	}
	if c.Crawl.UserAgent == "" {
		c.Crawl.UserAgent = "NewsSearchBot/0.1"
	}
	if c.Crawl.RequestTimeoutSeconds <= 0 {
		c.Crawl.RequestTimeoutSeconds = 20
	}
	if c.Crawl.Concurrency <= 0 {
		c.Crawl.Concurrency = 10
	}
	if c.Crawl.MaxPagesPerRun <= 0 {
		c.Crawl.MaxPagesPerRun = 1000
	}
	if c.Crawl.IntervalSeconds <= 0 {
		c.Crawl.IntervalSeconds = 300
	}
	if c.Crawl.RecrawlAfterSeconds <= 0 {
		c.Crawl.RecrawlAfterSeconds = 86400
	}
	if c.Crawl.Scheduler.HostRecentWindowSeconds <= 0 {
		c.Crawl.Scheduler.HostRecentWindowSeconds = 600
	}
	if c.Crawl.Scheduler.HotHostThreshold <= 0 {
		c.Crawl.Scheduler.HotHostThreshold = 5
	}
	if c.Crawl.Scheduler.HotHostPenalty <= 0 {
		c.Crawl.Scheduler.HotHostPenalty = 2
	}
	if c.Crawl.Scheduler.NewHostBonus <= 0 {
		c.Crawl.Scheduler.NewHostBonus = 5
	}
	if c.Crawl.Scheduler.MaxHostInFlight <= 0 {
		c.Crawl.Scheduler.MaxHostInFlight = 1
	}
	if c.Search.DefaultSize <= 0 {
		c.Search.DefaultSize = 10
	}
	if c.Rank.DampingFactor <= 0 || c.Rank.DampingFactor >= 1 {
		c.Rank.DampingFactor = 0.85
	}
	if c.Rank.Iterations <= 0 {
		c.Rank.Iterations = 20
	}
	if c.Rank.GraphPageSize <= 0 {
		c.Rank.GraphPageSize = 500
	}
	if c.Rank.IntervalSeconds <= 0 {
		c.Rank.IntervalSeconds = 600
	}
}

func splitCommaList(raw string) []string {
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func envInt(key string) (int, bool) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0, false
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	return value, true
}

func envFloat(key string) (float64, bool) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}
