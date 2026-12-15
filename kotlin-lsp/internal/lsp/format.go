package lsp

import (
	"strings"

	"github.com/Azedevco/kotlin-lsp/internal/analysis"
	"github.com/Azedevco/kotlin-lsp/internal/kotlin"
)

// Format re-indents Kotlin source following the Kotlin coding conventions:
// one indent per open bracket line, continuation indent for operator-led
// lines, trailing whitespace removed, at most two consecutive blank lines,
// a single final newline. Contents of multi-line strings are never touched.
func Format(src string, indentUnit string, fromLine, toLine int) string {
	f := kotlin.Parse(src, false)
	lines := splitLines(src)

	// classify lines: verbatim (inside raw string) or comment-continuation
	type lineInfo struct {
		verbatim     bool
		commentStart int // line where an enclosing block comment starts, or -1
	}
	info := make([]lineInfo, len(lines))
	for i := range info {
		info[i].commentStart = -1
	}
	lineStarts := make([]int, len(lines)+1)
	off := 0
	for i, l := range lines {
		lineStarts[i] = off
		off += len(l.text) + len(l.eol)
	}
	lineStarts[len(lines)] = off
	lineOf := func(o int) int {
		lo, hi := 0, len(lines)-1
		for lo < hi {
			m := (lo + hi + 1) / 2
			if lineStarts[m] <= o {
				lo = m
			} else {
				hi = m - 1
			}
		}
		return lo
	}
	var strStack []int
	for _, t := range f.Tokens {
		switch t.Kind {
		case kotlin.StringStart:
			strStack = append(strStack, t.Start)
		case kotlin.StringEnd:
			if n := len(strStack); n > 0 {
				s := strStack[n-1]
				strStack = strStack[:n-1]
				for l := lineOf(s) + 1; l <= lineOf(t.Start); l++ {
					info[l].verbatim = true
				}
			}
		case kotlin.BlockComment, kotlin.DocComment:
			sl, el := lineOf(t.Start), lineOf(t.End)
			for l := sl + 1; l <= el; l++ {
				info[l].commentStart = sl
			}
		}
	}

	// bracket depth at the start of each line, counted by distinct opening lines
	type open struct{ line int }
	var stack []open
	depthAt := make([]int, len(lines))
	leadClose := make([]int, len(lines))
	codeToks := make([][]kotlin.Token, len(lines))
	for _, t := range f.Tokens {
		if t.Kind == kotlin.Newline || t.IsComment() {
			continue
		}
		l := lineOf(t.Start)
		codeToks[l] = append(codeToks[l], t)
	}
	distinct := func() int {
		n := 0
		last := -1
		for _, o := range stack {
			if o.line != last {
				n++
				last = o.line
			}
		}
		return n
	}
	for l := range lines {
		// leading closers reduce this line's indent
		lc := 0
		for _, t := range codeToks[l] {
			if t.Kind == kotlin.RBrace || t.Kind == kotlin.RParen || t.Kind == kotlin.RBracket || t.Kind == kotlin.TemplateEnd {
				lc++
				continue
			}
			break
		}
		leadClose[l] = lc
		tmp := stack
		if lc > len(tmp) {
			lc = len(tmp)
		}
		stack = stack[:len(stack)-lc]
		depthAt[l] = distinct()
		stack = tmp
		for _, t := range codeToks[l] {
			switch t.Kind {
			case kotlin.LBrace, kotlin.LParen, kotlin.LBracket, kotlin.TemplateStart:
				stack = append(stack, open{l})
			case kotlin.RBrace, kotlin.RParen, kotlin.RBracket, kotlin.TemplateEnd:
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			}
		}
	}

	var b strings.Builder
	blank := 0
	var prevCode kotlin.Token
	prevCodeLine := -1
	for i, l := range lines {
		inRange := i >= fromLine && i <= toLine
		text := l.text
		if info[i].verbatim || !inRange {
			b.WriteString(text + l.eol)
			if len(codeToks[i]) > 0 {
				prevCode = codeToks[i][len(codeToks[i])-1]
				prevCodeLine = i
			}
			blank = 0
			continue
		}
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			blank++
			if blank > 2 {
				continue
			}
			b.WriteString(l.eol)
			continue
		}
		blank = 0
		var indent string
		if cs := info[i].commentStart; cs >= 0 {
			// continuation of a block comment: align `*` with the comment opener
			base := leadingWS(lines[cs].text)
			if cs >= fromLine && cs <= toLine {
				base = strings.Repeat(indentUnit, depthAt[cs]+contIndent(codeToks, cs, prevCodeAt(codeToks, cs)))
			}
			if strings.HasPrefix(trimmed, "*") {
				indent = base + " "
			} else {
				indent = leadingWS(text)
			}
		} else {
			level := depthAt[i]
			if len(codeToks[i]) > 0 && prevCodeLine >= 0 {
				first := codeToks[i][0]
				if isContinuation(first, prevCode) && leadClose[i] == 0 {
					level++
				}
			}
			indent = strings.Repeat(indentUnit, level)
		}
		b.WriteString(indent + strings.TrimRight(trimmed, " \t") + l.eol)
		if len(codeToks[i]) > 0 {
			prevCode = codeToks[i][len(codeToks[i])-1]
			prevCodeLine = i
		}
	}
	out := b.String()
	if toLine >= len(lines)-1 {
		out = strings.TrimRight(out, "\r\n \t") + "\n"
		if strings.Contains(src, "\r\n") {
			out = strings.TrimRight(out, "\n") + "\r\n"
		}
	}
	return out
}

