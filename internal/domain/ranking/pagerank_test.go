package ranking

import "testing"

func TestCalculate(t *testing.T) {
	nodes := []Node{
		{URL: "https://a.test", OutLinks: []string{"https://b.test"}},
		{URL: "https://b.test", OutLinks: []string{"https://c.test"}},
		{URL: "https://c.test", OutLinks: []string{"https://b.test"}},
	}

	scores := Calculate(nodes, 0.85, 20)
	if len(scores) != 3 {
		t.Fatalf("expected 3 scores, got %d", len(scores))
	}

	if scores["https://b.test"] <= scores["https://a.test"] {
		t.Fatalf("expected b.test rank to be higher than a.test")
	}
}
