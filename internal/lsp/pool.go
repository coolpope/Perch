package lsp

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Pool keeps the running servers of one project.
type Pool struct {
	root string

	mu            sync.Mutex
	clients       map[string]*poolEntry
	closed        bool
	onDiagnostics func(path string, diagnostics []Diagnostic)

	starts atomic.Uint64
}

type poolEntry struct {
	client   *Client
	lastUsed time.Time
}

// NewPool returns a pool for the project at root with no servers running.
func NewPool(root string) *Pool {
	return &Pool{root: root, clients: map[string]*poolEntry{}}
}

// OnDiagnostics registers a handler invoked whenever any server in this pool
// publishes diagnostics for a file.
func (p *Pool) OnDiagnostics(fn func(path string, diagnostics []Diagnostic)) {
	p.mu.Lock()
	p.onDiagnostics = fn
	for _, entry := range p.clients {
		entry.client.SetDiagnosticsHandler(fn)
	}
	p.mu.Unlock()
}

// IsRunning reports whether a language server for file is currently alive.
func (p *Pool) IsRunning(server Server, file string) bool {
	root, _, err := p.serverPaths(file, server.RootMarkers)
	if err != nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	entry := p.clients[clientKey(server, root)]
	return !p.closed && entry != nil && entry.client.Alive()
}

// StartServer starts the server for document on explicit user request and
// syncs document so diagnostics and hovers become available immediately.
func (p *Pool) StartServer(ctx context.Context, server Server, document Document) error {
	client, file, err := p.client(ctx, server, document.Path)
	if err != nil {
		return err
	}
	document.Path = file
	return client.Sync(document)
}

// SyncIfRunning pushes document updates only when its server is already alive.
func (p *Pool) SyncIfRunning(server Server, document Document) (bool, error) {
	root, file, err := p.serverPaths(document.Path, server.RootMarkers)
	if err != nil {
		return false, err
	}
	client, running := p.runningClient(server, root)
	if !running {
		return false, nil
	}
	document.Path = file
	return true, client.Sync(document)
}

// DidCloseIfRunning informs an already-running server that a document closed.
func (p *Pool) DidCloseIfRunning(server Server, file string) {
	root, resolved, err := p.serverPaths(file, server.RootMarkers)
	if err != nil {
		return
	}
	client, running := p.runningClient(server, root)
	if !running {
		return
	}
	_ = client.DidClose(resolved)
}

// Completion asks the file's server for completions, starting it if needed.
func (p *Pool) Completion(ctx context.Context, server Server, document Document, position Position) ([]CompletionItem, error) {
	client, file, err := p.client(ctx, server, document.Path)
	if err != nil {
		return nil, err
	}
	document.Path = file
	return client.Completion(ctx, document, position)
}

// CompletionIfRunning asks for completions only when the server is already running.
func (p *Pool) CompletionIfRunning(ctx context.Context, server Server, document Document, position Position) ([]CompletionItem, bool, error) {
	root, file, err := p.serverPaths(document.Path, server.RootMarkers)
	if err != nil {
		return nil, false, err
	}
	client, running := p.runningClient(server, root)
	if !running {
		return nil, false, nil
	}
	document.Path = file
	items, err := client.Completion(ctx, document, position)
	return items, true, err
}

// Definition asks the file's server where a symbol is defined, starting the
// server when it is not running.
func (p *Pool) Definition(ctx context.Context, server Server, document Document, position Position) ([]Location, error) {
	client, file, err := p.client(ctx, server, document.Path)
	if err != nil {
		return nil, err
	}
	document.Path = file
	return client.Definition(ctx, document, position)
}

// DocumentSymbols asks the file's server for its symbols, starting the server
// when it is not running.
func (p *Pool) DocumentSymbols(ctx context.Context, server Server, document Document) ([]Symbol, error) {
	client, file, err := p.client(ctx, server, document.Path)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	document.Path = file
	return client.DocumentSymbols(ctx, document)
}

// DocumentSymbolsIfRunning asks for the file's symbols without starting a
// server. It reports whether it found a running server, even if the request fails.
func (p *Pool) DocumentSymbolsIfRunning(ctx context.Context, server Server, document Document) ([]Symbol, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	root, file, err := p.serverPaths(document.Path, server.RootMarkers)
	if err != nil {
		return nil, false, err
	}
	client, running := p.runningClient(server, root)
	if err := ctx.Err(); err != nil {
		return nil, running, err
	}
	if !running {
		return nil, false, nil
	}
	document.Path = file
	symbols, err := client.DocumentSymbols(ctx, document)
	return symbols, true, err
}