func prevCodeAt(codeToks [][]kotlin.Token, line int) kotlin.Token {
	for l := line - 1; l >= 0; l-- {
		if n := len(codeToks[l]); n > 0 {
			return codeToks[l][n-1]
		}
	}
	return kotlin.Token{}
}

func contIndent(codeToks [][]kotlin.Token, line int, prev kotlin.Token) int {
	if len(codeToks[line]) > 0 && isContinuation(codeToks[line][0], prev) {
		return 1
	}
	return 0
}

// isContinuation reports whether a line starting with first continues the previous line.
func isContinuation(first, prev kotlin.Token) bool {
	if first.Kind == kotlin.Op {
		switch first.Text {
		case ".", "?.", "?:", "&&", "||", "+", "-", "*", "/", "%", "::", "..", "..<", ":", "=", "->":
			return true
		}
	}
	if first.Kind == kotlin.Keyword && (first.Text == "as" || first.Text == "as?" || first.Text == "is") {
		return true
	}
	if first.Is("where") || first.Is("by") {
		return true
	}
	if prev.Kind == kotlin.Op {
		switch prev.Text {
		case "=", "+", "-", "*", "/", "%", "&&", "||", "?:", ".", "?.", "->", ":", "+=", "-=", "==", "!=", "<", ">", "<=", ">=":
			if prev.Text == "->" || prev.Text == ">" || prev.Text == "<" {
				return false // when-branch arrows and generics
			}
			return true
		}
	}
	return false
}

type line struct{ text, eol string }

func splitLines(s string) []line {
	var out []line
	for len(s) > 0 {
		i := strings.IndexAny(s, "\r\n")
		if i < 0 {
			out = append(out, line{s, ""})
			break
		}
		eol := s[i : i+1]
		if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
			eol = "\r\n"
		}
		out = append(out, line{s[:i], eol})
		s = s[i+len(eol):]
	}
	if len(out) == 0 {
		out = append(out, line{"", ""})
	}
	return out
}

func leadingWS(s string) string {
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

func indentUnit(o FormattingOptions) string {
	if !o.InsertSpaces && o.TabSize > 0 {
		return "\t"
	}
	n := o.TabSize
	if n <= 0 {
		n = 4
	}
	return strings.Repeat(" ", n)
}

func fullEdit(f *analysis.File, newText string) []TextEdit {
	if newText == f.Doc.Text {
		return []TextEdit{}
	}
	return []TextEdit{{Range: f.Doc.Range(0, len(f.Doc.Text)), NewText: newText}}
}

func (s *Server) formatting(p DocumentFormattingParams) []TextEdit {
	f := s.file(p.TextDocument.URI)
	if f == nil {
		return []TextEdit{}
	}
	return fullEdit(f, Format(f.Doc.Text, indentUnit(p.Options), 0, 1<<30))
}

func (s *Server) rangeFormatting(p DocumentRangeFormattingParams) []TextEdit {
	f := s.file(p.TextDocument.URI)
	if f == nil {
		return []TextEdit{}
	}
	return fullEdit(f, Format(f.Doc.Text, indentUnit(p.Options), p.Range.Start.Line, p.Range.End.Line))
}
