package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSmellCatalogBundled(t *testing.T) {
	b, err := catalogFS.ReadFile("catalog/" + smellCatalogFile)
	if err != nil {
		t.Fatal(err)
	}
	cats := parseSmellCatalog(string(b))
	want := map[string]string{
		"Long method": smellStatic, "Large class": smellStatic, "God class": smellLLM,
		"Feature envy": smellStatic, "Law of Demeter": smellStatic, "Duplicate code": smellStatic,
		"Dead code": smellLSP, "Misleading or redundant comments": smellLLM,
	}
	got := 0
	for _, c := range cats {
		for _, s := range c.Smells {
			got++
			if want[s.Name] != s.Detector {
				t.Errorf("%s: detector %q, want %q", s.Name, s.Detector, want[s.Name])
			}
			if s.Detector != smellLLM && s.Key == "" {
				t.Errorf("%s: built-in detector without a Key", s.Name)
			}
			if s.Fix == "" || s.Summary == "" || s.Prompt == "" {
				t.Errorf("%s: missing fix, summary or text: %+v", s.Name, s)
			}
			if strings.Contains(s.Prompt, "Detector:") || strings.Contains(s.Prompt, "Key:") {
				t.Errorf("%s: metadata left in the text", s.Name)
			}
			if s.Detector == smellStatic {
				if _, ok := staticDetectors[s.Key]; !ok {
					t.Errorf("%s: no static detector %q", s.Name, s.Key)
				}
			}
			if s.Detector == smellLSP {
				if _, ok := lspDetectors[s.Key]; !ok {
					t.Errorf("%s: no LSP detector %q", s.Name, s.Key)
				}
			}
		}
	}
	if got != len(want) || len(cats) != 3 {
		t.Fatalf("got %d smells in %d categories, want %d in 3", got, len(cats), len(want))
	}
}

func TestParseSmellCatalogDropsUnknownDetector(t *testing.T) {
	cats := parseSmellCatalog("# C\n## A\nDetector: GIT\nx\n## B\nDetector: llm\nPrompt {n:3}\n")
	if len(cats) != 1 || len(cats[0].Smells) != 1 || cats[0].Smells[0].Detector != smellLLM {
		t.Fatalf("unexpected: %+v", cats)
	}
	if got := smellFillParams(cats[0].Smells[0].Prompt, map[string]string{"n": "9"}); got != "Prompt 9" {
		t.Fatalf("fill = %q", got)
	}
}

func env(lang, src string, params map[string]string) *smellEnv {
	return &smellEnv{ctx: context.Background(), rel: "x." + lang, abs: "x." + lang, lang: lang, src: []byte(src), params: params}
}

func run(t *testing.T, key, lang, src string, params map[string]string) []smellFinding {
	t.Helper()
	f, err := runStaticSmell(key, env(lang, src, params))
	if err != nil {
		t.Fatalf("%s/%s: %v", key, lang, err)
	}
	return f
}

func TestGoLongMethod(t *testing.T) {
	src := "package p\nfunc Big(a int) int {\n" + strings.Repeat("\ta++\n", 10) + "\treturn a\n}\nfunc Small() {}\n"
	f := run(t, "long-method", "go", src, map[string]string{"max_lines": "5"})
	if len(f) != 1 || f[0].Symbol != "Big" || f[0].Line != 2 {
		t.Fatalf("got %+v", f)
	}
	if f := run(t, "long-method", "go", src, nil); len(f) != 0 {
		t.Fatalf("default limits should pass: %+v", f)
	}
	cx := "package p\nfunc C(a int) {\n if a>1 { }\n if a>2 { }\n if a>3 && a<9 { }\n}\n"
	if f := run(t, "long-method", "go", cx, map[string]string{"max_complexity": "3"}); len(f) != 1 || !strings.Contains(f[0].Message, "complexity 5") {
		t.Fatalf("got %+v", f)
	}
}

