package lsp

import (
	"sort"
	"strings"

	"github.com/Azedevco/kotlin-lsp/internal/analysis"
	"github.com/Azedevco/kotlin-lsp/internal/kotlin"
)

func (s *Server) codeAction(p CodeActionParams) []CodeAction {
	f := s.file(p.TextDocument.URI)
	out := []CodeAction{}
	if f == nil {
		return out
	}
	uri := f.URI
	single := func(edits ...TextEdit) *WorkspaceEdit {
		return &WorkspaceEdit{Changes: map[string][]TextEdit{uri: edits}}
	}
	for _, d := range p.Context.Diagnostics {
		switch d.Code {
		case "UNUSED_IMPORT", "DUPLICATE_IMPORT":
			start := f.Doc.Offset(d.Range.Start)
			end := f.Doc.Offset(d.Range.End)
			// remove the whole line including the newline
			ls := f.Doc.LineStart(d.Range.Start.Line)
			le := f.Doc.LineStart(d.Range.End.Line + 1)
			if strings.TrimSpace(f.Doc.Text[ls:start]) == "" && strings.TrimSpace(f.Doc.Text[end:min(le, len(f.Doc.Text))]) == "" {
				start, end = ls, le
			}
			out = append(out, CodeAction{Title: "Remove unused import", Kind: "quickfix", IsPreferred: true,
				Diagnostics: []Diagnostic{d}, Edit: single(TextEdit{Range: f.Doc.Range(start, end)})})
		case "VAL_REASSIGNMENT":
			r := s.ws.NewResolver()
			_, ts := r.ResolveAt(f, f.Doc.Offset(d.Range.Start))
			for _, t := range ts {
				if t.File != f {
					continue
				}
				kw := t.Decl.SigStart
				if kw >= 0 && strings.HasPrefix(f.Doc.Text[kw:], "val") {
					out = append(out, CodeAction{Title: "Change 'val' to 'var'", Kind: "quickfix", IsPreferred: true,
						Diagnostics: []Diagnostic{d}, Edit: single(TextEdit{Range: f.Doc.Range(kw, kw+3), NewText: "var"})})
				}
				break
			}
		case "UNUSED_VARIABLE":
			start := f.Doc.Offset(d.Range.Start)
			name := f.Doc.Text[start:f.Doc.Offset(d.Range.End)]
			out = append(out, CodeAction{Title: "Rename to _", Kind: "quickfix",
				Diagnostics: []Diagnostic{d}, Edit: single(TextEdit{Range: d.Range, NewText: "_"})})
			_ = name
		}
	}
	// import an unresolved name under the cursor
	off := f.Doc.Offset(p.Range.Start)
	r := s.ws.NewResolver()
	if tok, ts := r.ResolveAt(f, off); tok.Kind == kotlin.Ident && len(ts) == 0 {
		name := strings.Trim(tok.Text, "`")
		var cands []analysis.Target
		for _, t := range r.TypesNamedPrefix(name) {
			if t.Decl.Name == name {
				cands = append(cands, t)
			}
		}
		for _, t := range r.TopLevelNamedPrefix(name) {
			if t.Decl.Name == name {
				cands = append(cands, t)
			}
		}
		for _, t := range cands {
			if e := s.autoImport(f, t); e != nil {
				out = append(out, CodeAction{Title: "Import '" + r.QualifiedName(t) + "'", Kind: "quickfix", Edit: single(e...)})
			}
		}
	}
	if edits := s.organizeImports(f); edits != nil {
		out = append(out, CodeAction{Title: "Organize imports", Kind: "source.organizeImports", Edit: single(edits...)})
	}
	return out
}

// organizeImports sorts imports and drops unused/duplicate ones.
func (s *Server) organizeImports(f *analysis.File) []TextEdit {
	ims := f.AST.Imports
	if len(ims) == 0 {
		return nil
	}
	unused := map[int]bool{}
	for _, d := range s.importDiagnostics(f) {
		unused[f.Doc.Offset(d.Range.Start)] = true
	}
	var keep []string
	seen := map[string]bool{}
	for _, im := range ims {
		if unused[im.Start] {
			continue
		}
		line := strings.TrimSpace(f.Doc.Text[im.Start:im.End])
		line = strings.TrimSuffix(line, ";")
		if seen[line] {
			continue
		}
		seen[line] = true
		keep = append(keep, line)
	}
	sort.Slice(keep, func(i, j int) bool {
		// java/javax/kotlin last, alias imports at the end, per IntelliJ defaults
		ki, kj := importGroup(keep[i]), importGroup(keep[j])
		if ki != kj {
			return ki < kj
		}
		return keep[i] < keep[j]
	})
	start := ims[0].Start
	end := ims[len(ims)-1].End
	newText := strings.Join(keep, "\n")
	if newText == f.Doc.Text[start:end] {
		return nil
	}
	if newText == "" {
		// also eat the trailing newline
		if end < len(f.Doc.Text) && f.Doc.Text[end] == '\n' {
			end++
		}
	}
	return []TextEdit{{Range: f.Doc.Range(start, end), NewText: newText}}
}

func importGroup(line string) int {
	p := strings.TrimPrefix(line, "import ")
	switch {
	case strings.Contains(p, " as "):
		return 3
	case strings.HasPrefix(p, "java.") || strings.HasPrefix(p, "javax.") || strings.HasPrefix(p, "kotlin.") && !strings.HasPrefix(p, "kotlinx."):
		return 2
	}
	return 1
}
