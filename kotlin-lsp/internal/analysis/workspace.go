// Package analysis indexes Kotlin files and resolves names.
package analysis

import (
	_ "embed"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/Azedevco/kotlin-lsp/internal/kotlin"
	"github.com/Azedevco/kotlin-lsp/internal/text"
)

//go:embed builtins.kt
var builtinsSrc string

// BuiltinsURI is the pseudo URI of the bundled stdlib stubs.
const BuiltinsURI = "kotlin-builtins:///kotlin/builtins.kt"

// DefaultImports are packages implicitly imported into every Kotlin file.
var DefaultImports = []string{"kotlin", "kotlin.annotation", "kotlin.collections", "kotlin.comparisons",
	"kotlin.io", "kotlin.ranges", "kotlin.sequences", "kotlin.text", "kotlin.jvm", "java.lang"}

// File is an indexed file.
type File struct {
	URI  string
	Doc  *text.Document
	AST  *kotlin.File
	Open bool

	code   []kotlin.Token
	declAt map[int]*kotlin.Decl
}

// Workspace holds all known files.
type Workspace struct {
	mu       sync.RWMutex
	files    map[string]*File
	builtins *File
	gen      int
	idx      *index
}

type index struct {
	gen      int
	types    map[string][]Target // simple name -> class-like declarations (all nesting levels)
	topLevel map[string][]Target // "pkg\x00name" -> top-level declarations
	byName   map[string][]Target // simple name -> all top-level declarations
	exts     map[string][]Target // name -> extension functions/properties
}

// Target is a declaration in a file.
type Target struct {
	Decl *kotlin.Decl
	File *File
}

// New creates a workspace.
func New() *Workspace {
	w := &Workspace{files: map[string]*File{}}
	doc := text.New(BuiltinsURI, 0, builtinsSrc)
	w.builtins = &File{URI: BuiltinsURI, Doc: doc, AST: kotlin.Parse(builtinsSrc, false)}
	return w
}

// IsBuiltin reports whether f is the stdlib stub file.
func (w *Workspace) IsBuiltin(f *File) bool { return f == w.builtins }

// Update sets file contents and reparses.
func (w *Workspace) Update(doc *text.Document, open bool) *File {
	f := &File{URI: doc.URI, Doc: doc, AST: kotlin.Parse(doc.Text, strings.HasSuffix(doc.URI, ".kts")), Open: open}
	w.mu.Lock()
	w.files[doc.URI] = f
	w.gen++
	w.mu.Unlock()
	return f
}

// Close marks a file closed and reloads it from disk (or removes it).
func (w *Workspace) Close(uri string) {
	path := URIToPath(uri)
	data, err := os.ReadFile(path)
	if err != nil {
		w.Remove(uri)
		return
	}
	w.Update(text.New(uri, 0, string(data)), false)
}

// Remove drops a file.
func (w *Workspace) Remove(uri string) {
	w.mu.Lock()
	delete(w.files, uri)
	w.gen++
	w.mu.Unlock()
}

// Get returns a file.
func (w *Workspace) Get(uri string) *File {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if uri == BuiltinsURI {
		return w.builtins
	}
	return w.files[uri]
}

// Files returns all workspace files sorted by URI.
func (w *Workspace) Files() []*File {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := make([]*File, 0, len(w.files))
	for _, f := range w.files {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].URI < out[j].URI })
	return out
}

// skipDirs are directories never scanned.
var skipDirs = map[string]bool{".git": true, "build": true, ".gradle": true, ".idea": true, "out": true,
	"node_modules": true, ".kotlin": true, "target": true}

// LoadDir indexes all .kt/.kts files below root (open files are kept).
func (w *Workspace) LoadDir(root string, limit int) int {
	n := 0
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".kt") && !strings.HasSuffix(path, ".kts") {
			return nil
		}
		if n >= limit {
			return filepath.SkipAll
		}
		uri := PathToURI(path)
		if f := w.Get(uri); f != nil && f.Open {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		w.Update(text.New(uri, 0, string(data)), false)
		n++
		return nil
	})
	return n
}

