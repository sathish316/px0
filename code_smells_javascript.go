package main

import (
	"strings"
)

// A small JavaScript scanner for the STATIC smell detectors. It is not a full
// parser: it tokenizes (strings, template literals, regexes and comments are
// skipped correctly), matches brackets, and finds functions, classes and
// member-access chains from the token stream. That is enough for size,
// coupling and duplication metrics, and it runs in microseconds.

type jsTok struct {
	K    byte // 'i' name or keyword, 'n' number, 's' string or template, 'r' regex, 'p' punctuation
	T    string
	Line int
}

var jsKeywords = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`break case catch class const continue debugger default delete do else export extends
		finally for function if import in instanceof let new return super switch this throw try typeof var void while with
		yield await async static get set of null true false undefined`) {
		jsKeywords[k] = true
	}
}

// Words after which a "/" starts a regex rather than dividing.
var jsRegexAfter = map[string]bool{
	"return": true, "typeof": true, "instanceof": true, "in": true, "of": true, "new": true, "delete": true,
	"void": true, "throw": true, "case": true, "do": true, "else": true, "yield": true, "await": true,
}

var jsPuncts = []string{
	">>>=", "...", "===", "!==", "**=", "<<=", ">>=", ">>>", "&&=", "||=", "??=",
	"=>", "?.", "??", "&&", "||", "==", "!=", "<=", ">=", "++", "--", "+=", "-=", "*=", "/=", "%=",
	"&=", "|=", "^=", "<<", ">>", "**",
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || c == '#' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func isIdentPart(c byte) bool { return isIdentStart(c) || c >= '0' && c <= '9' }

func jsTokenize(src []byte) []jsTok {
	var toks []jsTok
	line, i, n := 1, 0, len(src)
	add := func(k byte, t string, ln int) { toks = append(toks, jsTok{k, t, ln}) }
	regexOK := func() bool {
		if len(toks) == 0 {
			return true
		}
		t := toks[len(toks)-1]
		switch t.K {
		case 'n', 's', 'r':
			return false
		case 'i':
			return jsRegexAfter[t.T]
		}
		return t.T != ")" && t.T != "]" && t.T != "}"
	}
	// skipTemplate moves past a template literal that starts at src[i] == '`'.
	var skipTemplate func()
	skipTemplate = func() {
		i++
		for i < n && src[i] != '`' {
			switch {
			case src[i] == '\\':
				i++
			case src[i] == '$' && i+1 < n && src[i+1] == '{':
				i += 2
				depth := 1
				for i < n && depth > 0 {
					switch src[i] {
					case '{':
						depth++
					case '}':
						depth--
					case '`':
						skipTemplate()
						continue
					case '\n':
						line++
					}
					i++
				}
				continue
			}
			if i < n && src[i] == '\n' {
				line++
			}
			i++
		}
		i++
	}
	for i < n {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < n && src[i+1] == '/':
			for i < n && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < n && src[i+1] == '*':
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				if src[i] == '\n' {
					line++
				}
				i++
			}
			i += 2
		case c == '"' || c == '\'':
			start, ln := i, line
			i++
			for i < n && src[i] != c && src[i] != '\n' {
				if src[i] == '\\' {
					i++
				}
				i++
			}
			i++
			if i > n {
				i = n
			}
			add('s', string(src[start:i]), ln)
		case c == '`':
			start, ln := i, line
			skipTemplate()
			if i > n {
				i = n
			}
			add('s', string(src[start:i]), ln)
		case c == '/' && regexOK():
			start := i
			i++
			inClass := false
			for i < n && src[i] != '\n' && (src[i] != '/' || inClass) {
				switch src[i] {
				case '\\':
					i++
				case '[':
					inClass = true
				case ']':
					inClass = false
				}
				i++
			}
			i++
			for i < n && isIdentPart(src[i]) {
				i++
			}
			if i > n {
				i = n
			}
			add('r', string(src[start:i]), line)
		case isIdentStart(c):
			start := i
			for i < n && isIdentPart(src[i]) {
				i++
			}
			add('i', string(src[start:i]), line)
		case c >= '0' && c <= '9' || c == '.' && i+1 < n && src[i+1] >= '0' && src[i+1] <= '9':
			start := i
			for i < n && (isIdentPart(src[i]) || src[i] == '.') {
				i++
			}
			add('n', string(src[start:i]), line)
		default:
			t := string(c)
			for _, p := range jsPuncts {
				if strings.HasPrefix(string(src[i:min(i+4, n)]), p) {
					t = p
					break
				}
			}
			i += len(t)
			add('p', t, line)
		}
	}
	return toks
}

// jsMatches pairs every bracket with its partner; unmatched ones map to -1.
func jsMatches(toks []jsTok) []int {
	match := make([]int, len(toks))
	var stack []int
	for i, t := range toks {
		match[i] = -1
		if t.K != 'p' {
			continue
		}
		switch t.T {
		case "(", "[", "{":
			stack = append(stack, i)
		case ")", "]", "}":
			if len(stack) > 0 {
				j := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				match[i], match[j] = j, i
			}
		}
	}
	return match
}

