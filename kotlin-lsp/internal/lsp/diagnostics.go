package lsp

import (
	"sort"
	"strings"

	"github.com/Azedevco/kotlin-lsp/internal/analysis"
	"github.com/Azedevco/kotlin-lsp/internal/kotlin"
)

// operator convention names that may be used implicitly (by, +, [], destructuring, ...).
var implicitOperators = map[string]bool{
	"getValue": true, "setValue": true, "provideDelegate": true, "invoke": true, "plus": true, "minus": true,
	"times": true, "div": true, "rem": true, "get": true, "set": true, "contains": true, "iterator": true,
	"next": true, "hasNext": true, "compareTo": true, "equals": true, "rangeTo": true, "rangeUntil": true,
	"plusAssign": true, "minusAssign": true, "unaryMinus": true, "unaryPlus": true, "not": true, "inc": true, "dec": true,
	"component1": true, "component2": true, "component3": true, "component4": true, "component5": true,
}

func (s *Server) diagnostics(f *analysis.File) []Diagnostic {
	out := []Diagnostic{}
	doc := f.Doc
	for _, e := range f.AST.Errors {
		sev := SevError
		if e.Warning {
			sev = SevWarning
		}
		end := e.End
		if end <= e.Start {
			end = e.Start
		}
		out = append(out, Diagnostic{Range: doc.Range(e.Start, end), Severity: sev, Source: "kotlin", Message: e.Msg, Code: "SYNTAX"})
	}
	// semantic checks are noisy on broken files; still run them, they are conservative
	out = append(out, s.importDiagnostics(f)...)
	out = append(out, s.redeclarations(f)...)
	out = append(out, s.localDiagnostics(f)...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Range.Start, out[j].Range.Start
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Character < b.Character
	})
	return out
}

func (s *Server) importDiagnostics(f *analysis.File) []Diagnostic {
	var out []Diagnostic
	used := map[string]bool{}
	inImport := func(off int) bool {
		for _, im := range f.AST.Imports {
			if off >= im.Start && off < im.End {
				return true
			}
		}
		return false
	}
	for _, t := range f.AST.Tokens {
		switch t.Kind {
		case kotlin.Ident:
			if !inImport(t.Start) {
				used[strings.Trim(t.Text, "`")] = true
			}
		case kotlin.TemplateShort:
			used[strings.Trim(strings.TrimLeft(t.Text, "$"), "`")] = true
		case kotlin.DocComment:
			// KDoc links: [Name]
			txt := t.Text
			for {
				i := strings.IndexByte(txt, '[')
				if i < 0 {
					break
				}
				j := strings.IndexByte(txt[i:], ']')
				if j < 0 {
					break
				}
				ref := txt[i+1 : i+j]
				if k := strings.IndexByte(ref, '.'); k >= 0 {
					ref = ref[:k]
				}
				used[ref] = true
				txt = txt[i+j:]
			}
		}
	}
	seen := map[string]bool{}
	for _, im := range f.AST.Imports {
		r := f.Doc.Range(im.Start, im.End)
		key := im.Path + " as " + im.Alias
		if im.Star {
			key += ".*"
		}
		if seen[key] {
			out = append(out, Diagnostic{Range: r, Severity: SevWarning, Source: "kotlin", Code: "DUPLICATE_IMPORT",
				Message: "Duplicate import '" + im.Path + "'", Tags: []int{TagUnnecessary}})
			continue
		}
		seen[key] = true
		if im.Star || im.Path == "" {
			continue
		}
		name := im.Name()
		if !used[name] && !implicitOperators[name] {
			out = append(out, Diagnostic{Range: r, Severity: SevWarning, Source: "kotlin", Code: "UNUSED_IMPORT",
				Message: "Unused import directive '" + im.Path + "'", Tags: []int{TagUnnecessary}})
		}
	}
	return out
}

// paramTypes builds an overload key: type parameters are replaced by their bounds.
func paramTypes(d *kotlin.Decl) string {
	subst := func(t string) string {
		for _, tp := range d.TypeParams {
			if strings.TrimSuffix(t, "?") == tp.Name {
				if tp.Type != "" {
					return tp.Type
				}
				return "Any?"
			}
		}
		return strings.ReplaceAll(t, " ", "")
	}
	var parts []string
	for _, p := range d.Params {
		t := subst(p.Type)
		if p.HasModifier("vararg") {
			t = "vararg " + t
		}
		parts = append(parts, t)
	}
	return subst(d.Receiver) + "|" + strings.Join(parts, ",")
}

func hasAnnotation(d *kotlin.Decl, name string) bool {
	for _, a := range d.Annotations {
		if strings.HasPrefix(a, "@"+name) || strings.Contains(a, ":"+name) {
			return true
		}
	}
	return false
}

