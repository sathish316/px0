package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Code smells: a catalog of smells (CodeSmellCatalog.md, same shape as the
// refactor catalog) and a Detect action that runs one detector per selected
// smell on the open file. STATIC detectors live in code_smells_static.go, LSP
// detectors in code_smells_lsp.go, and LLM detectors run an agent thread here.

const smellCatalogFile = "CodeSmellCatalog.md"

const (
	smellStatic = "STATIC"
	smellLSP    = "LSP"
	smellLLM    = "LLM"
)

type smellDef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Summary  string `json:"summary"`
	Detector string `json:"detector"`
	Key      string `json:"key,omitempty"`
	Fix      string `json:"fix,omitempty"`
	Prompt   string `json:"prompt"`
}

type smellCategory struct {
	Name   string     `json:"name"`
	Smells []smellDef `json:"smells"`
}

var smellMeta = regexp.MustCompile(`^(Detector|Key|Fix):[ \t]*(.*)$`)

// parseSmellCatalog reads the catalog with the refactor parser, then lifts the
// Detector, Key and Fix lines out of each entry's text. An entry with an unknown
// detector kind is dropped: the pane could not run it.
func parseSmellCatalog(src string) []smellCategory {
	var out []smellCategory
	for _, c := range parseRefactorCatalog(src) {
		cat := smellCategory{Name: c.Name}
		for _, st := range c.Strategies {
			d := smellDef{ID: st.ID, Name: st.Name, Summary: st.Summary}
			var rest []string
			meta := true
			for _, line := range strings.Split(st.Prompt, "\n") {
				if m := smellMeta.FindStringSubmatch(strings.TrimSpace(line)); meta && m != nil {
					switch m[1] {
					case "Detector":
						d.Detector = strings.ToUpper(strings.TrimSpace(m[2]))
					case "Key":
						d.Key = strings.TrimSpace(m[2])
					case "Fix":
						d.Fix = strings.TrimSpace(m[2])
					}
					continue
				}
				if strings.TrimSpace(line) != "" {
					meta = false
				}
				rest = append(rest, line)
			}
			d.Prompt = strings.TrimSpace(strings.Join(rest, "\n"))
			if d.Detector != smellStatic && d.Detector != smellLSP && d.Detector != smellLLM {
				continue
			}
			cat.Smells = append(cat.Smells, d)
		}
		if len(cat.Smells) > 0 {
			out = append(out, cat)
		}
	}
	return out
}

func loadSmellCatalog() (string, []smellCategory, error) {
	p, err := ensureCatalog(smellCatalogFile)
	if err != nil {
		return "", nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return p, nil, err
	}
	cats := parseSmellCatalog(string(b))
	if cats == nil {
		cats = []smellCategory{}
	}
	return p, cats, nil
}

func findSmell(cats []smellCategory, id string) *smellDef {
	for i := range cats {
		for j := range cats[i].Smells {
			if cats[i].Smells[j].ID == id {
				return &cats[i].Smells[j]
			}
		}
	}
	return nil
}

func (s *Server) handleSmellCatalog(w http.ResponseWriter, r *http.Request) {
	p, cats, err := loadSmellCatalog()
	if err != nil {
		fail(w, 500, "catalog: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"path": p, "categories": cats})
}

func (s *Server) handleSmellOpen(w http.ResponseWriter, r *http.Request) {
	if !localPost(w, r) {
		return
	}
	p, err := ensureCatalog(smellCatalogFile)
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

// ---------------------------------------------------------------- detection

type smellFinding struct {
	Line    int    `json:"line,omitempty"`
	EndLine int    `json:"end_line,omitempty"`
	Symbol  string `json:"symbol,omitempty"`
	Message string `json:"message"`
}

// smellUnavailable means the detector cannot run here (no tool, no language
// server, no detector for this language). It is reported apart from "no smell".
type smellUnavailable struct{ msg string }

func (e *smellUnavailable) Error() string { return e.msg }

func unavailablef(format string, a ...any) error {
	return &smellUnavailable{fmt.Sprintf(format, a...)}
}

// smellEnv is what a STATIC or LSP detector sees.
type smellEnv struct {
	ctx    context.Context
	srv    *Server
	abs    string
	rel    string
	lang   string // "go", "js", or "" for a language with no detectors
	src    []byte
	params map[string]string
}

func (e *smellEnv) intParam(name string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(e.params[name])); err == nil && v > 0 {
		return v
	}
	return def
}

func smellLanguage(rel string) string {
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".go":
		return "go"
	case ".js", ".mjs", ".cjs", ".jsx":
		return "js"
	}
	return ""
}

var smellLangNames = map[string]string{
	".go": "Go", ".js": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript", ".jsx": "JavaScript (JSX)",
	".ts": "TypeScript", ".tsx": "TypeScript (TSX)", ".py": "Python", ".rs": "Rust", ".java": "Java",
	".c": "C", ".h": "C", ".cc": "C++", ".cpp": "C++", ".rb": "Ruby", ".php": "PHP", ".kt": "Kotlin",
	".swift": "Swift", ".cs": "C#", ".sh": "shell",
}

func smellLanguageName(rel string) string {
	ext := strings.ToLower(filepath.Ext(rel))
	if n, ok := smellLangNames[ext]; ok {
		return n
	}
	if ext == "" {
		return "source"
	}
	return strings.TrimPrefix(ext, ".")
}

type smellResult struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Detector string         `json:"detector"`
	Status   string         `json:"status"` // present, absent, unavailable, error, running
	Summary  string         `json:"summary,omitempty"`
	Findings []smellFinding `json:"findings,omitempty"`
	Job      string         `json:"job,omitempty"`
}

