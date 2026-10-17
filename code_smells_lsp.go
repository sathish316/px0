package main

import (
	"fmt"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// LSP code smell detectors. They ask the language server what it knows, so the
// answer is as good as the server's index: no server, no verdict.

var lspDetectors = map[string]map[string]func(*smellEnv) ([]smellFinding, error){
	"dead-code": {"go": goDeadCode, "js": jsDeadCode},
}

// lspInstallHint is what to tell the user when a language has no server.
var lspInstallHint = map[string]string{
	"go": "Install gopls: go install golang.org/x/tools/gopls@latest",
	"js": "Install it with: npm install -g typescript typescript-language-server",
}

func runLSPSmell(key string, env *smellEnv) ([]smellFinding, error) {
	byLang, ok := lspDetectors[key]
	if !ok {
		return nil, unavailablef("No built-in detector named %q.", key)
	}
	fn, ok := byLang[env.lang]
	if !ok {
		return nil, unavailablef("No detector for this file type yet; Go and JavaScript are supported.")
	}
	if env.srv == nil || env.srv.lsp == nil || !env.srv.lsp.Enabled() {
		return nil, unavailablef("Language server support is off (px0 was started with -no-lsp).")
	}
	state, server := env.srv.lsp.State(env.rel)
	switch state {
	case lspOff, lspFailed:
		msg := "No language server is running for this file type."
		if server != "" {
			msg = server + " is not available (" + string(state) + ")."
		}
		return nil, unavailablef("%s %s, then reopen the file and run Detect again.", msg, lspInstallHint[env.lang])
	}
	out, err := fn(env)
	if err != nil && strings.Contains(err.Error(), "initialize failed") {
		return nil, unavailablef("The language server could not start (%s). %s, then run Detect again.", strings.TrimSpace(err.Error()), lspInstallHint[env.lang])
	}
	return out, err
}

// deadCandidate is a top-level symbol worth asking the server about.
type deadCandidate struct {
	name string
	line int
	col  int // UTF-16 column of the name
}

const deadMaxSymbols = 300

// lspDeadCode asks for the references of each candidate and reports those whose
// only reference is their own declaration.
func lspDeadCode(env *smellEnv, skip func(Symbol) bool) ([]smellFinding, error) {
	syms, err := env.srv.lsp.Symbols(env.ctx, env.abs, env.rel)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(env.src), "\n")
	var cands []deadCandidate
	for _, sy := range syms {
		if sy.Indent != 0 || sy.Line < 1 || sy.Line > len(lines) || skip(sy) {
			continue
		}
		switch sy.Kind {
		case "func", "class", "var", "const", "struct", "interface", "type", "enum":
		default:
			continue
		}
		name := sy.Name
		idx := strings.Index(lines[sy.Line-1], name)
		if idx < 0 {
			continue
		}
		col := len(utf16.Encode([]rune(lines[sy.Line-1][:idx])))
		cands = append(cands, deadCandidate{name: name, line: sy.Line, col: col})
		if len(cands) == deadMaxSymbols {
			break
		}
	}

	var (
		mu       sync.Mutex
		findings []smellFinding
		firstErr error
		wg       sync.WaitGroup
		sem      = make(chan struct{}, 4)
	)
	for _, c := range cands {
		wg.Add(1)
		sem <- struct{}{}
		go func(c deadCandidate) {
			defer wg.Done()
			defer func() { <-sem }()
			hits, err := env.srv.lsp.References(env.ctx, env.abs, env.rel, c.line, c.col)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return
			}
			for _, h := range hits {
				if h.Path != env.rel || h.Line != c.line {
					return
				}
			}
			findings = append(findings, smellFinding{Line: c.line, Symbol: c.name,
				Message: fmt.Sprintf("%s is never referenced", c.name)})
		}(c)
	}
	wg.Wait()
	if firstErr != nil && len(findings) == 0 {
		return nil, firstErr
	}
	return findings, nil
}

func goDeadCode(env *smellEnv) ([]smellFinding, error) {
	return lspDeadCode(env, func(s Symbol) bool {
		r, _ := utf8.DecodeRuneInString(s.Name)
		switch {
		case s.Kind == "method": // may satisfy an interface the server cannot see
			return true
		case unicode.IsUpper(r): // part of the package's API
			return true
		case s.Name == "main" || s.Name == "init" || s.Name == "_":
			return true
		}
		return false
	})
}

func jsDeadCode(env *smellEnv) ([]smellFinding, error) {
	return lspDeadCode(env, func(s Symbol) bool {
		return s.Name == "default" || strings.ContainsAny(s.Name, " ./<>")
	})
}
