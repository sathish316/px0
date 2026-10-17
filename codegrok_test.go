package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodeGrokCandidatesNestAndEnd(t *testing.T) {
	lines := strings.Split("package x\n\ntype A struct{}\n\nfunc (A) one() {\n}\n\nfunc two() {\n}\n\n", "\n")
	syms := []Symbol{
		{Name: "A", Kind: "type", Line: 3, Indent: 0},
		{Name: "one", Kind: "func", Line: 5, Indent: 0},
		{Name: "two", Kind: "func", Line: 8, Indent: 0},
	}
	got := cgfCandidates(syms, lines)
	want := [][2]int{{3, 3}, {5, 6}, {8, 9}}
	if len(got) != 3 {
		t.Fatalf("candidates = %+v", got)
	}
	for i, w := range want {
		if got[i].Line != w[0] || got[i].EndLine != w[1] {
			t.Errorf("candidate %d = %+v, want lines %v", i, got[i], w)
		}
	}
	// Indented members are nested in the class above and end before the next sibling.
	py := strings.Split("class A:\n    def f(self):\n        pass\n    def g(self):\n        pass\n\nclass B:\n    pass\n", "\n")
	nested := cgfCandidates([]Symbol{
		{Name: "A", Kind: "class", Line: 1, Indent: 0}, {Name: "f", Kind: "def", Line: 2, Indent: 4},
		{Name: "g", Kind: "def", Line: 4, Indent: 4}, {Name: "B", Kind: "class", Line: 7, Indent: 0},
	}, py)
	if nested[0].EndLine != 5 || nested[1].Depth != 1 || nested[1].EndLine != 3 || nested[2].EndLine != 5 || nested[3].Depth != 0 {
		t.Fatalf("nested = %+v", nested)
	}
}

func TestCodeGrokNormalizeKeepsRealLinesInOrder(t *testing.T) {
	data := `{"overall":"o","elements":[
	  {"line":30,"end_line":40,"kind":"function","name":"late","summary":"b"},
	  {"line":5,"end_line":3,"kind":"class","name":"early","summary":"a"},
	  {"line":999,"end_line":1000,"kind":"function","name":"nowhere","summary":"gone"},
	  {"line":10,"end_line":12,"kind":"function","name":"empty","summary":"  "}]}`
	res, err := cgfNormalize("explain", []byte(data), 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Elements) != 2 || res.Elements[0].Name != "early" || res.Elements[1].Name != "late" {
		t.Fatalf("elements = %+v", res.Elements)
	}
	if e := res.Elements[0]; e.ID != "e0" || e.EndLine != 5 || res.Elements[1].ID != "e1" {
		t.Errorf("ids or ranges = %+v", res.Elements)
	}
	if _, err := cgfNormalize("explain", []byte(`{"overall":"","elements":[{"line":99,"summary":"x"}]}`), 10); err == nil {
		t.Error("an agent that pointed only outside the file should be rejected")
	}
	if _, err := cgfNormalize("explain", []byte(`{"overall":"","elements":[]}`), 10); err == nil {
		t.Error("empty reply should be rejected")
	}
}

func TestCodeGrokNormalizeVisualDiagramsPerElement(t *testing.T) {
	data := "{\"overall\":\"o\",\"elements\":[" +
		"{\"line\":4,\"end_line\":9,\"kind\":\"function\",\"name\":\"f\",\"summary\":\"s\",\"diagrams\":[" +
		"{\"type\":\"flowchart\",\"title\":\"t\",\"mermaid\":\"```mermaid\\nflowchart TD\\n A-->B\\n```\",\"explanation\":\"e\"},{\"type\":\"flowchart\",\"mermaid\":\"\"}]}]," +
		"\"diagrams\":[{\"type\":\"weird\",\"title\":\"file\",\"mermaid\":\"flowchart LR\\n A-->B\",\"explanation\":\"x\"}]}"
	res, err := cgfNormalize("visual", []byte(data), 20)
	if err != nil {
		t.Fatal(err)
	}
	el := res.Elements[0]
	if len(el.Diagrams) != 1 || el.Diagrams[0].ID != "e0d0" || strings.Contains(el.Diagrams[0].Mermaid, "```") {
		t.Fatalf("element diagrams = %+v", el.Diagrams)
	}
	if len(res.Diagrams) != 1 || res.Diagrams[0].Type != "flowchart" || res.Diagrams[0].ID != "d0" {
		t.Fatalf("file diagrams = %+v", res.Diagrams)
	}
	// The same reply as an explain keeps no diagrams.
	ex, _ := cgfNormalize("explain", []byte(data), 20)
	if len(ex.Elements[0].Diagrams) != 0 || len(ex.Diagrams) != 0 {
		t.Errorf("explain kept diagrams: %+v", ex)
	}
	// Narration covers the overview, each element and its diagrams, in order.
	var ids []string
	for _, sec := range prgSections(res, nil) {
		ids = append(ids, sec.ID)
	}
	if strings.Join(ids, ",") != "overall,e0,e0d0,d0" {
		t.Errorf("sections = %v", ids)
	}
}