func smellOutcome(res *smellResult, findings []smellFinding, err error, what string) {
	var un *smellUnavailable
	switch {
	case errors.As(err, &un):
		res.Status, res.Summary = "unavailable", un.msg
	case err != nil:
		res.Status, res.Summary = "error", err.Error()
	case len(findings) > 0:
		sort.SliceStable(findings, func(i, j int) bool { return findings[i].Line < findings[j].Line })
		res.Status, res.Findings = "present", findings
		res.Summary = fmt.Sprintf("%d %s found", len(findings), what)
	default:
		res.Status, res.Summary = "absent", "Not found"
	}
}

type smellRequest struct {
	Path   string `json:"path"`
	Smells []struct {
		ID     string            `json:"id"`
		Params map[string]string `json:"params"`
	} `json:"smells"`
}

const smellMaxBody = 1 << 16
const smellMaxFile = 2 << 20

func (s *Server) handleSmellDetect(w http.ResponseWriter, r *http.Request) {
	if !localPost(w, r) {
		return
	}
	var q smellRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, smellMaxBody)).Decode(&q); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	abs, rel, ok := s.safePath(q.Path)
	if !ok || rel == "" {
		fail(w, http.StatusBadRequest, "bad path")
		return
	}
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		fail(w, http.StatusNotFound, "not a file: "+rel)
		return
	}
	if st.Size() > smellMaxFile {
		fail(w, http.StatusRequestEntityTooLarge, "file is too large to analyse")
		return
	}
	src, err := os.ReadFile(abs)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, cats, err := loadSmellCatalog()
	if err != nil {
		fail(w, 500, "catalog: "+err.Error())
		return
	}
	if len(q.Smells) == 0 {
		fail(w, http.StatusBadRequest, "select at least one smell")
		return
	}

	results := make([]smellResult, len(q.Smells))
	var wg sync.WaitGroup
	for i, sel := range q.Smells {
		def := findSmell(cats, sel.ID)
		if def == nil {
			results[i] = smellResult{ID: sel.ID, Name: sel.ID, Status: "error", Summary: "unknown smell"}
			continue
		}
		results[i] = smellResult{ID: def.ID, Name: def.Name, Detector: def.Detector}
		env := &smellEnv{srv: s, abs: abs, rel: rel, lang: smellLanguage(rel), src: src, params: sel.Params}
		if def.Detector == smellLLM {
			s.smellRunLLM(&results[i], def, env)
			continue
		}
		wg.Add(1)
		go func(res *smellResult, def *smellDef, env *smellEnv) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
			defer cancel()
			env.ctx = ctx
			smellRunBuiltin(res, def, env)
		}(&results[i], def, env)
	}
	wg.Wait()
	writeJSON(w, map[string]any{"path": rel, "results": results})
}

// smellRunBuiltin runs the STATIC or LSP detector named by the smell's Key.
func smellRunBuiltin(res *smellResult, def *smellDef, env *smellEnv) {
	defer func() {
		if p := recover(); p != nil {
			res.Status, res.Summary = "error", fmt.Sprintf("detector crashed: %v", p)
		}
	}()
	var findings []smellFinding
	var err error
	switch def.Detector {
	case smellStatic:
		findings, err = runStaticSmell(def.Key, env)
	case smellLSP:
		findings, err = runLSPSmell(def.Key, env)
	}
	smellOutcome(res, findings, err, smellNoun(def.Key))
}

func smellNoun(key string) string {
	switch key {
	case "long-method":
		return "long function(s)"
	case "large-class":
		return "large type(s)"
	case "feature-envy":
		return "envious method(s)"
	case "law-of-demeter":
		return "long chain(s)"
	case "duplicate-code":
		return "duplicated block(s)"
	case "dead-code":
		return "unused symbol(s)"
	}
	return "finding(s)"
}

// ---------------------------------------------------------------- LLM detectors

type smellJob struct {
	res  smellResult
	done bool
}

type smellState struct {
	mu   sync.Mutex
	jobs map[string]*smellJob // by thread id
}

var smellPlaceholder = regexp.MustCompile(`\{(\w+):([^}]*)\}`)

func smellFillParams(text string, params map[string]string) string {
	return smellPlaceholder.ReplaceAllStringFunc(text, func(m string) string {
		g := smellPlaceholder.FindStringSubmatch(m)
		if v := strings.TrimSpace(params[g[1]]); v != "" {
			return v
		}
		return g[2]
	})
}

