package main

// CodeWiki: a prompt that has a coding harness write a navigable wiki of the
// project, as Markdown, into .codewiki/ at the project root.
//
// There is no pipeline here. The prompt (prgrok/prompts/codewiki.prompt.md,
// ported from the codewiki skill) is handed to the page, which opens a draft
// thread with it already in the composer. The user picks a harness and model and
// sends it; the agent writes the files, and the user then reads them in px0 like
// any other file.

import (
	"net/http"
	"os"
	"path/filepath"
)

const codeWikiDir = ".codewiki"

func (s *Server) handleCodeWikiPrompt(w http.ResponseWriter, r *http.Request) {
	prompt, err := prgReadPromptFile("codewiki.prompt.md")
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, statErr := os.Stat(filepath.Join(s.ix.Root(), codeWikiDir))
	writeJSON(w, map[string]any{"prompt": prompt, "dir": codeWikiDir, "exists": statErr == nil})
}