func TestCodeGrokPromptsRender(t *testing.T) {
	for _, action := range []string{"code-explain", "code-visual"} {
		p, err := prgRenderPrompt(action, map[string]any{"k": "v", "code": "     1 package x\n"}, "/tmp/out.json")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(p, "{{") || !strings.Contains(p, "     1 package x") || !strings.Contains(p, `"k": "v"`) || !strings.Contains(p, "/tmp/out.json") {
			t.Errorf("%s: bad prompt", action)
		}
		if strings.Contains(p, `"code":`) {
			t.Errorf("%s: the listing should not be repeated inside the JSON", action)
		}
		for _, suffix := range []string{".input.schema.json", ".output.schema.json", ".example.json"} {
			b, err := prgReadPromptFile(action + suffix)
			if err != nil || !json.Valid([]byte(b)) {
				t.Errorf("%s%s invalid: %v", action, suffix, err)
			}
		}
	}
}

// The examples must pass the same validation as real agent output.
func TestCodeGrokExamplesAreValid(t *testing.T) {
	for _, action := range []string{"explain", "visual"} {
		raw, err := prgReadPromptFile("code-" + action + ".example.json")
		if err != nil {
			t.Fatal(err)
		}
		var shape struct {
			Elements []struct {
				Diagrams []any
			}
		}
		json.Unmarshal([]byte(raw), &shape)
		res, err := cgfNormalize(action, []byte(raw), 200)
		if err != nil {
			t.Fatalf("%s example rejected: %v", action, err)
		}
		if len(res.Elements) != len(shape.Elements) {
			t.Errorf("%s example lost elements: %d of %d", action, len(res.Elements), len(shape.Elements))
		}
		if action == "visual" && (len(res.Elements[0].Diagrams) != len(shape.Elements[0].Diagrams)) {
			t.Errorf("visual example lost its element diagram")
		}
	}
}

func TestCodeGrokPathKeysOnContent(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	q := prgRequest{Path: "a/b.go", Action: "explain"}
	a := cgfPath("o/r", "a/b.go", "one", q)
	if b := cgfPath("o/r", "a/b.go", "one", prgRequest{Path: "a/b.go", Action: "explain", Refresh: true}); a != b {
		t.Errorf("path changed with refresh: %s vs %s", a, b)
	}
	if c := cgfPath("o/r", "a/b.go", "two", q); c == a {
		t.Error("an edited file must start fresh results")
	}
	if d := cgfPath("o/r", "a_b.go", "one", q); d == a {
		t.Error("a/b.go and a_b.go must not share results")
	}
	if n := cgfPath("o/r", "a/b.go", "one", prgRequest{Action: "narrate", Source: "visual", Minutes: 3}); n == a || !strings.HasSuffix(n, "narrate.visual.3min.json") {
		t.Errorf("narration path = %s", n)
	}
	if !strings.Contains(a, filepath.Join("data", "codegrok", "o_r")) {
		t.Errorf("path = %s", a)
	}
}

// The file subject feeds the shared engine: its own prompts, input and validation.
func TestCodeGrokSubject(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	s, root := newTestServer(t)
	ctx := context.Background()
	subj, status, err := s.fileSubject(root)(ctx, prgRequest{Path: "greet.go", Action: "explain"})
	if err != nil || status != 0 {
		t.Fatalf("subject: %d %v", status, err)
	}
	in := subj.Input()
	cands := in["candidates"].([]cgfCandidate)
	if in["kind"] != "code file" || in["total_lines"] != 8 || len(cands) != 1 || cands[0].Name != "greet" || cands[0].EndLine != 7 {
		t.Fatalf("input = %+v", in)
	}
	if code := in["code"].(string); !strings.Contains(code, "     5 func greet(s string) {") {
		t.Errorf("code = %q", code)
	}
	if subj.Prompt("visual") != "code-visual" || subj.Prompt("explain") != "code-explain" || subj.Prompt("narrate") != "narrate" {
		t.Error("prompt names")
	}
	if _, status, err := s.fileSubject(root)(ctx, prgRequest{Path: "../x.go"}); err == nil || status != 400 {
		t.Errorf("escaping path: %d %v", status, err)
	}
	if _, status, err := s.fileSubject(root)(ctx, prgRequest{}); err == nil || status != 400 {
		t.Errorf("missing path: %d %v", status, err)
	}
	// Nothing is saved yet, so the peek says so; a saved result is returned as is.
	code, body := get(t, s, "/api/codegrok/result?path=greet.go&action=explain")
	if code != 200 || body["cached"] != false {
		t.Fatalf("peek = %d %v", code, body)
	}
	prgCacheWrite(subj.Cache(prgRequest{Path: "greet.go", Action: "explain"}), &prgResult{Action: "explain", Overall: "saved", At: "now"})
	if _, body := get(t, s, "/api/codegrok/result?path=greet.go&action=explain"); body["cached"] != true {
		t.Fatalf("saved result not found: %v", body)
	}
	// Editing the file invalidates it.
	os.WriteFile(filepath.Join(root, "greet.go"), []byte("package main\n"), 0o644)
	if _, body := get(t, s, "/api/codegrok/result?path=greet.go&action=explain"); body["cached"] != false {
		t.Fatalf("an edited file must not reuse results: %v", body)
	}
}