func TestGoLargeClassCountsPackageMethods(t *testing.T) {
	dir := t.TempDir()
	a := "package p\ntype T struct{ a, b, c int }\nfunc (t *T) One() {}\n"
	b := "package p\nfunc (t T) Two() {}\nfunc (t T) Three() {}\n"
	os.WriteFile(filepath.Join(dir, "a.go"), []byte(a), 0o644)
	os.WriteFile(filepath.Join(dir, "b.go"), []byte(b), 0o644)
	e := env("go", a, map[string]string{"max_fields": "2", "max_methods": "2"})
	e.abs, e.rel = filepath.Join(dir, "a.go"), "a.go"
	f, err := runStaticSmell("large-class", e)
	if err != nil || len(f) != 1 || !strings.Contains(f[0].Message, "3 fields") || !strings.Contains(f[0].Message, "3 methods") {
		t.Fatalf("got %+v, %v", f, err)
	}
}

func TestGoFeatureEnvy(t *testing.T) {
	src := `package p
type A struct{ n int }
type B struct{ w, x, y, z int }
func (a *A) Envy(b *B) int { return b.w + b.x + b.y + b.z + a.n }
func (a *A) Fine(b *B) int { return a.n + a.n + b.w }
`
	f := run(t, "feature-envy", "go", src, nil)
	if len(f) != 1 || f[0].Symbol != "A.Envy" {
		t.Fatalf("got %+v", f)
	}
}

func TestGoLawOfDemeter(t *testing.T) {
	src := `package p
import "strings"
func f(a *A) {
	_ = a.b.c.d.e
	_ = a.b.c
	_ = strings.NewReplacer("a", "b").Replace("x")
}
`
	f := run(t, "law-of-demeter", "go", src, nil)
	if len(f) != 1 || f[0].Line != 4 || !strings.Contains(f[0].Message, "4 hops") {
		t.Fatalf("got %+v", f)
	}
}

func TestDuplicateCode(t *testing.T) {
	block := func(n string) string {
		return "func " + n + "(items []int) int {\n\ttotal := 0\n\tfor _, v := range items {\n\t\tif v > 10 {\n\t\t\ttotal += v * 2\n\t\t} else {\n\t\t\ttotal -= v\n\t\t}\n\t}\n\treturn total\n}\n"
	}
	src := "package p\n" + block("first") + "\n" + block("second") + "\nfunc other() {}\n"
	f := run(t, "duplicate-code", "go", src, map[string]string{"min_tokens": "30"})
	if len(f) != 1 || f[0].Line != 14 || !strings.Contains(f[0].Message, "repeat lines 2-12") {
		t.Fatalf("got %+v", f)
	}
	if f := run(t, "duplicate-code", "go", "package p\n"+block("only"), map[string]string{"min_tokens": "30"}); len(f) != 0 {
		t.Fatalf("a single copy is not a duplicate: %+v", f)
	}

	js := "function a(x) {\n  let t = 0;\n  for (const v of x) {\n    if (v > 10) { t += v * 2; } else { t -= v; }\n  }\n  return t;\n}\n"
	f = run(t, "duplicate-code", "js", js+js, map[string]string{"min_tokens": "30"})
	if len(f) != 1 {
		t.Fatalf("js: got %+v", f)
	}
}

const jsSample = `
class Box {
  constructor(a) { this.a = a; this.b = 1; }
  size() { return this.a + this.b; }
  envy(other) { return other.x + other.y + other.z + other.w + this.a; }
}
const long = async (a) => {
  if (a && a > 1) { return /re[/]gex/.test("}") ? 1 : 2; }
  const s = ` + "`${a} {`" + `;
  return s;
};
function chain(d) {
  return d.a.b().c.d.e;
}
const fine = d => d.items.map(x => x.id).filter(Boolean).join(",");
`

func TestJSModel(t *testing.T) {
	m := jsModel([]byte(jsSample))
	names := map[string]smFunc{}
	for _, f := range m.Funcs {
		names[f.Name] = f
	}
	for _, want := range []string{"Box.constructor", "Box.size", "Box.envy", "long", "chain"} {
		if _, ok := names[want]; !ok {
			t.Errorf("function %s not found in %v", want, names)
		}
	}
	if c := names["long"].Complexity; c != 4 { // 1 + if + && + ?
		t.Errorf("complexity of long = %d, want 4", c)
	}
	if len(m.Types) != 1 || m.Types[0].Methods != 3 || m.Types[0].Fields != 2 {
		t.Errorf("types = %+v", m.Types)
	}
	f := run(t, "feature-envy", "js", jsSample, nil)
	if len(f) != 1 || f[0].Symbol != "Box.envy" {
		t.Errorf("envy = %+v", f)
	}
	f = run(t, "law-of-demeter", "js", jsSample, nil)
	if len(f) != 1 || !strings.Contains(f[0].Message, "d.a.b().c.d.e") {
		t.Errorf("demeter = %+v", f)
	}
	f = run(t, "long-method", "js", jsSample, map[string]string{"max_lines": "2"})
	if len(f) < 2 {
		t.Errorf("long = %+v", f)
	}
	f = run(t, "large-class", "js", jsSample, map[string]string{"max_methods": "2"})
	if len(f) != 1 || f[0].Symbol != "Box" {
		t.Errorf("large = %+v", f)
	}
}

