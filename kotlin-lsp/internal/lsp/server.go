// Package lsp implements the Language Server Protocol for Kotlin.
package lsp

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"runtime/debug"
	"strings"

	"github.com/Azedevco/kotlin-lsp/internal/analysis"
	"github.com/Azedevco/kotlin-lsp/internal/jsonrpc"
	"github.com/Azedevco/kotlin-lsp/internal/text"
)

// Version of the server.
const Version = "0.1.0"

// KotlinVersion is the Kotlin language version whose syntax the server targets.
const KotlinVersion = "2.3"

// Server is a Kotlin language server.
type Server struct {
	conn        *jsonrpc.Conn
	ws          *analysis.Workspace
	initialized bool
	shutdown    bool
	roots       []string
	snippets    bool
	logger      *log.Logger
	maxFiles    int
}

// NewServer creates a server speaking over r/w.
func NewServer(r io.Reader, w io.Writer, logger *log.Logger) *Server {
	return &Server{conn: jsonrpc.NewConn(r, w), ws: analysis.New(), logger: logger, maxFiles: 20000}
}

// Run serves until exit. It returns the process exit code.
func (s *Server) Run() int {
	for {
		msg, err := s.conn.Read()
		if err != nil {
			if err == io.EOF || strings.Contains(err.Error(), "EOF") {
				if s.shutdown {
					return 0
				}
				return 1
			}
			s.logger.Printf("read error: %v", err)
			return 1
		}
		if msg.Error != nil && msg.Method == "" && msg.ID == nil {
			s.logger.Printf("bad message: %v", msg.Error)
			continue
		}
		if msg.Method == "exit" {
			if s.shutdown {
				return 0
			}
			return 1
		}
		s.handle(msg)
	}
}

func (s *Server) handle(msg *jsonrpc.Message) {
	if msg.Method == "" {
		return // response to a server request; ignored
	}
	defer func() {
		if r := recover(); r != nil {
			s.logger.Printf("panic in %s: %v\n%s", msg.Method, r, debug.Stack())
			if msg.IsRequest() {
				s.conn.Reply(msg.ID, nil, &jsonrpc.Error{Code: jsonrpc.InternalError, Message: fmt.Sprint(r)})
			}
		}
	}()
	if !s.initialized && msg.Method != "initialize" {
		if msg.IsRequest() {
			s.conn.Reply(msg.ID, nil, &jsonrpc.Error{Code: jsonrpc.ServerNotInitialized, Message: "server not initialized"})
		}
		return
	}
	if s.shutdown && msg.IsRequest() {
		s.conn.Reply(msg.ID, nil, &jsonrpc.Error{Code: jsonrpc.InvalidRequest, Message: "server is shutting down"})
		return
	}
	result, rpcErr := s.dispatch(msg.Method, msg.Params)
	if msg.IsRequest() {
		s.conn.Reply(msg.ID, result, rpcErr)
	}
}

func decode[T any](raw json.RawMessage) (T, *jsonrpc.Error) {
	var v T
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &v); err != nil {
			return v, &jsonrpc.Error{Code: jsonrpc.InvalidParams, Message: err.Error()}
		}
	}
	return v, nil
}

func call[T any, R any](raw json.RawMessage, fn func(T) R) (any, *jsonrpc.Error) {
	p, err := decode[T](raw)
	if err != nil {
		return nil, err
	}
	return fn(p), nil
}

