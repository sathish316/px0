package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// STATIC code smell detectors. Each smell has one method per language; they
// parse the file in-process (go/parser for Go, a small scanner for JavaScript,
// code_smells_js.go), so they need no external tool, run in milliseconds and
// never call a model.
//
// A detector that does depend on a command-line analyser says so with a
// staticSpec: the dispatcher checks the tool is on PATH first and, when it is
// not, answers "unavailable" with the install hint instead of "no smell".

// staticSpec registers one smell's detector for one language.
type staticSpec struct {
	run     func(*smellEnv) ([]smellFinding, error)
	tool    string // executable that must be on PATH; empty for in-process detectors
	install string // how to install it, shown when it is missing
}

// staticDetectors is keyed by smell key, then language.
var staticDetectors = map[string]map[string]staticSpec{
	"long-method":    {"go": {run: goLongMethod}, "js": {run: jsLongMethod}},
	"large-class":    {"go": {run: goLargeClass}, "js": {run: jsLargeClass}},
	"feature-envy":   {"go": {run: goFeatureEnvy}, "js": {run: jsFeatureEnvy}},
	"law-of-demeter": {"go": {run: goLawOfDemeter}, "js": {run: jsLawOfDemeter}},
	"duplicate-code": {"go": {run: goDuplicateCode}, "js": {run: jsDuplicateCode}},
}

func runStaticSmell(key string, env *smellEnv) ([]smellFinding, error) {
	byLang, ok := staticDetectors[key]
	if !ok {
		return nil, unavailablef("No built-in detector named %q.", key)
	}
	spec, ok := byLang[env.lang]
	if !ok {
		return nil, unavailablef("No detector for this file type yet; Go and JavaScript are supported.")
	}
	if err := spec.needTool(); err != nil {
		return nil, err
	}
	return spec.run(env)
}

func (sp staticSpec) needTool() error {
	if sp.tool == "" {
		return nil
	}
	if _, err := exec.LookPath(sp.tool); err != nil {
		return unavailablef("%s is not installed. Install it %s, then run Detect again.", sp.tool, sp.install)
	}
	return nil
}

// ---------------------------------------------------------------- shared model

// smFunc is one function or method body, reduced to what the detectors need.
type smFunc struct {
	Name       string
	Line, End  int
	Complexity int
	Method     bool           // has its own receiver (Go) or sits in a class body (JS)
	Own        int            // member accesses on the receiver / this
	Foreign    map[string]int // member accesses on other local objects
}

// smType is a class or struct.
type smType struct {
	Name      string
	Line, End int
	Fields    int
	Methods   int
}

// smChain is one member-access chain.
type smChain struct {
	Line int
	Text string
	Hops int
}

// smTok is one normalized token: names and literals are folded so that
// copies with different names still look alike.
type smTok struct {
	Norm string
	Line int
}

type smModel struct {
	Funcs  []smFunc
	Types  []smType
	Chains []smChain
	Toks   []smTok
}

func (m *smModel) longMethod(env *smellEnv) []smellFinding {
	maxLines, maxCx := env.intParam("max_lines", 50), env.intParam("max_complexity", 15)
	var out []smellFinding
	for _, f := range m.Funcs {
		n := f.End - f.Line + 1
		var why []string
		if n > maxLines {
			why = append(why, fmt.Sprintf("%d lines (limit %d)", n, maxLines))
		}
		if f.Complexity > maxCx {
			why = append(why, fmt.Sprintf("complexity %d (limit %d)", f.Complexity, maxCx))
		}
		if len(why) > 0 {
			out = append(out, smellFinding{Line: f.Line, EndLine: f.End, Symbol: f.Name,
				Message: f.Name + " is " + strings.Join(why, " and ")})
		}
	}
	return out
}

