package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const arTestDiff = `diff --git a/sync/client.go b/sync/client.go
--- a/sync/client.go
+++ b/sync/client.go
@@ -10,3 +10,4 @@ func f() {
 	a := 1
-	b := 2
+	b := 3
+	c := 4
 	return
`

func TestARNormalizeAnchorsAndFallbacks(t *testing.T) {
	files := prgParseDiff(arTestDiff)
	data := []byte(`{"verdict":"nonsense","summary":" Overall. ","comments":[
	  {"path":"sync/client.go","line":12,"severity":"BLOCKER","title":"t","body":"on an added line"},
	  {"path":"b/sync/client.go","line":"10","severity":"nit","body":"context line, string number, b/ prefix"},
	  {"path":"sync/client.go","line":11,"severity":"minor","body":"line 11 is the deleted line's neighbor"},
	  {"path":"sync/client.go","line":99,"severity":"major","body":"not in the diff"},
	  {"path":"other.go","line":1,"severity":"weird","body":"unknown file"},
	  {"path":"sync/client.go","line":10,"body":"   "}]}`)
	rv, err := arNormalize(data, files, 7, "abc1234")
	if err != nil {
		t.Fatal(err)
	}
	if rv.Number != 7 || rv.Head != "abc1234" || rv.Summary != "Overall." {
		t.Fatalf("header: %+v", rv)
	}
	if rv.Verdict != "request_changes" { // a blocker was found; the agent's verdict was invalid
		t.Fatalf("verdict %q", rv.Verdict)
	}
	var anchored []string
	for _, c := range rv.Comments {
		anchored = append(anchored, c.Path+":"+itoa(c.Line)+":"+c.Severity)
	}
	// line 11 is the added "b := 3" in the new file, so it anchors too; sorted by line.
	want := "sync/client.go:10:nit,sync/client.go:11:minor,sync/client.go:12:blocker"
	if strings.Join(anchored, ",") != want {
		t.Fatalf("anchored %v", anchored)
	}
	if len(rv.General) != 2 || rv.General[0].Line != 99 || rv.General[1].Severity != "minor" {
		t.Fatalf("general: %+v", rv.General)
	}
}

func TestARNormalizeRejectsEmpty(t *testing.T) {
	if _, err := arNormalize([]byte(`{"verdict":"approve","summary":"","comments":[]}`), nil, 1, ""); err == nil {
		t.Fatal("expected an error for an empty review")
	}
	if _, err := arNormalize([]byte(`[]`), nil, 1, ""); err == nil {
		t.Fatal("expected an error for the wrong shape")
	}
}

func TestARParsePRList(t *testing.T) {
	prs, err := arParsePRList([]byte(`[{"number":5,"title":"Fix","state":"MERGED","isDraft":false,"headRefName":"f","baseRefName":"main","url":"u","updatedAt":"t","author":{"login":"sk"}}]`))
	if err != nil || len(prs) != 1 || prs[0].State != "merged" || prs[0].Author != "sk" || prs[0].Source != "f" {
		t.Fatalf("%v %+v", err, prs)
	}
}

func TestARSearch(t *testing.T) {
	orig := prgExec
	defer func() { prgExec = orig }()
	var calls []string
	prgExec = func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
		calls = append(calls, strings.Join(args, " "))
		if args[0] == "api" {
			return []byte(`{"number":42,"title":"By number","state":"open","user":{"login":"a"},"head":{"ref":"h"},"base":{"ref":"main"},"html_url":"u"}`), nil
		}
		return []byte(`[{"number":42,"title":"By number","state":"OPEN","author":{"login":"a"}},{"number":9,"title":"mentions 42","state":"CLOSED","author":{"login":"b"}}]`), nil
	}
	repo := prgRepo{Provider: "github", Owner: "o", Repo: "r"}
	got, err := arSearch(context.Background(), "", repo, "#42")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Number != 42 || got[1].Number != 9 {
		t.Fatalf("number first, no duplicates: %+v", got)
	}
	if len(calls) != 2 || !strings.Contains(calls[1], "--search #42") || !strings.Contains(calls[1], "-R o/r") {
		t.Fatalf("calls: %v", calls)
	}
	calls = nil
	if got, _ = arSearch(context.Background(), "", repo, "retry logic"); len(got) != 2 || len(calls) != 1 {
		t.Fatalf("text search only: %v %v", got, calls)
	}
}

