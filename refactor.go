package main

import (
	"embed"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// The refactor catalog is a two-level markdown file the user owns and edits:
// `# Category` headings hold `## Strategy` headings. Under a strategy, an
// optional `> summary` line is the one-liner shown in the sidebar and the rest
// is the prompt sent to the agent. `{name:default}` in a prompt is a
// placeholder the sidebar renders as an editable text box.

//go:embed catalog/*.md
var catalogFS embed.FS

const refactorCatalogFile = "RefactorCatalog.md"

type refactorStrategy struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Prompt  string `json:"prompt"`
}

type refactorCategory struct {
	Name       string             `json:"name"`
	Strategies []refactorStrategy `json:"strategies"`
}

// catalogDir sits beside settings.json: XDG_CONFIG_HOME/px0/data/catalog or ~/.px0/data/catalog.
func catalogDir() string {
	sp := settingsPath()
	if sp == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(sp), "data", "catalog")
}

func refactorCatalogPath() string {
	d := catalogDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, refactorCatalogFile)
}

// ensureRefactorCatalog writes the bundled catalog when the user has none. It
// never overwrites an existing file, so the user's edits are safe.
func ensureRefactorCatalog() (string, error) { return ensureCatalog(refactorCatalogFile) }

// ensureCatalog does the same for any bundled catalog file by name.
func ensureCatalog(name string) (string, error) {
	d := catalogDir()
	p := ""
	if d != "" {
		p = filepath.Join(d, name)
	}
	if p == "" {
		return "", errors.New("no home directory")
	}
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	def, err := catalogFS.ReadFile("catalog/" + name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return p, nil
		}
		return "", err
	}
	defer f.Close()
	_, err = f.Write(def)
	return p, err
}

var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// parseRefactorCatalog turns the markdown into categories. Strategies before
// any H1 land in an "Other" category; empty categories are dropped.
func parseRefactorCatalog(src string) []refactorCategory {
	src = htmlComment.ReplaceAllString(strings.ReplaceAll(src, "\r\n", "\n"), "")
	var cats []refactorCategory
	var cat *refactorCategory
	var cur *refactorStrategy
	var body []string
	inFence := false

	flush := func() {
		if cur == nil {
			return
		}
		cur.Prompt = strings.TrimSpace(strings.Join(body, "\n"))
		if cur.Prompt != "" {
			if cat == nil {
				cats = append(cats, refactorCategory{Name: "Other"})
				cat = &cats[len(cats)-1]
			}
			cat.Strategies = append(cat.Strategies, *cur)
		}
		cur, body = nil, nil
	}
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
		}
		if !inFence {
			if t, ok := strings.CutPrefix(line, "# "); ok {
				flush()
				cats = append(cats, refactorCategory{Name: strings.TrimSpace(t)})
				cat = &cats[len(cats)-1]
				continue
			}
			if t, ok := strings.CutPrefix(line, "## "); ok {
				flush()
				name := strings.TrimSpace(t)
				cur = &refactorStrategy{Name: name}
				if cat != nil {
					cur.ID = cat.Name + "/" + name
				} else {
					cur.ID = name
				}
				continue
			}
		}
		if cur == nil {
			continue
		}
		if t, ok := strings.CutPrefix(line, "> "); ok && cur.Summary == "" && len(body) == 0 {
			cur.Summary = strings.TrimSpace(t)
			continue
		}
		body = append(body, line)
	}
	flush()

	out := cats[:0]
	for _, c := range cats {
		if len(c.Strategies) > 0 {
			out = append(out, c)
		}
	}
	return out
}

func (s *Server) handleRefactorCatalog(w http.ResponseWriter, r *http.Request) {
	p, err := ensureRefactorCatalog()
	if err != nil {
		fail(w, 500, "catalog: "+err.Error())
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		fail(w, 500, "catalog: "+err.Error())
		return
	}
	cats := parseRefactorCatalog(string(b))
	if cats == nil {
		cats = []refactorCategory{}
	}
	writeJSON(w, map[string]any{"path": p, "categories": cats})
}

// editorCommand picks how to open path in the user's editor: PX0_EDITOR if set
// (split on spaces, path appended), else the OS default for text files.
func editorCommand(path string) *exec.Cmd {
	if e := strings.Fields(os.Getenv("PX0_EDITOR")); len(e) > 0 {
		return exec.Command(e[0], append(e[1:], path)...)
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-t", path)
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path)
	default:
		return exec.Command("xdg-open", path)
	}
}

func (s *Server) handleRefactorOpen(w http.ResponseWriter, r *http.Request) {
	if !localPost(w, r) {
		return
	}
	p, err := ensureRefactorCatalog()
	if err != nil {
		fail(w, 500, "catalog: "+err.Error())
		return
	}
	cmd := editorCommand(p)
	if err := cmd.Start(); err != nil {
		fail(w, 500, "could not open an editor ("+err.Error()+"); edit "+p+" by hand, or set PX0_EDITOR")
		return
	}
	go cmd.Wait()
	writeJSON(w, map[string]any{"ok": true, "path": p})
}