func (s *Server) dispatch(method string, raw json.RawMessage) (any, *jsonrpc.Error) {
	switch method {
	case "initialize":
		return call(raw, s.initialize)
	case "initialized":
		s.loadWorkspace()
		return nil, nil
	case "shutdown":
		s.shutdown = true
		return nil, nil
	case "$/cancelRequest", "$/setTrace", "workspace/didChangeConfiguration":
		return nil, nil
	case "textDocument/didOpen":
		p, err := decode[DidOpenParams](raw)
		if err == nil {
			f := s.ws.Update(text.New(p.TextDocument.URI, p.TextDocument.Version, p.TextDocument.Text), true)
			s.publishDiagnostics(f)
		}
		return nil, nil
	case "textDocument/didChange":
		p, err := decode[DidChangeParams](raw)
		if err == nil {
			if f := s.ws.Get(p.TextDocument.URI); f != nil {
				doc := f.Doc.Apply(p.TextDocument.Version, p.ContentChanges)
				nf := s.ws.Update(doc, true)
				s.publishDiagnostics(nf)
			}
		}
		return nil, nil
	case "textDocument/didSave":
		p, err := decode[DidSaveParams](raw)
		if err == nil && p.Text != nil {
			if f := s.ws.Get(p.TextDocument.URI); f != nil {
				s.ws.Update(text.New(f.URI, f.Doc.Version, *p.Text), true)
			}
		}
		s.refreshOpenDiagnostics()
		return nil, nil
	case "textDocument/didClose":
		p, err := decode[DidCloseParams](raw)
		if err == nil {
			s.ws.Close(p.TextDocument.URI)
			s.conn.Notify("textDocument/publishDiagnostics", PublishDiagnosticsParams{URI: p.TextDocument.URI, Diagnostics: []Diagnostic{}})
		}
		return nil, nil
	case "workspace/didChangeWatchedFiles":
		p, err := decode[DidChangeWatchedFilesParams](raw)
		if err == nil {
			for _, c := range p.Changes {
				if f := s.ws.Get(c.URI); f != nil && f.Open {
					continue
				}
				if c.Type == 3 {
					s.ws.Remove(c.URI)
				} else {
					s.ws.Close(c.URI) // reload from disk
				}
			}
			s.refreshOpenDiagnostics()
		}
		return nil, nil
	case "textDocument/hover":
		return call(raw, s.hover)
	case "textDocument/definition", "textDocument/declaration":
		return call(raw, s.definition)
	case "textDocument/typeDefinition":
		return call(raw, s.typeDefinition)
	case "textDocument/implementation":
		return call(raw, s.implementation)
	case "textDocument/references":
		return call(raw, s.references)
	case "textDocument/documentHighlight":
		return call(raw, s.documentHighlight)
	case "textDocument/prepareRename":
		return call(raw, s.prepareRename)
	case "textDocument/rename":
		p, err := decode[RenameParams](raw)
		if err != nil {
			return nil, err
		}
		return s.rename(p)
	case "textDocument/completion":
		return call(raw, s.completion)
	case "completionItem/resolve":
		return call(raw, func(c CompletionItem) CompletionItem { return c })
	case "textDocument/signatureHelp":
		return call(raw, s.signatureHelp)
	case "textDocument/documentSymbol":
		return call(raw, s.documentSymbol)
	case "workspace/symbol":
		return call(raw, s.workspaceSymbol)
	case "textDocument/foldingRange":
		return call(raw, s.foldingRange)
	case "textDocument/semanticTokens/full":
		return call(raw, s.semanticTokens)
	case "textDocument/formatting":
		return call(raw, s.formatting)
	case "textDocument/rangeFormatting":
		return call(raw, s.rangeFormatting)
	case "textDocument/codeAction":
		return call(raw, s.codeAction)
	case "textDocument/inlayHint":
		return call(raw, s.inlayHint)
	}
	if strings.HasPrefix(method, "$/") {
		return nil, nil
	}
	return nil, &jsonrpc.Error{Code: jsonrpc.MethodNotFound, Message: "method not found: " + method}
}

func (s *Server) initialize(p InitializeParams) any {
	s.initialized = true
	s.snippets = p.Capabilities.TextDocument.Completion.CompletionItem.SnippetSupport
	for _, wf := range p.WorkspaceFolders {
		s.roots = append(s.roots, analysis.URIToPath(wf.URI))
	}
	if len(s.roots) == 0 {
		if p.RootURI != "" {
			s.roots = append(s.roots, analysis.URIToPath(p.RootURI))
		} else if p.RootPath != "" {
			s.roots = append(s.roots, p.RootPath)
		}
	}
	return map[string]any{
		"serverInfo": map[string]any{"name": "kotlin-lsp-go", "version": Version + " (Kotlin " + KotlinVersion + ")"},
		"capabilities": map[string]any{
			"positionEncoding": "utf-16",
			"textDocumentSync": map[string]any{
				"openClose": true,
				"change":    2, // incremental
				"save":      map[string]any{"includeText": false},
			},
			"hoverProvider":             true,
			"definitionProvider":        true,
			"declarationProvider":       true,
			"typeDefinitionProvider":    true,
			"implementationProvider":    true,
			"referencesProvider":        true,
			"documentHighlightProvider": true,
			"renameProvider":            map[string]any{"prepareProvider": true},
			"completionProvider": map[string]any{
				"triggerCharacters": []string{".", ":", "@", "$"},
				"resolveProvider":   false,
			},
			"signatureHelpProvider": map[string]any{
				"triggerCharacters":   []string{"(", ","},
				"retriggerCharacters": []string{","},
			},
			"documentSymbolProvider":          true,
			"workspaceSymbolProvider":         true,
			"foldingRangeProvider":            true,
			"documentFormattingProvider":      true,
			"documentRangeFormattingProvider": true,
			"codeActionProvider": map[string]any{
				"codeActionKinds": []string{"quickfix", "source.organizeImports"},
			},
			"inlayHintProvider": true,
			"semanticTokensProvider": map[string]any{
				"legend": map[string]any{"tokenTypes": semanticTypes, "tokenModifiers": semanticModifiers},
				"full":   true,
			},
		},
	}
}

func (s *Server) loadWorkspace() {
	total := 0
	for _, root := range s.roots {
		total += s.ws.LoadDir(root, s.maxFiles-total)
	}
	s.logger.Printf("indexed %d Kotlin files", total)
	s.refreshOpenDiagnostics()
}

func (s *Server) refreshOpenDiagnostics() {
	for _, f := range s.ws.Files() {
		if f.Open {
			s.publishDiagnostics(f)
		}
	}
}

func (s *Server) publishDiagnostics(f *analysis.File) {
	diags := s.diagnostics(f)
	v := f.Doc.Version
	s.conn.Notify("textDocument/publishDiagnostics", PublishDiagnosticsParams{URI: f.URI, Version: &v, Diagnostics: diags})
}

func (s *Server) file(uri string) *analysis.File {
	return s.ws.Get(uri)
}