const smellContract = `

Reply with ONLY one JSON object and nothing else, in exactly this shape:
{"present": true or false, "findings": [{"symbol": "name or empty", "line": 12, "end_line": 40, "message": "one sentence saying what is wrong"}]}
Use "present": false with "findings": [] when the smell is not there. Lines are 1-based line numbers of the file shown above. Do not edit any file.`

const smellMaxPrompt = 200 << 10

func smellPackageFiles(env *smellEnv) string {
	ents, err := os.ReadDir(filepath.Dir(env.abs))
	if err != nil {
		return "(none)"
	}
	dir := filepath.ToSlash(filepath.Dir(env.rel))
	var names []string
	for _, e := range ents {
		if e.IsDir() || e.Name() == filepath.Base(env.rel) || filepath.Ext(e.Name()) != filepath.Ext(env.rel) {
			continue
		}
		if dir == "." {
			names = append(names, e.Name())
		} else {
			names = append(names, dir+"/"+e.Name())
		}
		if len(names) == 40 {
			break
		}
	}
	if len(names) == 0 {
		return "(none)"
	}
	return strings.Join(names, ", ")
}

func smellRenderPrompt(def *smellDef, env *smellEnv) string {
	body := string(env.src)
	if len(body) > smellMaxPrompt {
		body = body[:smellMaxPrompt] + "\n... (file truncated)"
	}
	// {{content}} is substituted last so a file that contains "{{file}}" is left alone.
	text := smellFillParams(def.Prompt, env.params)
	text = strings.NewReplacer(
		"{{file}}", env.rel,
		"{{language}}", smellLanguageName(env.rel),
		"{{package_files}}", smellPackageFiles(env),
	).Replace(text)
	return strings.Replace(text, "{{content}}", numberLines(body), 1) + smellContract
}

// numberLines prefixes each line with its 1-based number so the agent can
// report lines without counting.
func numberLines(s string) string {
	lines := strings.Split(s, "\n")
	var b strings.Builder
	for i, l := range lines {
		fmt.Fprintf(&b, "%d\t%s\n", i+1, l)
	}
	return b.String()
}

func (s *Server) smellRunLLM(res *smellResult, def *smellDef, env *smellEnv) {
	if s.agent == nil || s.threads == nil || s.agent.Name() == "" {
		res.Status, res.Summary = "unavailable", "No coding harness is selected: pick one in the Agent bar, then run Detect again."
		return
	}
	prompt := smellRenderPrompt(def, env)
	title := "Code smell: " + def.Name + " in " + env.rel
	t, err := s.threads.Create("", "", 0, 0, prompt, "", title)
	if err != nil {
		res.Status, res.Summary = "error", err.Error()
		return
	}
	res.Status, res.Summary, res.Job = "running", "Asking the agent...", t.ID
	s.smells.mu.Lock()
	if s.smells.jobs == nil {
		s.smells.jobs = map[string]*smellJob{}
	}
	s.smells.jobs[t.ID] = &smellJob{res: *res}
	s.smells.mu.Unlock()
}

type smellReply struct {
	Present  *bool          `json:"present"`
	Findings []smellFinding `json:"findings"`
}

// parseSmellReply reads the agent's answer against the reply contract.
func parseSmellReply(text string) ([]smellFinding, error) {
	raw, err := prgExtractJSON(text)
	if err != nil {
		return nil, err
	}
	var r smellReply
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, errors.New("the agent's reply is not valid: " + err.Error())
	}
	if r.Present == nil {
		return nil, errors.New(`the agent's reply has no "present" field`)
	}
	if !*r.Present {
		return nil, nil
	}
	if len(r.Findings) == 0 {
		return []smellFinding{{Message: "The agent reports this smell but gave no details."}}, nil
	}
	return r.Findings, nil
}

// handleSmellJob answers one LLM detector: still running, or its settled result.
func (s *Server) handleSmellJob(w http.ResponseWriter, r *http.Request) {
	if s.threads == nil {
		fail(w, http.StatusNotFound, "no agent")
		return
	}
	id := r.URL.Query().Get("id")
	s.smells.mu.Lock()
	job := s.smells.jobs[id]
	s.smells.mu.Unlock()
	if job == nil {
		fail(w, http.StatusNotFound, "unknown job")
		return
	}
	out, running, found := s.prgTurnOutcome(id)
	if !found {
		fail(w, http.StatusNotFound, "the agent thread was deleted")
		return
	}
	s.smells.mu.Lock()
	defer s.smells.mu.Unlock()
	if running && !job.done {
		writeJSON(w, map[string]any{"result": job.res})
		return
	}
	if !job.done {
		job.done = true
		res := job.res
		res.Job = ""
		var findings []smellFinding
		var err error
		if out.Error != "" {
			err = errors.New(out.Error)
		} else {
			findings, err = parseSmellReply(out.Stdout)
		}
		smellOutcome(&res, findings, err, "finding(s)")
		job.res = res
	}
	writeJSON(w, map[string]any{"result": job.res})
}
