package news

import "testing"

func TestNormalizeURL(t *testing.T) {
	value, err := NormalizeURL("https://Example.com/news/story/?utm_source=test&id=1#fragment")
	if err != nil {
		t.Fatalf("NormalizeURL returned error: %v", err)
	}

	expected := "https://example.com/news/story?id=1"
	if value != expected {
		t.Fatalf("expected %s, got %s", expected, value)
	}
}