func (m *smModel) largeClass(env *smellEnv) []smellFinding {
	maxF, maxM := env.intParam("max_fields", 15), env.intParam("max_methods", 20)
	var out []smellFinding
	for _, t := range m.Types {
		var why []string
		if t.Fields > maxF {
			why = append(why, fmt.Sprintf("%d fields (limit %d)", t.Fields, maxF))
		}
		if t.Methods > maxM {
			why = append(why, fmt.Sprintf("%d methods (limit %d)", t.Methods, maxM))
		}
		if len(why) > 0 {
			out = append(out, smellFinding{Line: t.Line, EndLine: t.End, Symbol: t.Name,
				Message: t.Name + " has " + strings.Join(why, " and ")})
		}
	}
	return out
}

func (m *smModel) featureEnvy(env *smellEnv) []smellFinding {
	minForeign := env.intParam("min_foreign", 4)
	var out []smellFinding
	for _, f := range m.Funcs {
		if !f.Method {
			continue
		}
		names := make([]string, 0, len(f.Foreign))
		for n := range f.Foreign {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if c := f.Foreign[n]; c >= minForeign && c > 2*f.Own {
				out = append(out, smellFinding{Line: f.Line, EndLine: f.End, Symbol: f.Name,
					Message: fmt.Sprintf("%s uses members of %s %d times but its own only %d times", f.Name, n, c, f.Own)})
				break
			}
		}
	}
	return out
}

func (m *smModel) lawOfDemeter(env *smellEnv) []smellFinding {
	maxChain := env.intParam("max_chain", 3)
	var out []smellFinding
	for _, c := range m.Chains {
		if c.Hops > maxChain {
			out = append(out, smellFinding{Line: c.Line, Message: fmt.Sprintf("%d hops (limit %d): %s", c.Hops, maxChain, c.Text)})
		}
	}
	return out
}

// duplicates finds runs of at least min_tokens identical normalized tokens that
// occur twice or more in the file. Each later copy is reported once, pointing
// back at the first.
func (m *smModel) duplicates(env *smellEnv) []smellFinding {
	n := env.intParam("min_tokens", 60)
	toks := m.Toks
	if len(toks) < 2*n {
		return nil
	}
	const base = 1000003
	var pow uint64 = 1
	for i := 0; i < n-1; i++ {
		pow *= base
	}
	word := make([]uint64, len(toks))
	ids := map[string]uint64{}
	for i, t := range toks {
		id, ok := ids[t.Norm]
		if !ok {
			id = uint64(len(ids) + 1)
			ids[t.Norm] = id
		}
		word[i] = id
	}
	same := func(a, b int) bool {
		for k := 0; k < n; k++ {
			if word[a+k] != word[b+k] {
				return false
			}
		}
		return true
	}
	type run struct{ a, b, lastB int }
	first := map[uint64]int{}
	open := map[int]*run{} // by distance between the two copies
	var runs []*run
	var h uint64
	for i := 0; i < len(word); i++ {
		if i >= n {
			h -= word[i-n] * pow
		}
		h = h*base + word[i]
		if i < n-1 {
			continue
		}
		start := i - n + 1
		j, seen := first[h]
		if !seen {
			first[h] = start
			continue
		}
		d := start - j
		if d < n || !same(j, start) {
			continue
		}
		if r := open[d]; r != nil && r.lastB == start-1 {
			r.lastB = start
			continue
		}
		r := &run{a: j, b: start, lastB: start}
		open[d] = r
		runs = append(runs, r)
	}
	var out []smellFinding
	for _, r := range runs {
		// Back-to-back copies keep matching into each other; stop the first copy before the second.
		size := min(r.lastB-r.b+n, r.b-r.a)
		aEnd, bEnd := r.a+size-1, r.b+size-1
		a1, a2, b1, b2 := toks[r.a].Line, toks[aEnd].Line, toks[r.b].Line, toks[bEnd].Line
		if b2-b1 < 2 || (a1 <= b2 && b1 <= a2) || periodic(toks[r.a:aEnd+1]) {
			continue
		}
		if k := len(out) - 1; k >= 0 && b1 <= out[k].EndLine {
			continue // inside the previous finding
		}
		out = append(out, smellFinding{Line: b1, EndLine: b2,
			Message: fmt.Sprintf("Lines %d-%d repeat lines %d-%d (%d tokens)", b1, b2, a1, a2, size)})
	}
	return out
}