func TestStaticUnavailable(t *testing.T) {
	_, err := runStaticSmell("long-method", env("go", "package p", nil))
	if err != nil {
		t.Fatal(err)
	}
	e := env("go", "x", nil)
	e.lang = ""
	if _, err := runStaticSmell("long-method", e); err == nil || !strings.Contains(err.Error(), "No detector") {
		t.Fatalf("want a no-detector error, got %v", err)
	}
	sp := staticSpec{tool: "px0-no-such-tool-xyz", install: "with brew install nothing"}
	err = sp.needTool()
	if _, ok := err.(*smellUnavailable); !ok || !strings.Contains(err.Error(), "brew install nothing") {
		t.Fatalf("want an install hint, got %v", err)
	}
	if err := (staticSpec{}).needTool(); err != nil {
		t.Fatal(err)
	}
}

func TestParseSmellReply(t *testing.T) {
	f, err := parseSmellReply("Sure:\n```json\n{\"present\": true, \"findings\": [{\"symbol\":\"S\",\"line\":3,\"message\":\"too much\"}]}\n```")
	if err != nil || len(f) != 1 || f[0].Symbol != "S" || f[0].Line != 3 {
		t.Fatalf("got %+v, %v", f, err)
	}
	if f, err := parseSmellReply(`{"present": false, "findings": []}`); err != nil || len(f) != 0 {
		t.Fatalf("got %+v, %v", f, err)
	}
	if f, err := parseSmellReply(`{"present": true}`); err != nil || len(f) != 1 {
		t.Fatalf("present without findings should still be a finding: %+v, %v", f, err)
	}
	for _, bad := range []string{"no json here", `{"findings": []}`} {
		if _, err := parseSmellReply(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestSmellRenderPrompt(t *testing.T) {
	def := &smellDef{Prompt: "Review {{language}} in {{file}} (max {n:5}). Siblings: {{package_files}}\n{{content}}"}
	e := env("go", "line1\n{{file}}\n", map[string]string{"n": "7"})
	got := smellRenderPrompt(def, e)
	for _, want := range []string{"Review Go in x.go (max 7)", "1\tline1", "2\t{{file}}", `"present"`} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt lacks %q:\n%s", want, got)
		}
	}
}

func TestHandleSmellDetect(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.go"), []byte("package p\nfunc F() {\n"+strings.Repeat("\t_ = 1\n", 5)+"}\n"), 0o644)
	ix := NewIndex(root)
	ix.Build()
	s := NewServer(ix, nil)

	post := func(body string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:1/api/smells/detect", strings.NewReader(body))
		req.Header.Set("Origin", "http://127.0.0.1:1")
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, out := post(`{"path":"a.go","smells":[
		{"id":"Bloaters/Long method","params":{"max_lines":"3"}},
		{"id":"Bloaters/Large class"},
		{"id":"Bloaters/God class"},
		{"id":"Dispensables/Dead code"},
		{"id":"nope"}]}`)
	if code != 200 {
		t.Fatalf("status %d: %v", code, out)
	}
	res := out["results"].([]any)
	status := func(i int) string { return res[i].(map[string]any)["status"].(string) }
	if status(0) != "present" || status(1) != "absent" {
		t.Errorf("static results: %v", res[:2])
	}
	if status(2) != "unavailable" { // no harness in tests
		t.Errorf("LLM without a harness: %v", res[2])
	}
	if status(3) != "unavailable" { // no language server in tests
		t.Errorf("LSP without a server: %v", res[3])
	}
	if status(4) != "error" {
		t.Errorf("unknown smell: %v", res[4])
	}
	if code, _ := post(`{"path":"../x.go","smells":[{"id":"a"}]}`); code != 400 {
		t.Errorf("path escape got %d", code)
	}
}
