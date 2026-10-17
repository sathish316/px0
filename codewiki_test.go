package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestCodeWikiPromptTargetsDotCodewiki(t *testing.T) {
	s, root := newTestServer(t)
	code, body := get(t, s, "/api/codewiki/prompt")
	if code != 200 || body["dir"] != ".codewiki" || body["exists"] != false {
		t.Fatalf("response = %d %v", code, body)
	}
	prompt, _ := body["prompt"].(string)
	if !strings.HasPrefix(prompt, "Generate a CodeWiki for this repository in .codewiki/") {
		t.Errorf("the first line becomes the thread's title: %q", strings.SplitN(prompt, "\n", 2)[0])
	}
	// Every mention of the folder is the dot folder: the skill it was ported from wrote codewiki/.
	if bare := regexp.MustCompile(`(^|[^.\w-])codewiki/`).FindString(prompt); bare != "" {
		t.Errorf("prompt still writes to codewiki/ (%q)", bare)
	}
	for _, want := range []string{".codewiki/README.md", ".codewiki/6-deep-dive", "mermaid", "C4Context", "do NOT generate HTML"} {
		if !strings.Contains(strings.ToLower(prompt), strings.ToLower(want)) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if strings.Contains(prompt, "{{") || strings.HasPrefix(prompt, "---") {
		t.Error("the skill's frontmatter or a placeholder leaked into the prompt")
	}
	os.MkdirAll(filepath.Join(root, ".codewiki"), 0o755)
	if _, body := get(t, s, "/api/codewiki/prompt"); body["exists"] != true {
		t.Errorf("an existing wiki is reported: %v", body)
	}
}
