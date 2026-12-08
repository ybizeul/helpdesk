package version

import "testing"

func TestGet(t *testing.T) {
	orig := Version
	t.Cleanup(func() { Version = orig })

	Version = "1.2.3"
	if got := Get(); got != "1.2.3" {
		t.Fatalf("expected 1.2.3, got %q", got)
	}

	Version = "1.2.3-4"
	if got := Get(); got != "1.2.3-4" {
		t.Fatalf("expected 1.2.3-4, got %q", got)
	}

	Version = ""
	if got := Get(); got != "dev" {
		t.Fatalf("expected dev when empty, got %q", got)
	}
}