// PathToURI converts a file path to a file:// URI.
func PathToURI(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + escapePath(p)
}

func escapePath(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c == ' ' || c == '%' || c == '#' || c == '?' {
			b.WriteString("%" + strings.ToUpper(hex2(c)))
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func hex2(c byte) string {
	const h = "0123456789abcdef"
	return string([]byte{h[c>>4], h[c&15]})
}

// URIToPath converts a file:// URI to a path.
func URIToPath(uri string) string {
	p := strings.TrimPrefix(uri, "file://")
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		if p[i] == '%' && i+2 < len(p) {
			if v, ok := unhex(p[i+1 : i+3]); ok {
				b.WriteByte(v)
				i += 2
				continue
			}
		}
		b.WriteByte(p[i])
	}
	s := b.String()
	// windows: /C:/x -> C:/x
	if len(s) > 2 && s[0] == '/' && s[2] == ':' {
		s = s[1:]
	}
	return filepath.FromSlash(s)
}

func unhex(s string) (byte, bool) {
	var v byte
	for i := 0; i < 2; i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			v = v*16 + c - '0'
		case c >= 'a' && c <= 'f':
			v = v*16 + c - 'a' + 10
		case c >= 'A' && c <= 'F':
			v = v*16 + c - 'A' + 10
		default:
			return 0, false
		}
	}
	return v, true
}

// index returns the (lazily rebuilt) global index.
func (w *Workspace) index() *index {
	w.mu.RLock()
	if w.idx != nil && w.idx.gen == w.gen {
		idx := w.idx
		w.mu.RUnlock()
		return idx
	}
	gen := w.gen
	files := make([]*File, 0, len(w.files)+1)
	files = append(files, w.builtins)
	for _, f := range w.files {
		files = append(files, f)
	}
	w.mu.RUnlock()
	sort.Slice(files[1:], func(i, j int) bool { return files[1+i].URI < files[1+j].URI })

	idx := &index{gen: gen, types: map[string][]Target{}, topLevel: map[string][]Target{},
		byName: map[string][]Target{}, exts: map[string][]Target{}}
	for _, f := range files {
		pkg := f.AST.Package
		if f == w.builtins {
			pkg = "kotlin"
		}
		var addTypes func(ds []*kotlin.Decl)
		addTypes = func(ds []*kotlin.Decl) {
			for _, d := range ds {
				if d.Kind == kotlin.KindClass || d.Kind == kotlin.KindInterface || d.Kind == kotlin.KindObject || d.Kind == kotlin.KindTypeAlias {
					if d.Name != "" {
						idx.types[d.Name] = append(idx.types[d.Name], Target{d, f})
					}
					addTypes(d.Children)
				}
			}
		}
		addTypes(f.AST.Decls)
		for _, d := range f.AST.Decls {
			if d.Name == "" || d.Kind == kotlin.KindInit {
				continue
			}
			t := Target{d, f}
			idx.topLevel[pkg+"\x00"+d.Name] = append(idx.topLevel[pkg+"\x00"+d.Name], t)
			idx.byName[d.Name] = append(idx.byName[d.Name], t)
			if d.Receiver != "" {
				idx.exts[d.Name] = append(idx.exts[d.Name], t)
			}
		}
	}
	w.mu.Lock()
	if w.gen == gen {
		w.idx = idx
	}
	w.mu.Unlock()
	return idx
}

// AllTopLevel returns all top-level declarations of the workspace (excluding builtins).
func (w *Workspace) AllTopLevel() []Target {
	idx := w.index()
	var out []Target
	for _, ts := range idx.byName {
		for _, t := range ts {
			if t.File != w.builtins {
				out = append(out, t)
			}
		}
	}
	return out
}

// PackageOf returns the package of f.
func (w *Workspace) PackageOf(f *File) string {
	if f == w.builtins {
		return "kotlin"
	}
	return f.AST.Package
}