func (s *Server) redeclarations(f *analysis.File) []Diagnostic {
	var out []Diagnostic
	check := func(ds []*kotlin.Decl) {
		props := map[string]*kotlin.Decl{}
		types := map[string]*kotlin.Decl{}
		funs := map[string]*kotlin.Decl{}
		for _, d := range ds {
			if d.Name == "" || d.Implicit {
				continue
			}
			var prev *kotlin.Decl
			var msg string
			switch {
			case d.Kind == kotlin.KindProperty && d.Receiver == "":
				prev, msg = props[d.Name], "Conflicting declarations: "
				props[d.Name] = d
			case analysis.IsClassLike(d) || d.Kind == kotlin.KindTypeAlias:
				if d.Kind == kotlin.KindEnumEntry {
					prev, msg = types[d.Name], "Redeclaration: "
				} else {
					prev, msg = types[d.Name], "Redeclaration: "
				}
				types[d.Name] = d
			case d.Kind == kotlin.KindFunction:
				key := d.Name + "\x00" + paramTypes(d)
				prev, msg = funs[key], "Conflicting overloads: "
				funs[key] = d
			}
			if prev != nil && (hasAnnotation(prev, "JvmName") || hasAnnotation(d, "JvmName") ||
				hasAnnotation(prev, "Deprecated") || hasAnnotation(d, "Deprecated")) {
				prev = nil // platform-renamed or hidden overloads are legal
			}
			if prev != nil && !prev.HasModifier("expect") && !d.HasModifier("expect") &&
				!prev.HasModifier("actual") && !d.HasModifier("actual") {
				for _, x := range []*kotlin.Decl{prev, d} {
					out = append(out, Diagnostic{Range: f.Doc.Range(x.NameStart, x.NameEnd), Severity: SevError,
						Source: "kotlin", Code: "REDECLARATION", Message: msg + x.Signature()})
				}
			}
		}
	}
	check(f.AST.Decls)
	f.AST.Walk(func(d *kotlin.Decl) bool {
		if analysis.IsClassLike(d) {
			// constructor `val` params appear as children; dedupe identical pointers
			uniq := make([]*kotlin.Decl, 0, len(d.Children))
			seen := map[*kotlin.Decl]bool{}
			for _, c := range d.Children {
				if !seen[c] {
					seen[c] = true
					uniq = append(uniq, c)
				}
			}
			check(uniq)
		}
		return true
	})
	return out
}

// localDiagnostics: val reassignment and unused local variables.
func (s *Server) localDiagnostics(f *analysis.File) []Diagnostic {
	var out []Diagnostic
	r := s.ws.NewResolver()
	code := f.Code()
	usedLocals := map[*kotlin.Decl]bool{}
	for j, t := range code {
		if t.Kind != kotlin.Ident && t.Kind != kotlin.TemplateShort {
			continue
		}
		if t.Kind == kotlin.Ident && f.DeclAtName(t.Start) != nil {
			continue
		}
		name := strings.Trim(strings.TrimLeft(t.Text, "$"), "`")
		// cheap pre-filter: only resolve identifiers that might be locals
		var targets []analysis.Target
		if !analysis.IsQualified(code, j) {
			targets = r.Lookup(f, t.Start, name)
		}
		for _, tg := range targets {
			if tg.File == f {
				usedLocals[tg.Decl] = true
			}
		}
		// assignment to val: x = ..., x += ...
		if j+1 < len(code) && code[j+1].Kind == kotlin.Op && code[j+1].Text == "=" && !analysis.IsQualified(code, j) {
			if j > 0 && (code[j-1].Kind == kotlin.LParen || code[j-1].Text == ",") && code[j+1].Text == "=" {
				continue // named argument
			}
			for _, tg := range targets {
				d := tg.Decl
				reassignable := d.IsVar
				isVal := false
				switch d.Kind {
				case kotlin.KindLocalVariable:
					isVal = !d.IsVar && d.Initializer != ""
				case kotlin.KindParameter:
					isVal = d.Parent != nil && (d.Parent.Kind == kotlin.KindFunction || d.Parent.Kind == kotlin.KindConstructor)
				case kotlin.KindLambdaParam:
					isVal = true
				}
				if isVal && !reassignable {
					out = append(out, Diagnostic{Range: f.Doc.Range(t.Start, t.End), Severity: SevError, Source: "kotlin",
						Code: "VAL_REASSIGNMENT", Message: "'val' cannot be reassigned."})
				}
				break
			}
		}
	}
	f.AST.Walk(func(d *kotlin.Decl) bool {
		for _, l := range d.Locals {
			if l.Kind != kotlin.KindLocalVariable || l.Implicit || l.Name == "_" || usedLocals[l] || l.NameEnd <= l.NameStart || l.Delegated {
				continue
			}
			if strings.HasPrefix(l.Initializer, "for:") || strings.HasPrefix(l.Initializer, "catch:") {
				continue // loop variables and catch parameters are often intentionally unused
			}
			kind := "Variable"
			out = append(out, Diagnostic{Range: f.Doc.Range(l.NameStart, l.NameEnd), Severity: SevWarning, Source: "kotlin",
				Code: "UNUSED_VARIABLE", Message: kind + " '" + l.Name + "' is never used", Tags: []int{TagUnnecessary}})
		}
		return true
	})
	return out
}

func isAssignOp(s string) bool {
	switch s {
	case "=", "+=", "-=", "*=", "/=", "%=":
		return true
	}
	return false
}