// periodic reports whether a block is one short pattern repeated, such as a
// table of near-identical registration calls: not worth extracting.
func periodic(t []smTok) bool {
	for p := 1; p <= len(t)/3; p++ {
		ok := true
		for k := 0; k+p < len(t) && ok; k++ {
			ok = t[k].Norm == t[k+p].Norm
		}
		if ok {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- Go

func goParse(env *smellEnv) (*token.FileSet, *ast.File, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, env.rel, env.src, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot parse %s: %v", env.rel, err)
	}
	return fset, f, nil
}

// goModel builds the shared model. Struct method counts cover the whole
// package directory, since Go spreads a type's methods over many files.
func goModel(env *smellEnv, wantPackageMethods bool) (*smModel, error) {
	fset, file, err := goParse(env)
	if err != nil {
		return nil, err
	}
	m := &smModel{}
	line := func(p token.Pos) int { return fset.Position(p).Line }
	pkgs := map[string]bool{}
	for _, im := range file.Imports {
		name := ""
		if im.Name != nil {
			name = im.Name.Name
		} else {
			p := strings.Trim(im.Path.Value, `"`)
			name = p[strings.LastIndex(p, "/")+1:]
		}
		pkgs[name] = true
	}

	methodCount := map[string]int{}
	if wantPackageMethods {
		goCountMethods(env, file, methodCount)
	}

	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Body == nil {
				continue
			}
			m.Funcs = append(m.Funcs, goFunc(d, line, pkgs))
		case *ast.GenDecl:
			for _, sp := range d.Specs {
				ts, ok := sp.(*ast.TypeSpec)
				if !ok {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				fields := 0
				for _, f := range st.Fields.List {
					if len(f.Names) == 0 {
						fields++
					}
					fields += len(f.Names)
				}
				m.Types = append(m.Types, smType{Name: ts.Name.Name, Line: line(ts.Pos()), End: line(ts.End()),
					Fields: fields, Methods: methodCount[ts.Name.Name]})
			}
		}
	}
	m.Chains = goChains(file, env.src, fset, pkgs)
	m.Toks = goTokens(env.src)
	return m, nil
}

func goRecvType(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return ""
	}
	t := d.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

func goCountMethods(env *smellEnv, self *ast.File, into map[string]int) {
	count := func(f *ast.File) {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				if t := goRecvType(fd); t != "" {
					into[t]++
				}
			}
		}
	}
	count(self)
	ents, err := os.ReadDir(filepath.Dir(env.abs))
	if err != nil {
		return
	}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") || n == filepath.Base(env.abs) {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(filepath.Dir(env.abs), n), nil, parser.SkipObjectResolution)
		if err == nil && f.Name.Name == self.Name.Name {
			count(f)
		}
	}
}

func goFunc(d *ast.FuncDecl, line func(token.Pos) int, pkgs map[string]bool) smFunc {
	name := d.Name.Name
	recv, recvName := goRecvType(d), ""
	if recv != "" {
		name = recv + "." + name
		if n := d.Recv.List[0].Names; len(n) > 0 {
			recvName = n[0].Name
		}
	}
	f := smFunc{Name: name, Line: line(d.Pos()), End: line(d.End()), Complexity: 1,
		Method: recvName != "" && recvName != "_", Foreign: map[string]int{}}

	locals := map[string]bool{}
	addFields := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, p := range fl.List {
			for _, n := range p.Names {
				locals[n.Name] = true
			}
		}
	}
	addFields(d.Type.Params)
	addFields(d.Type.Results)
	ast.Inspect(d.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, l := range x.Lhs {
					if id, ok := l.(*ast.Ident); ok {
						locals[id.Name] = true
					}
				}
			}
		case *ast.RangeStmt:
			if x.Tok == token.DEFINE {
				for _, e := range []ast.Expr{x.Key, x.Value} {
					if id, ok := e.(*ast.Ident); ok {
						locals[id.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range x.Names {
				locals[id.Name] = true
			}
		}
		return true
	})
	delete(locals, recvName)

	ast.Inspect(d.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			f.Complexity++
		case *ast.CaseClause:
			if x.List != nil {
				f.Complexity++
			}
		case *ast.CommClause:
			if x.Comm != nil {
				f.Complexity++
			}
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				f.Complexity++
			}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				switch {
				case f.Method && id.Name == recvName:
					f.Own++
				case locals[id.Name] && !pkgs[id.Name]:
					f.Foreign[id.Name]++
				}
			}
		}
		return true
	})
	return f
}