// WorkspaceSymbols asks the server of file for the project's symbols that
// match query, starting the server when it is not running.
func (p *Pool) WorkspaceSymbols(ctx context.Context, server Server, file string, query string) ([]ProjectSymbol, error) {
	client, _, err := p.client(ctx, server, file)
	if err != nil {
		return nil, err
	}
	return client.WorkspaceSymbols(ctx, query)
}

// References asks the file's server where the symbol at a position is used,
// starting the server when it is not running.
func (p *Pool) References(ctx context.Context, server Server, document Document, position Position) ([]Location, error) {
	client, file, err := p.client(ctx, server, document.Path)
	if err != nil {
		return nil, err
	}
	document.Path = file
	return client.References(ctx, document, position)
}

// HoverIfRunning asks the file's server about the symbol at a position only
// when the server already runs, as resting the pointer is no reason to start
// one, and reports whether it asked.
func (p *Pool) HoverIfRunning(ctx context.Context, server Server, document Document, position Position) (Hover, bool, error) {
	root, file, err := p.serverPaths(document.Path, server.RootMarkers)
	if err != nil {
		return Hover{}, false, err
	}
	client, running := p.runningClient(server, root)
	if !running {
		return Hover{}, false, nil
	}
	document.Path = file
	hover, err := client.Hover(ctx, document, position)
	return hover, true, err
}

// serverPaths returns the folder a file's server works from and the path the
// server knows the file by. On Windows both are final paths, in the case the
// disk lists them and without 8.3 short names: gopls refuses a folder spelled
// any other way, makes no workspace of it, and answers every request with
// "no views".
func (p *Pool) serverPaths(file string, markers []string) (string, string, error) {
	if runtime.GOOS != "windows" {
		return serverRoot(p.root, file, markers), file, nil
	}
	project, err := filepath.EvalSymlinks(p.root)
	if err != nil {
		return "", "", fmt.Errorf("resolve language server workspace %q: %w", p.root, err)
	}
	path, err := filepath.EvalSymlinks(file)
	if err != nil {
		return "", "", fmt.Errorf("resolve language server file %q: %w", file, err)
	}
	return serverRoot(project, path, markers), path, nil
}

// clientKey tells apart servers by what runs and where it works from.
func clientKey(server Server, root string) string {
	return strings.Join(append([]string{root, server.Program}, server.Args...), "\x00")
}

// client returns a file's running server, starting it when needed, and the
// path the server knows the file by. Asking for one that is starting waits for
// it.
func (p *Pool) client(ctx context.Context, server Server, file string) (*Client, string, error) {
	root, path, err := p.serverPaths(file, server.RootMarkers)
	if err != nil {
		return nil, "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if p.closed {
		return nil, "", ErrServerStopped
	}
	key := clientKey(server, root)
	if entry := p.clients[key]; entry != nil && entry.client.Alive() {
		entry.lastUsed = time.Now()
		return entry.client, path, nil
	}
	client, err := Start(ctx, server, root)
	if err != nil {
		return nil, "", err
	}
	if p.onDiagnostics != nil {
		client.SetDiagnosticsHandler(p.onDiagnostics)
	}
	p.clients[key] = &poolEntry{client: client, lastUsed: time.Now()}
	p.starts.Add(1)
	return client, path, nil
}

// runningClient returns a server that already runs, marking it used.
func (p *Pool) runningClient(server Server, root string) (*Client, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry := p.clients[clientKey(server, root)]
	if p.closed || entry == nil || !entry.client.Alive() {
		return nil, false
	}
	entry.lastUsed = time.Now()
	return entry.client, true
}

// CloseIdle ends the servers unused for at least idle.
func (p *Pool) CloseIdle(idle time.Duration) {
	p.mu.Lock()
	leaving := make([]*Client, 0, len(p.clients))
	for name, entry := range p.clients {
		if time.Since(entry.lastUsed) >= idle {
			leaving = append(leaving, entry.client)
			delete(p.clients, name)
		}
	}
	p.mu.Unlock()
	for _, client := range leaving {
		client.Close()
	}
}

// Running returns how many servers are running.
func (p *Pool) Running() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.clients)
}

// StartCount reports how many servers this pool has started, including restarts.
func (p *Pool) StartCount() uint64 {
	return p.starts.Load()
}

// Close ends every server. The pool starts no more.
func (p *Pool) Close() {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.CloseIdle(0)
}
