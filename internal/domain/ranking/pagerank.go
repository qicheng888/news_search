package ranking

type Node struct {
	URL      string
	OutLinks []string
}

func Calculate(nodes []Node, damping float64, iterations int) map[string]float64 {
	if len(nodes) == 0 {
		return map[string]float64{}
	}
	if damping <= 0 || damping >= 1 {
		damping = 0.85
	}
	if iterations <= 0 {
		iterations = 20
	}

	existing := make(map[string]struct{}, len(nodes))
	for _, node := range nodes {
		existing[node.URL] = struct{}{}
	}

	adjacency := make(map[string][]string, len(nodes))
	for _, node := range nodes {
		adjacency[node.URL] = filterKnownLinks(node.OutLinks, existing, node.URL)
	}

	totalNodes := float64(len(nodes))
	ranks := make(map[string]float64, len(nodes))
	for url := range existing {
		ranks[url] = 1 / totalNodes
	}

	for i := 0; i < iterations; i++ {
		next := make(map[string]float64, len(nodes))
		baseScore := (1 - damping) / totalNodes
		danglingMass := 0.0

		for url, outLinks := range adjacency {
			if len(outLinks) == 0 {
				danglingMass += ranks[url]
				continue
			}

			share := ranks[url] / float64(len(outLinks))
			for _, target := range outLinks {
				next[target] += damping * share
			}
		}

		danglingShare := damping * danglingMass / totalNodes
		for url := range existing {
			next[url] += baseScore + danglingShare
		}
		ranks = next
	}

	normalize(ranks)
	return ranks
}

func filterKnownLinks(links []string, existing map[string]struct{}, self string) []string {
	seen := make(map[string]struct{}, len(links))
	result := make([]string, 0, len(links))
	for _, link := range links {
		if link == self {
			continue
		}
		if _, ok := existing[link]; !ok {
			continue
		}
		if _, ok := seen[link]; ok {
			continue
		}
		seen[link] = struct{}{}
		result = append(result, link)
	}
	return result
}

func normalize(scores map[string]float64) {
	total := 0.0
	for _, score := range scores {
		total += score
	}
	if total == 0 {
		return
	}
	for key, score := range scores {
		scores[key] = score / total
	}
}
