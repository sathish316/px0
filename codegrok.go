package main

// CodeGrok: explain, visualise and narrate one source file, element by element.
//
// It is PRGrok with a file as the subject. The editor shows the notes inline,
// right above the class, function or block each one is about. Everything but
// the subject is the shared engine in prgrok.go (grokRun, grokResult, the job,
// the cache, narration); what is specific to a file is here: reading it, the
// outline that seeds the agent, the "code-explain" and "code-visual" prompts,
// and validating a reply against the file's real line numbers.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
)

const (
	cgfMaxElements   = 40
	cgfPromptChars   = 200000 // numbered source characters sent to the agent
	cgfMaxCandidates = 150
)

// cgfLimits are the word and count budgets passed to the agent as input.limits.
var cgfLimits = map[string]int{
	"overall": 150, "element": 90, "design": 80,
	"max_elements": 30, "max_element_diagrams": 1, "max_diagram_elements": 8, "max_file_diagrams": 1,
}

// cgfCandidate is an element the approximate outline found. The agent decides
// which deserve a note and may correct the range or add blocks the outline missed.
type cgfCandidate struct {
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Depth   int    `json:"depth"`
}

// cgfCandidates turns the outline's symbols into ranges: an element runs until
// the next symbol that is not nested inside it, minus trailing blank lines.
func cgfCandidates(syms []Symbol, lines []string) []cgfCandidate {
	var out []cgfCandidate
	var stack []int // indents of the enclosing symbols
	for i, sym := range syms {
		if sym.Line < 1 || sym.Line > len(lines) {
			continue
		}
		for len(stack) > 0 && stack[len(stack)-1] >= sym.Indent {
			stack = stack[:len(stack)-1]
		}
		end := len(lines)
		for _, next := range syms[i+1:] {
			if next.Indent <= sym.Indent && next.Line > sym.Line {
				end = next.Line - 1
				break
			}
		}
		for end > sym.Line && strings.TrimSpace(lines[end-1]) == "" {
			end--
		}
		out = append(out, cgfCandidate{Line: sym.Line, EndLine: end, Kind: sym.Kind, Name: sym.Name, Depth: len(stack)})
		stack = append(stack, sym.Indent)
		if len(out) >= cgfMaxCandidates {
			break
		}
	}
	return out
}

// cgfNumber prints the file with a 6-column line-number gutter, cut at max
// characters. shown is how many lines made it.
func cgfNumber(lines []string, max int) (text string, shown int) {
	var b strings.Builder
	for i, l := range lines {
		if b.Len()+len(l)+8 > max {
			break
		}
		fmt.Fprintf(&b, "%6d %s\n", i+1, l)
		shown = i + 1
	}
	return b.String(), shown
}

// ---------------------------------------------------------------- results

type cgfRawDiagram struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Before      string `json:"before"`
	Mermaid     string `json:"mermaid"`
	Explanation string `json:"explanation"`
}

