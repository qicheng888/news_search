package elasticsearchstore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/elastic/go-elasticsearch/v9"
	"github.com/elastic/go-elasticsearch/v9/esapi"

	appcrawl "news_search/internal/application/crawl"
	appsearch "news_search/internal/application/search"
	"news_search/internal/domain/news"
	"news_search/internal/domain/ranking"
)

const documentIndexMapping = `{
  "settings": {
    "index": {
      "number_of_shards": 1,
      "number_of_replicas": 0,
      "refresh_interval": "1s"
    }
  },
  "mappings": {
    "properties": {
      "id": { "type": "keyword" },
      "url": { "type": "keyword" },
      "host": { "type": "keyword" },
      "title": {
        "type": "text",
        "fields": {
          "keyword": { "type": "keyword", "ignore_above": 512 }
        }
      },
      "site_name": { "type": "keyword" },
      "summary": { "type": "text" },
      "content": { "type": "text" },
      "lang": { "type": "keyword" },
      "published_at": { "type": "date" },
      "crawled_at": { "type": "date" },
      "updated_at": { "type": "date" },
      "out_links": { "type": "keyword" },
      "pagerank": { "type": "float" },
      "content_hash": { "type": "keyword" }
    }
  }
}`

type Store struct {
	client    *elasticsearch.Client
	indexName string
}

func NewClient(addresses []string) (*elasticsearch.Client, error) {
	return elasticsearch.NewClient(elasticsearch.Config{
		Addresses: addresses,
	})
}

func NewStore(client *elasticsearch.Client, indexName string) *Store {
	return &Store{
		client:    client,
		indexName: indexName,
	}
}

