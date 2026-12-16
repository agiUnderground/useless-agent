package conceptspace

import "testing"

func TestWorldSize(t *testing.T) {
	g := SeedGraph()
	n, edges := g.ConceptCount(), len(g.Edges())
	t.Logf("concepts=%d edges=%d", n, edges)
	if n < 1000 {
		t.Fatalf("concept space has %d concepts, want at least 1000", n)
	}
}
