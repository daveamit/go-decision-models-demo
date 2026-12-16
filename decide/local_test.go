//go:build local

package decide_test

import (
	"context"
	"testing"

	"example.com/decisions/decide"
)

// Run with: go test -tags local ./decide -run TestRealNimble
// Needs Ollama on this machine with the nimble model pulled. Checks that the real response has the shape our client reads.
func TestRealNimble(t *testing.T) {
	p := decide.Local("http://localhost:11434", decide.LocalModel)
	res, err := p.Decide(context.Background(), "We are redoing the kitchen and replacing the roof this spring.", []decide.Question{decide.PurposeQuestion(), decide.HardshipQuestion()})
	if err != nil {
		t.Fatal(err)
	}
	a := res.Answers["purpose"]
	t.Logf("model=%q choice=%q probs=%v hardship=%v", res.Model, a.Choice, a.Probs, res.Answers["is_hardship"].P)
	if len(a.Probs) != 15 {
		t.Fatalf("want 15 probabilities, got %d", len(a.Probs))
	}
}
