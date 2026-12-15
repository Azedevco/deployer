package lsp

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/Azedevco/kotlin-lsp/internal/analysis"
	"github.com/Azedevco/kotlin-lsp/internal/text"
)

var sevNames = map[int]string{SevError: "error", SevWarning: "warning", SevInfo: "info", SevHint: "hint"}

// CheckFiles prints diagnostics for files (directories are scanned recursively).
// Returns 1 if any error was found.
func CheckFiles(paths []string, out io.Writer) int {
	s := NewServer(nil, io.Discard, log.New(io.Discard, "", 0))
	var files []*analysis.File
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			fmt.Fprintln(out, err)
			return 2
		}
		if st.IsDir() {
			s.ws.LoadDir(p, 1<<30)
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintln(out, err)
			return 2
		}
		abs, _ := filepath.Abs(p)
		files = append(files, s.ws.Update(text.New(analysis.PathToURI(abs), 0, string(data)), false))
	}
	if len(files) == 0 {
		files = s.ws.Files()
	}
	code := 0
	for _, f := range files {
		path := analysis.URIToPath(f.URI)
		if wd, err := os.Getwd(); err != nil {
		} else if rel, err := filepath.Rel(wd, path); err == nil {
			path = rel
		}
		for _, d := range s.diagnostics(f) {
			fmt.Fprintf(out, "%s:%d:%d: %s: %s [%s]\n", path, d.Range.Start.Line+1, d.Range.Start.Character+1,
				sevNames[d.Severity], d.Message, d.Code)
			if d.Severity == SevError {
				code = 1
			}
		}
	}
	return code
}

// FormatFiles formats files in place.
func FormatFiles(paths []string, errOut io.Writer) int {
	code := 0
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintln(errOut, err)
			code = 2
			continue
		}
		out := Format(string(data), "    ", 0, 1<<30)
		if out != string(data) {
			if err := os.WriteFile(p, []byte(out), 0o644); err != nil {
				fmt.Fprintln(errOut, err)
				code = 2
			}
		}
	}
	return code
}
