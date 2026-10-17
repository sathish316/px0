package main

import (
	"os"
	"strings"
	"testing"
)

func TestParseRefactorCatalog(t *testing.T) {
	def, err := catalogFS.ReadFile("catalog/" + refactorCatalogFile)
	if err != nil {
		t.Fatal(err)
	}
	cats := parseRefactorCatalog(string(def))
	if len(cats) != 2 || len(cats[0].Strategies) != 2 || len(cats[1].Strategies) != 2 {
		t.Fatalf("want 2 categories x 2 strategies, got %+v", cats)
	}
	s := cats[0].Strategies[0]
	if s.Name != "Extract Method" || s.Summary == "" || !strings.Contains(s.Prompt, "{max_lines:40}") || strings.HasPrefix(s.Prompt, ">") {
		t.Fatalf("bad strategy: %+v", s)
	}
}

func TestParseRefactorCatalogEdgeCases(t *testing.T) {
	cats := parseRefactorCatalog("## Loose\nDo it.\n# Empty\n# Real\n## No Summary\nPrompt <!-- hidden --> here\n## Blank\n")
	if len(cats) != 2 || cats[0].Name != "Other" || cats[1].Name != "Real" {
		t.Fatalf("unexpected: %+v", cats)
	}
	if cats[1].Strategies[0].Summary != "" || strings.Contains(cats[1].Strategies[0].Prompt, "hidden") {
		t.Fatalf("unexpected: %+v", cats[1].Strategies[0])
	}
	if len(cats[1].Strategies) != 1 {
		t.Fatal("strategy with no prompt should be dropped")
	}
}

func TestEnsureRefactorCatalogKeepsUserEdits(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, err := ensureRefactorCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(p, "px0/data/catalog/RefactorCatalog.md") {
		t.Fatal(p)
	}
	os.WriteFile(p, []byte("# Mine\n## Mine\nmine"), 0o644)
	if _, err := ensureRefactorCatalog(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "# Mine\n## Mine\nmine" {
		t.Fatalf("overwritten: %s", b)
	}
}
