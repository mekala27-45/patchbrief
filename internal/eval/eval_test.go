package eval

import "testing"

func TestAllGatesPass(t *testing.T) {
	results := Run()
	for _, r := range results {
		if !r.Pass {
			t.Errorf("gate %s failed: %s", r.Name, r.Detail)
		}
	}
	if len(results) < 20 {
		t.Fatalf("only %d gates", len(results))
	}
}