var jsNotMethod = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true, "function": true, "return": true,
	"with": true, "else": true, "do": true, "try": true, "finally": true, "typeof": true, "await": true,
	"new": true, "throw": true, "super": true, "import": true, "export": true, "delete": true, "void": true,
}

var jsFluent = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`map filter reduce reduceRight forEach join slice concat split trim trimStart trimEnd
		replace replaceAll then catch finally flat flatMap sort reverse toString toLowerCase toUpperCase padStart
		padEnd startsWith endsWith includes keys values entries at find some every indexOf toFixed`) {
		jsFluent[k] = true
	}
}

// jsModel builds the shared smell model from the token stream.
func jsModel(src []byte) *smModel {
	toks := jsTokenize(src)
	match := jsMatches(toks)
	m := &smModel{}
	at := func(i int) jsTok {
		if i < 0 || i >= len(toks) {
			return jsTok{}
		}
		return toks[i]
	}
	isP := func(i int, s string) bool { t := at(i); return t.K == 'p' && t.T == s }

	// Class bodies first, so methods can be told from calls.
	type class struct {
		name        string
		open, close int
	}
	var classes []class
	for i, t := range toks {
		if t.K != 'i' || t.T != "class" || isP(i-1, ".") {
			continue
		}
		name := ""
		if nt := at(i + 1); nt.K == 'i' && nt.T != "extends" {
			name = nt.T
		} else if isP(i-1, "=") && at(i-2).K == 'i' {
			name = at(i - 2).T
		}
		j := i + 1
		for j < len(toks) && !isP(j, "{") {
			if isP(j, "(") && match[j] > j {
				j = match[j]
			}
			j++
		}
		if j < len(toks) && match[j] > j {
			classes = append(classes, class{name, j, match[j]})
		}
	}
	classOf := func(i int) *class {
		var best *class
		for k := range classes {
			c := &classes[k]
			if i > c.open && i < c.close && (best == nil || c.open > best.open) {
				best = c
			}
		}
		return best
	}

	addFunc := func(name string, start, paramOpen, bodyOpen int, method bool) {
		bodyClose := match[bodyOpen]
		if bodyClose < 0 {
			return
		}
		f := smFunc{Name: name, Line: toks[start].Line, End: toks[bodyClose].Line, Complexity: 1,
			Method: method, Foreign: map[string]int{}}
		locals := map[string]bool{}
		if paramOpen >= 0 && match[paramOpen] > paramOpen {
			for k := paramOpen + 1; k < match[paramOpen]; k++ {
				if t := toks[k]; t.K == 'i' && !jsKeywords[t.T] && !isP(k-1, ".") {
					locals[t.T] = true
				}
			}
		}
		for k := bodyOpen + 1; k < bodyClose; k++ {
			t := toks[k]
			switch t.K {
			case 'i':
				switch t.T {
				case "if", "for", "while", "case", "catch":
					f.Complexity++
				case "const", "let", "var":
					if nt := at(k + 1); nt.K == 'i' && !jsKeywords[nt.T] {
						locals[nt.T] = true
					}
				case "this":
					if isP(k+1, ".") || isP(k+1, "?.") {
						f.Own++
					}
				}
			case 'p':
				if t.T == "&&" || t.T == "||" || t.T == "??" || t.T == "?" {
					f.Complexity++
				}
			}
		}
		for k := bodyOpen + 1; k < bodyClose; k++ {
			if t := toks[k]; t.K == 'i' && locals[t.T] && !isP(k-1, ".") && (isP(k+1, ".") || isP(k+1, "?.")) && at(k+2).K == 'i' {
				f.Foreign[t.T]++
			}
		}
		m.Funcs = append(m.Funcs, f)
	}

	nameBefore := func(i int) string { // the name a function expression at token i is bound to
		if isP(i-1, "=") && at(i-2).K == 'i' {
			return at(i - 2).T
		}
		if isP(i-1, ":") && at(i-2).K == 'i' {
			return at(i - 2).T
		}
		return "(anonymous)"
	}

	for i, t := range toks {
		switch {
		case t.K == 'i' && t.T == "function" && !isP(i-1, "."):
			j := i + 1
			if isP(j, "*") {
				j++
			}
			name := ""
			if at(j).K == 'i' {
				name = at(j).T
				j++
			}
			if !isP(j, "(") || match[j] < 0 || !isP(match[j]+1, "{") {
				continue
			}
			if name == "" {
				name = nameBefore(i)
			}
			start := i
			if at(i-1).T == "async" {
				start = i - 1
			}
			addFunc(name, start, j, match[j]+1, false)

		case t.K == 'p' && t.T == "=>" && isP(i+1, "{"):
			po, name := -1, "(anonymous)"
			if isP(i-1, ")") && match[i-1] >= 0 {
				po = match[i-1]
			} else if at(i-1).K == 'i' {
				po = i - 1
			}
			start := i
			if po >= 0 {
				start = po
				name = nameBefore(po)
				if at(po-1).T == "async" {
					start = po - 1
					name = nameBefore(po - 1)
				}
			}
			addFunc(name, start, po, i+1, false)

		case t.K == 'i' && !jsKeywords[t.T] && !jsNotMethod[t.T] && isP(i+1, "(") && match[i+1] > 0 && isP(match[i+1]+1, "{"):
			prev := at(i - 1)
			okPrev := i == 0 || prev.K == 'p' && (prev.T == "{" || prev.T == "}" || prev.T == "," || prev.T == ";" || prev.T == "*") ||
				prev.K == 'i' && (prev.T == "static" || prev.T == "async" || prev.T == "get" || prev.T == "set")
			if !okPrev {
				continue
			}
			c := classOf(i)
			name := t.T
			if c != nil && c.name != "" {
				name = c.name + "." + t.T
			}
			start := i
			for start > 0 && at(start-1).K == 'i' && (at(start-1).T == "static" || at(start-1).T == "async" || at(start-1).T == "get" || at(start-1).T == "set") {
				start--
			}
			addFunc(name, start, i+1, match[i+1]+1, c != nil)
		}
	}

	// Classes: members at the first level of the body.
	for _, c := range classes {
		ty := smType{Name: c.name, Line: toks[c.open].Line, End: toks[c.close].Line}
		if ty.Name == "" {
			ty.Name = "(anonymous class)"
		}
		fields := map[string]bool{}
		for i := c.open + 1; i < c.close; {
			t := toks[i]
			if t.K == 'p' && (t.T == "{" || t.T == "(" || t.T == "[") && match[i] > i {
				i = match[i] + 1
				continue
			}
			if t.K == 'i' && !jsKeywords[t.T] && isP(i+1, "(") && match[i+1] > 0 && isP(match[i+1]+1, "{") {
				ty.Methods++
			}
			if t.K == 'i' && !jsKeywords[t.T] && (isP(i+1, "=") || isP(i+1, ";")) && (isP(i-1, "}") || isP(i-1, ";") || isP(i-1, "{") || at(i-1).T == "static") {
				fields[t.T] = true
			}
			i++
		}
		for i := c.open + 1; i < c.close; i++ {
			if at(i).T == "this" && isP(i+1, ".") && at(i+2).K == 'i' && isP(i+3, "=") {
				fields[at(i+2).T] = true
			}
		}
		ty.Fields = len(fields)
		m.Types = append(m.Types, ty)
	}

	// Chains.
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.K != 'i' || isP(i-1, ".") || isP(i-1, "?.") {
			continue
		}
		hops, j := 0, i+1
		for j < len(toks) {
			switch {
			case (isP(j, ".") || isP(j, "?.")) && at(j+1).K == 'i':
				if !jsFluent[at(j+1).T] {
					hops++
				}
				j += 2
			case (isP(j, "(") || isP(j, "[")) && match[j] > j:
				j = match[j] + 1
			default:
				goto end
			}
		}
	end:
		if hops > 1 {
			var b strings.Builder
			for k := i; k < j && b.Len() < 70; k++ {
				b.WriteString(toks[k].T)
			}
			txt := b.String()
			if len(txt) > 70 {
				txt = txt[:70] + "..."
			}
			m.Chains = append(m.Chains, smChain{Line: t.Line, Text: txt, Hops: hops})
		}
	}

	// Duplicate-code tokens.
	inImport := false
	for k, t := range toks {
		// Import lists look alike in every file and say nothing about duplication.
		if t.K == 'i' && t.T == "import" && !isP(k+1, "(") && !isP(k+1, ".") {
			inImport = true
		}
		if inImport {
			if t.K == 's' && (isP(k+1, ";") || at(k+1).Line > t.Line || k+1 >= len(toks)) {
				inImport = false
			}
			continue
		}
		norm := t.T
		switch {
		case t.K == 'n' || t.K == 's' || t.K == 'r':
			norm = "L"
		case t.K == 'i' && !jsKeywords[t.T]:
			norm = "I"
		}
		m.Toks = append(m.Toks, smTok{Norm: norm, Line: t.Line})
	}
	return m
}

func jsLongMethod(env *smellEnv) ([]smellFinding, error) {
	return jsModel(env.src).longMethod(env), nil
}
func jsLargeClass(env *smellEnv) ([]smellFinding, error) {
	return jsModel(env.src).largeClass(env), nil
}
func jsFeatureEnvy(env *smellEnv) ([]smellFinding, error) {
	return jsModel(env.src).featureEnvy(env), nil
}
func jsLawOfDemeter(env *smellEnv) ([]smellFinding, error) {
	return jsModel(env.src).lawOfDemeter(env), nil
}
func jsDuplicateCode(env *smellEnv) ([]smellFinding, error) {
	return jsModel(env.src).duplicates(env), nil
}