// goChains lists the member-access chains. A chain is counted once, from its
// outermost call; the package qualifier of pkg.Func(...) is not a hop.
func goChains(file *ast.File, src []byte, fset *token.FileSet, pkgs map[string]bool) []smChain {
	inner := map[ast.Node]bool{}
	var out []smChain
	ast.Inspect(file, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok || inner[n] {
			return true
		}
		switch e.(type) {
		case *ast.SelectorExpr, *ast.CallExpr:
		default:
			return true
		}
		hops := 0
		cur := e
		for {
			switch x := cur.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && pkgs[id.Name] {
					goto done
				}
				hops++
				inner[x.X] = true
				cur = x.X
				continue
			case *ast.CallExpr:
				inner[x.Fun] = true
				cur = x.Fun
				continue
			case *ast.IndexExpr:
				inner[x.X] = true
				cur = x.X
				continue
			case *ast.ParenExpr:
				inner[x.X] = true
				cur = x.X
				continue
			}
			break
		}
	done:
		if hops > 1 {
			a, b := fset.Position(e.Pos()).Offset, fset.Position(e.End()).Offset
			txt := string(src[a:b])
			if i := strings.IndexByte(txt, '\n'); i >= 0 {
				txt = txt[:i] + "..."
			}
			if len(txt) > 70 {
				txt = txt[:70] + "..."
			}
			out = append(out, smChain{Line: fset.Position(e.Pos()).Line, Text: txt, Hops: hops})
		}
		return true
	})
	return out
}

func goTokens(src []byte) []smTok {
	var s scanner.Scanner
	fset := token.NewFileSet()
	f := fset.AddFile("", fset.Base(), len(src))
	s.Init(f, src, nil, 0)
	var out []smTok
	inImport, depth := false, 0
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return out
		}
		// Import lists look alike in every file and say nothing about duplication.
		if tok == token.IMPORT {
			inImport, depth = true, 0
			continue
		}
		if inImport {
			switch tok {
			case token.LPAREN:
				depth++
			case token.RPAREN:
				depth--
			}
			if tok == token.SEMICOLON && depth <= 0 {
				inImport = false
			}
			continue
		}
		var norm string
		switch {
		case tok == token.IDENT:
			norm = "I"
		case tok.IsLiteral():
			norm = "L"
		case tok == token.SEMICOLON && lit == "\n":
			continue
		default:
			norm = tok.String()
		}
		out = append(out, smTok{Norm: norm, Line: f.Line(pos)})
	}
}

func goLongMethod(env *smellEnv) ([]smellFinding, error) {
	m, err := goModel(env, false)
	if err != nil {
		return nil, err
	}
	return m.longMethod(env), nil
}

func goLargeClass(env *smellEnv) ([]smellFinding, error) {
	m, err := goModel(env, true)
	if err != nil {
		return nil, err
	}
	return m.largeClass(env), nil
}

func goFeatureEnvy(env *smellEnv) ([]smellFinding, error) {
	m, err := goModel(env, false)
	if err != nil {
		return nil, err
	}
	return m.featureEnvy(env), nil
}

func goLawOfDemeter(env *smellEnv) ([]smellFinding, error) {
	m, err := goModel(env, false)
	if err != nil {
		return nil, err
	}
	return m.lawOfDemeter(env), nil
}

func goDuplicateCode(env *smellEnv) ([]smellFinding, error) {
	m, err := goModel(env, false)
	if err != nil {
		return nil, err
	}
	return m.duplicates(env), nil
}