func TestARReviewPayload(t *testing.T) {
	p, err := arReviewPayload(arPublishReq{
		Number: 3, Head: "abcdef1", Summary: "Looks fine.", General: []string{"unanchored\nsecond line"},
		Comments: []arPublishComment{{Path: "a.go", Line: 4, Body: " fix "}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p["event"] != "COMMENT" || p["commit_id"] != "abcdef1" {
		t.Fatalf("%v", p)
	}
	body := p["body"].(string)
	for _, w := range []string{arMarker, "Looks fine.", "### Other findings", "- unanchored\n  second line", arFooter} {
		if !strings.Contains(body, w) {
			t.Fatalf("body lacks %q:\n%s", w, body)
		}
	}
	cs := p["comments"].([]map[string]any)
	if len(cs) != 1 || cs[0]["side"] != "RIGHT" || cs[0]["line"] != 4 || !strings.HasSuffix(cs[0]["body"].(string), arFooter) {
		t.Fatalf("%v", cs)
	}
	for name, q := range map[string]arPublishReq{
		"empty":        {Number: 1},
		"no number":    {Summary: "x"},
		"bad comment":  {Number: 1, Comments: []arPublishComment{{Path: "a", Line: 0, Body: "x"}}},
		"blank commit": {Number: 1, Comments: []arPublishComment{{Path: "a", Line: 1, Body: " "}}},
	} {
		if _, err := arReviewPayload(q); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if p, _ = arReviewPayload(arPublishReq{Number: 1, Head: "not a sha", Summary: "x"}); p["commit_id"] != nil {
		t.Fatal("a non-hex head must not become commit_id")
	}
}

func TestARCleanReply(t *testing.T) {
	if got := arCleanReply("```markdown\nShorter.\n```"); got != "Shorter." {
		t.Fatal(got)
	}
	if got := arCleanReply("  Plain. "); got != "Plain." {
		t.Fatal(got)
	}
}

func TestARPromptRenders(t *testing.T) {
	files := prgParseDiff(arTestDiff)
	p, err := arRenderPrompt(&prgPRMeta{prgPR: prgPR{Number: 7, Title: "T", Author: "a"}, Head: "abc"}, prgRepo{Owner: "o", Repo: "r"}, files, "/tmp/out.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"/tmp/out.json", "FILE ", "sync/client.go", `"number": 7`, `"verdict"`} {
		if !strings.Contains(p, w) {
			t.Fatalf("prompt lacks %q", w)
		}
	}
	if strings.Contains(p, "{{") {
		t.Fatal("unreplaced placeholder")
	}
}

func TestARReviewRoundTrip(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	repo := prgRepo{Owner: "o", Repo: "r"}
	if arReadReview(repo, 5) != nil {
		t.Fatal("no review yet")
	}
	if err := arWriteReview(repo, &arReview{Number: 5, Summary: "s", Comments: []arComment{{ID: "c1", Path: "a", Line: 1, Body: "b"}}}); err != nil {
		t.Fatal(err)
	}
	if rv := arReadReview(repo, 5); rv == nil || rv.Summary != "s" || len(rv.Comments) != 1 {
		t.Fatalf("%+v", rv)
	}
	if _, err := os.Stat(filepath.Join(arDataDir(repo, 5), "review.json")); err != nil {
		t.Fatal(err)
	}
}

func TestARNormalizeOverallOnly(t *testing.T) {
	rv, err := arNormalize([]byte(`{"verdict":"approve","summary":"Clean change; checked callers and tests.","comments":[]}`), prgParseDiff(arTestDiff), 1, "abc1234")
	if err != nil {
		t.Fatal(err)
	}
	if rv.Verdict != "approve" || len(rv.Comments) != 0 || len(rv.General) != 0 || rv.Summary == "" {
		t.Fatalf("%+v", rv)
	}
	if _, err := arReviewPayload(arPublishReq{Number: 1, Summary: rv.Summary}); err != nil {
		t.Fatalf("an overall-only review must be publishable: %v", err)
	}
	// "comments" omitted entirely, and a verdict left out: still accepted.
	if rv, err = arNormalize([]byte(`{"summary":"Looks good."}`), nil, 1, ""); err != nil || rv.Verdict != "approve" {
		t.Fatalf("%v %+v", err, rv)
	}
}