// cgfNormalize validates an explain or visual reply against the file's real
// line count and keeps only what the editor can place, in file order.
func cgfNormalize(action string, data []byte, total int) (*prgResult, error) {
	var raw struct {
		Overall  string `json:"overall"`
		Elements []struct {
			Line     int             `json:"line"`
			EndLine  int             `json:"end_line"`
			Kind     string          `json:"kind"`
			Name     string          `json:"name"`
			Summary  string          `json:"summary"`
			Diagrams []cgfRawDiagram `json:"diagrams"`
		} `json:"elements"`
		Diagrams []cgfRawDiagram `json:"diagrams"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("the agent's JSON is invalid: %v", err)
	}
	if strings.TrimSpace(raw.Overall) == "" && len(raw.Elements) == 0 {
		return nil, errors.New("the agent's JSON has no overall or elements")
	}
	types := map[string]bool{"flowchart": true, "sequence": true, "class": true, "er": true, "state": true, "architecture": true}
	res := &prgResult{Action: action, Overall: strings.TrimSpace(raw.Overall)}
	type entry struct {
		el    prgElement
		draws []cgfRawDiagram
	}
	var entries []entry
	for _, e := range raw.Elements {
		if e.Line < 1 || e.Line > total {
			continue
		}
		summary := strings.TrimSpace(e.Summary)
		if summary == "" && (action != "visual" || len(e.Diagrams) == 0) {
			continue
		}
		end := min(max(e.EndLine, e.Line), total)
		en := entry{el: prgElement{Line: e.Line, EndLine: end, Kind: strings.TrimSpace(e.Kind), Name: strings.TrimSpace(e.Name), Summary: summary}}
		if action == "visual" {
			en.draws = e.Diagrams
		}
		entries = append(entries, en)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].el.Line < entries[j].el.Line })
	if len(entries) > cgfMaxElements {
		entries = entries[:cgfMaxElements]
	}
	for _, en := range entries {
		el := en.el
		el.ID = fmt.Sprintf("e%d", len(res.Elements))
		for _, d := range en.draws {
			if dg, ok := prgMakeDiagram(fmt.Sprintf("%sd%d", el.ID, len(el.Diagrams)), types, d.Type, d.Title, d.Before, d.Mermaid, d.Explanation); ok {
				el.Diagrams = append(el.Diagrams, dg)
			}
		}
		if el.Summary == "" && len(el.Diagrams) == 0 {
			continue // its only diagrams were unusable
		}
		res.Elements = append(res.Elements, el)
	}
	if action == "visual" {
		for _, d := range raw.Diagrams {
			if dg, ok := prgMakeDiagram(fmt.Sprintf("d%d", len(res.Diagrams)), types, d.Type, d.Title, d.Before, d.Mermaid, d.Explanation); ok {
				res.Diagrams = append(res.Diagrams, dg)
			}
		}
	}
	if res.Overall == "" && len(res.Elements) == 0 {
		return nil, errors.New("none of the agent's elements point at lines of this file")
	}
	return res, nil
}

// ---------------------------------------------------------------- cache

// cgfDataDir sits beside the other Groks': ~/.px0/cache/data/codegrok.
func cgfDataDir() string { return filepath.Join(filepath.Dir(prgDataDir()), "codegrok") }

func cgfHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// cgfPath names the result file for one request, e.g.
// <data>/acme_widgets/src_app.go-1a2b3c4d/<content hash>/explain.json. The key is
// the repository, the file's path and a hash of its content, so an edit to the
// file starts fresh results while an unchanged file (from any clone, on any
// branch) finds its old ones. Like the other Groks it ignores the harness.
func cgfPath(repo, path, content string, q prgRequest) string {
	dir := prgSafe(path) + "-" + cgfHash(path)[:8]
	return filepath.Join(cgfDataDir(), prgSafe(repo), dir, cgfHash(content)[:16], grokResultName(q))
}

// ---------------------------------------------------------------- subject

func (s *Server) fileSubject(root string) grokResolver {
	return func(ctx context.Context, q prgRequest) (*grokSubject, int, error) {
		if strings.TrimSpace(q.Path) == "" {
			return nil, http.StatusBadRequest, errors.New("path is required")
		}
		abs, rel, ok := s.resolvePath(q.Path)
		if !ok || rel == "" {
			return nil, http.StatusBadRequest, errors.New("bad path")
		}
		doc, err := Open(abs, rel)
		if err != nil {
			return nil, http.StatusUnsupportedMediaType, err
		}
		src := doc.src
		lines := strings.Split(src, "\n") // as the editor numbers them
		syms, _ := Outline(abs, rel)
		numbered, shown := cgfNumber(lines, cgfPromptChars)
		repo := cgRepoName(root)
		total := len(lines)
		return &grokSubject{
			Kind: "code file", Tool: "CodeGrok", Label: filepath.Base(rel), Title: rel,
			Prompt: func(action string) string {
				if action == "narrate" {
					return action
				}
				return "code-" + action
			},
			Input: func() map[string]any {
				return map[string]any{
					"kind": "code file", "repo": repo, "path": rel, "language": doc.Lang,
					"total_lines": total, "truncated": shown < total, "limits": cgfLimits,
					"candidates": cgfCandidates(syms, lines), "code": numbered,
				}
			},
			Normalize: func(action string, data []byte) (*prgResult, error) { return cgfNormalize(action, data, total) },
			Cache:     func(r prgRequest) string { return cgfPath(repo, rel, src, r) },
		}, 0, nil
	}
}

func (s *Server) handleCodeGrokResult(w http.ResponseWriter, r *http.Request) {
	s.grokResult(w, r, s.fileSubject(s.ix.Root()))
}

func (s *Server) handleCodeGrokRun(w http.ResponseWriter, r *http.Request) {
	if !localPost(w, r) {
		return
	}
	root := s.ix.Root()
	s.grokRun(w, r, root, s.fileSubject(root))
}