func (s *Store) EnsureIndex(ctx context.Context) error {
	res, err := s.client.Indices.Exists([]string{s.indexName}, s.client.Indices.Exists.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("check index %s: %w", s.indexName, err)
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusOK {
		return nil
	}
	if res.StatusCode != http.StatusNotFound {
		return parseResponseError("check index existence", res)
	}

	res, err = s.client.Indices.Create(
		s.indexName,
		s.client.Indices.Create.WithContext(ctx),
		s.client.Indices.Create.WithBody(strings.NewReader(documentIndexMapping)),
	)
	if err != nil {
		return fmt.Errorf("create index %s: %w", s.indexName, err)
	}
	defer res.Body.Close()

	if res.IsError() {
		return parseResponseError("create index", res)
	}
	return nil
}

func (s *Store) LookupByURL(ctx context.Context, normalizedURL string) (appcrawl.URLState, error) {
	res, err := s.client.Get(
		s.indexName,
		news.DocumentID(normalizedURL),
		s.client.Get.WithContext(ctx),
		s.client.Get.WithSourceIncludes("url", "crawled_at", "out_links"),
	)
	if err != nil {
		return appcrawl.URLState{}, fmt.Errorf("lookup url %s: %w", normalizedURL, err)
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusNotFound {
		return appcrawl.URLState{}, nil
	}
	if res.IsError() {
		return appcrawl.URLState{}, parseResponseError("lookup by url", res)
	}

	var payload struct {
		Found  bool `json:"found"`
		Source struct {
			URL       string     `json:"url"`
			CrawledAt *time.Time `json:"crawled_at"`
			OutLinks  []string   `json:"out_links"`
		} `json:"_source"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		return appcrawl.URLState{}, fmt.Errorf("decode lookup response: %w", err)
	}
	if !payload.Found {
		return appcrawl.URLState{}, nil
	}

	return appcrawl.URLState{
		Exists:    true,
		CrawledAt: payload.Source.CrawledAt,
		OutLinks:  payload.Source.OutLinks,
	}, nil
}

func (s *Store) Upsert(ctx context.Context, document news.Document) error {
	body, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("marshal document: %w", err)
	}

	res, err := s.client.Index(
		s.indexName,
		bytes.NewReader(body),
		s.client.Index.WithContext(ctx),
		s.client.Index.WithDocumentID(document.ID),
		s.client.Index.WithRefresh("false"),
	)
	if err != nil {
		return fmt.Errorf("index document %s: %w", document.URL, err)
	}
	defer res.Body.Close()

	if res.IsError() {
		return parseResponseError("index document", res)
	}
	return nil
}

func (s *Store) Search(ctx context.Context, query appsearch.Query) (appsearch.ResultPage, error) {
	requestBody := map[string]any{
		"from":             query.From,
		"size":             query.Size,
		"track_total_hits": true,
		"_source": []string{
			"url",
			"title",
			"site_name",
			"summary",
			"published_at",
			"crawled_at",
			"pagerank",
		},
	}

	if query.Text == "" {
		requestBody["query"] = map[string]any{"match_all": map[string]any{}}
		requestBody["sort"] = []any{
			map[string]any{"pagerank": "desc"},
			map[string]any{"crawled_at": "desc"},
		}
	} else {
		requestBody["query"] = map[string]any{
			"function_score": map[string]any{
				"query": map[string]any{
					"multi_match": map[string]any{
						"query":  query.Text,
						"fields": []string{"title^4", "summary^2", "content"},
						"type":   "best_fields",
					},
				},
				"boost_mode": "sum",
				"score_mode": "sum",
				"functions": []any{
					map[string]any{
						"field_value_factor": map[string]any{
							"field":   "pagerank",
							"factor":  1.5,
							"missing": 0,
						},
					},
					map[string]any{
						"gauss": map[string]any{
							"crawled_at": map[string]any{
								"origin": "now",
								"scale":  "2d",
								"offset": "6h",
								"decay":  0.4,
							},
						},
					},
				},
			},
		}
		requestBody["sort"] = []any{
			map[string]any{"_score": "desc"},
			map[string]any{"pagerank": "desc"},
			map[string]any{"crawled_at": "desc"},
		}
	}

	res, err := s.search(ctx, requestBody)
	if err != nil {
		return appsearch.ResultPage{}, err
	}
	defer res.Body.Close()

	if res.IsError() {
		return appsearch.ResultPage{}, parseResponseError("search", res)
	}

	var payload struct {
		Took int `json:"took"`
		Hits struct {
			Total struct {
				Value int64 `json:"value"`
			} `json:"total"`
			Hits []struct {
				Source struct {
					URL         string     `json:"url"`
					Title       string     `json:"title"`
					SiteName    string     `json:"site_name"`
					Summary     string     `json:"summary"`
					PublishedAt *time.Time `json:"published_at"`
					CrawledAt   time.Time  `json:"crawled_at"`
					PageRank    float64    `json:"pagerank"`
				} `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}

	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		return appsearch.ResultPage{}, fmt.Errorf("decode search response: %w", err)
	}

	items := make([]appsearch.ResultItem, 0, len(payload.Hits.Hits))
	for _, hit := range payload.Hits.Hits {
		items = append(items, appsearch.ResultItem{
			URL:         hit.Source.URL,
			Title:       hit.Source.Title,
			SiteName:    hit.Source.SiteName,
			Summary:     hit.Source.Summary,
			PublishedAt: hit.Source.PublishedAt,
			CrawledAt:   hit.Source.CrawledAt,
			PageRank:    hit.Source.PageRank,
		})
	}

	return appsearch.ResultPage{
		Total:  payload.Hits.Total.Value,
		TookMs: payload.Took,
		Items:  items,
	}, nil
}

func (s *Store) LoadLinkGraph(ctx context.Context, pageSize int) ([]ranking.Node, error) {
	if pageSize <= 0 {
		pageSize = 500
	}

	nodes := make([]ranking.Node, 0, pageSize)
	var searchAfter string

	for {
		body := map[string]any{
			"size": pageSize,
			"sort": []any{
				map[string]any{"url": "asc"},
			},
			"_source": []string{"url", "out_links"},
		}
		if searchAfter != "" {
			body["search_after"] = []any{searchAfter}
		}

		res, err := s.search(ctx, body)
		if err != nil {
			return nil, err
		}

		var payload struct {
			Hits struct {
				Hits []struct {
					Sort   []any `json:"sort"`
					Source struct {
						URL      string   `json:"url"`
						OutLinks []string `json:"out_links"`
					} `json:"_source"`
				} `json:"hits"`
			} `json:"hits"`
		}

		if err := decodeSearchResponse(res, &payload); err != nil {
			return nil, fmt.Errorf("decode link graph response: %w", err)
		}

		if len(payload.Hits.Hits) == 0 {
			break
		}

		for _, hit := range payload.Hits.Hits {
			nodes = append(nodes, ranking.Node{
				URL:      hit.Source.URL,
				OutLinks: hit.Source.OutLinks,
			})
		}

		last := payload.Hits.Hits[len(payload.Hits.Hits)-1]
		if len(last.Sort) == 0 {
			break
		}
		searchAfter = fmt.Sprint(last.Sort[0])
	}

	return nodes, nil
}

func (s *Store) SavePageRanks(ctx context.Context, scores map[string]float64) error {
	if len(scores) == 0 {
		return nil
	}

	var buffer bytes.Buffer
	for pageURL, score := range scores {
		meta, err := json.Marshal(map[string]any{
			"update": map[string]any{
				"_index": s.indexName,
				"_id":    news.DocumentID(pageURL),
			},
		})
		if err != nil {
			return fmt.Errorf("marshal bulk meta: %w", err)
		}
		doc, err := json.Marshal(map[string]any{
			"doc": map[string]any{
				"pagerank": score,
			},
		})
		if err != nil {
			return fmt.Errorf("marshal bulk doc: %w", err)
		}

		buffer.Write(meta)
		buffer.WriteByte('\n')
		buffer.Write(doc)
		buffer.WriteByte('\n')
	}

	res, err := s.client.Bulk(
		bytes.NewReader(buffer.Bytes()),
		s.client.Bulk.WithContext(ctx),
		s.client.Bulk.WithRefresh("wait_for"),
	)
	if err != nil {
		return fmt.Errorf("bulk update pagerank: %w", err)
	}
	defer res.Body.Close()

	if res.IsError() {
		return parseResponseError("bulk update pagerank", res)
	}

	var payload struct {
		Errors bool `json:"errors"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		return fmt.Errorf("decode bulk update response: %w", err)
	}
	if payload.Errors {
		return fmt.Errorf("bulk update pagerank returned partial errors")
	}
	return nil
}

func (s *Store) search(ctx context.Context, body map[string]any) (*esapi.Response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal search body: %w", err)
	}

	res, err := s.client.Search(
		s.client.Search.WithContext(ctx),
		s.client.Search.WithIndex(s.indexName),
		s.client.Search.WithBody(bytes.NewReader(payload)),
	)
	if err != nil {
		return nil, fmt.Errorf("search %s: %w", s.indexName, err)
	}

	return res, nil
}

func decodeSearchResponse(response *esapi.Response, target any) error {
	defer response.Body.Close()
	if response.IsError() {
		return parseResponseError("search", response)
	}
	return json.NewDecoder(response.Body).Decode(target)
}

func parseResponseError(action string, response *esapi.Response) error {
	if response == nil {
		return fmt.Errorf("%s: empty response", action)
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return fmt.Errorf("%s: read body: %w", action, err)
	}
	return fmt.Errorf("%s: %s", action, strings.TrimSpace(string(body)))
}
