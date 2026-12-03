package app

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui/editor"

	"github.com/marukolibro/Perch/internal/lsp"
	"github.com/marukolibro/Perch/internal/workspace"
	"github.com/marukolibro/Perch/locales"
)

const (
	definitionTimeout time.Duration = time.Minute
	// serverIdleLimit is how long a language server stays without being asked
	// anything.
	serverIdleLimit  time.Duration = 5 * time.Minute
	maxHistoryPlaces int           = 100
)

// place is a position in a file, to come back to.
type place struct {
	path     string
	external bool
	position editor.Pos
}

// definitionState is the state of going to definitions and interactive LSP
// features (diagnostics, completions, on-demand server start).
type definitionState struct {
	pool        *lsp.Pool
	request     uint64
	pending     bool
	cancel      context.CancelFunc
	compRequest uint64
	compCancel  context.CancelFunc
	startCancel context.CancelFunc
	starting    string
	back        []place
	forward     []place
}

// attachDefinitions makes Cmd+click and F12 in a document go to definitions,
// resting the pointer on a word show what its language server says, and
// Ctrl+Space (or typing with a running server) offer completions.
func (a *App) attachDefinitions(d *document) {
	d.editor.OnDefinition = func(offset int) { a.goToDefinition(d, offset) }
	d.editor.OnHover = func(request editor.HoverRequest) { a.answerHover(d, request) }
	a.attachCompletions(d, d.editor)
}

// stopDefinitions ends the running requests and the project's language servers.
func (a *App) stopDefinitions() {
	a.stopHover()
	a.closeReferences()
	if a.definition.cancel != nil {
		a.definition.cancel()
	}
	if a.definition.compCancel != nil {
		a.definition.compCancel()
	}
	if a.definition.startCancel != nil {
		a.definition.startCancel()
	}
	if pool := a.definition.pool; pool != nil {
		go pool.Close()
	}
	a.definition = definitionState{}
}

// languagePool returns the project's language servers, which go to definition,
// diagnostics, completions, and the symbol finder share.
func (a *App) languagePool() *lsp.Pool {
	if a.definition.pool == nil {
		pool := lsp.NewPool(a.root)
		pool.OnDiagnostics(func(absPath string, diags []lsp.Diagnostic) {
			a.post(func() { a.applyDiagnostics(absPath, diags) })
		})
		a.definition.pool = pool
	}
	return a.definition.pool
}

// closeIdleServersLater ends the servers that are still unused after the idle
// limit.
func (a *App) closeIdleServersLater() {
	pool := a.definition.pool
	if pool == nil {
		return
	}
	a.after(serverIdleLimit, func() { go pool.CloseIdle(serverIdleLimit) })
}

// definitionAtCaret goes to the definition of the symbol at the caret.
func (a *App) definitionAtCaret() {
	if d := a.activeDocument(); d != nil && d.editor != nil && !d.showsPreview() {
		a.goToDefinition(d, d.editor.Cursor())
	}
}

// goToDefinition asks the file's language server where the symbol at offset is
// defined. The goroutine ends with the answer, or when a newer request or
// stopDefinitions cancels it.
func (a *App) goToDefinition(d *document, offset int) {
	file := d.absolutePath(a.root)
	registry := a.languageRegistry()
	known, language, supported := registry.Match(file)
	if !supported {
		a.tell(toast{title: locales.DefinitionUnsupported(d.name())})
		return
	}
	if !registry.Enabled(known.ID) {
		a.tell(toast{title: locales.DefinitionTurnedOff(known.Name), detail: locales.DefinitionTurnOnHint()})
		return
	}
	server := known.Server
	s := &a.definition
	if s.cancel != nil {
		s.cancel()
	}
	pool := a.languagePool()
	buffer := d.editor.Buffer
	at := buffer.Pos(offset)
	line := buffer.Line(at.Line)
	document := lsp.Document{Path: file, Language: language, Version: buffer.Version(), Text: buffer.String()}
	position := lsp.Position{Line: at.Line, Character: lsp.UTF16Column(line, at.Col)}
	origin := place{path: d.path, external: d.external, position: at}
	word := wordAt(line, at.Col)

	ctx, cancel := context.WithTimeout(context.Background(), definitionTimeout)
	s.request++
	s.pending, s.cancel = true, cancel
	request := s.request
	go func() {
		defer cancel()
		found, err := pool.Definition(ctx, server, document, position)
		a.post(func() {
			if request == a.definition.request {
				a.definitionAnswered(origin, server, word, found, err)
			}
		})
	}()
}

// wordAt returns the identifier at a byte column of a line.
func wordAt(line string, column int) string {
	start, end := wordBounds(line, column)
	return line[start:end]
}

// wordBounds returns where the identifier at a byte column of a line starts
// and ends, both at column when there is none.
func wordBounds(line string, column int) (int, int) {
	isWord := func(char rune) bool { return char == '_' || unicode.IsLetter(char) || unicode.IsDigit(char) }
	start := strings.LastIndexFunc(line[:column], func(char rune) bool { return !isWord(char) }) + 1
	end := strings.IndexFunc(line[column:], func(char rune) bool { return !isWord(char) })
	if end < 0 {
		return start, len(line)
	}
	return start, column + end
}

func (a *App) definitionAnswered(origin place, server lsp.Server, word string, found []lsp.Location, err error) {
	s := &a.definition
	s.pending = false
	a.closeIdleServersLater()
	switch {
	case errors.Is(err, context.Canceled):
	case errors.Is(err, lsp.ErrServerMissing):
		a.tell(toast{title: locales.ServerMissing(server.Name), detail: locales.ServerInstall(server.Install)})
	case errors.Is(err, lsp.ErrUnsupported):
		a.tell(toast{title: locales.DefinitionServerUnsupported(server.Name)})
	case err != nil:
		slog.Warn("go to definition", "server", server.Name, "error", err)
		a.tell(toast{title: locales.DefinitionFailed(), detail: err.Error()})
	case len(found) == 0:
		a.tell(toast{title: locales.NoDefinition(word)})
	default:
		a.showDefinition(origin, found[0])
	}
}

func (a *App) showDefinition(origin place, target lsp.Location) {
	if !a.openLocation(target) {
		return
	}
	a.definition.back = appendPlace(a.definition.back, origin)
	a.definition.forward = nil
}

// openLocation shows a place in a file, read-only when it is outside the
// project, and reports whether it opened.
func (a *App) openLocation(target lsp.Location) bool {
	relPath, inside := insideProject(a.root, target.Path)
	path, external := target.Path, true
	if inside {
		path, external = relPath, false
	}
	d := a.openPlaceDocument(path, external)
	if d == nil {
		return false
	}
	d.reveal(editorPos(d, target.Range.Start), editorPos(d, target.Range.End))
	return true
}

// editorPos converts a position of the protocol to one of the document.
func editorPos(d *document, position lsp.Position) editor.Pos {
	line := max(0, min(position.Line, d.editor.Buffer.LineCount()-1))
	text := d.editor.Buffer.Line(line)
	return editor.Pos{Line: line, Col: lsp.ByteColumn(text, max(0, position.Character))}
}

// insideProject returns a file's path in the project. Servers may report the
// real path of a folder that the project opened through a link.
func insideProject(root string, file string) (string, bool) {
	if relPath, ok := relativeInside(root, file); ok {
		return relPath, true
	}
	realRoot, rootErr := filepath.EvalSymlinks(root)
	realFile, fileErr := filepath.EvalSymlinks(file)
	if rootErr != nil || fileErr != nil {
		return "", false
	}
	return relativeInside(realRoot, realFile)
}

func relativeInside(root string, file string) (string, bool) {
	relPath, err := filepath.Rel(root, file)
	if err != nil || !filepath.IsLocal(relPath) {
		return "", false
	}
	return filepath.ToSlash(relPath), true
}

// openPlaceDocument shows the document of a place, and returns nil when it could
// not be opened, which the person has then been told.
func (a *App) openPlaceDocument(path string, external bool) *document {
	if external {
		a.openExternalFile(path)
	} else {
		a.openFile(path)
	}
	d := a.activeDocument()
	if d == nil || d.path != path {
		return nil
	}
	a.chooseTab(a.active)
	return d
}

// openExternalFile shows a file outside the workspace in a read-only tab.
func (a *App) openExternalFile(file string) {
	a.closeOutline()
	a.leaveGitView()
	if a.session.restoring {
		a.session.preserveActive = true
	}
	index := slices.IndexFunc(a.documents, func(d *document) bool { return d.path == file })
	if index != noDocument {
		a.attachDocToFocusedPane(a.documents[index])
		return
	}
	text, err := workspace.ReadExternalText(file)
	if err != nil {
		a.tell(openFailure(file, err))
		return
	}
	d := newExternalDocument(file, text)
	a.attachDefinitions(d)
	a.attachEditorMenu(d)
	a.documents = append(a.documents, d)
	a.attachDocToFocusedPane(d)
}

// appendPlace remembers a place, forgetting the oldest beyond the limit.
func appendPlace(places []place, added place) []place {
	places = append(slices.Clone(places), added)
	return places[max(len(places)-maxHistoryPlaces, 0):]
}

// currentPlace returns where the caret is now.
func (a *App) currentPlace() (place, bool) {
	d := a.activeDocument()
	if d == nil || d.editor == nil {
		return place{}, false
	}
	return place{path: d.path, external: d.external, position: d.editor.CursorPos()}, true
}

// goBack returns to where the last definition was asked for.
func (a *App) goBack() {
	s := &a.definition
	s.back, s.forward = a.travel(s.back, s.forward)
}

// goForward undoes goBack.
func (a *App) goForward() {
	s := &a.definition
	s.forward, s.back = a.travel(s.forward, s.back)
}

// travel goes to the last place of from and remembers the current one in to.
func (a *App) travel(from []place, to []place) ([]place, []place) {
	if len(from) == 0 {
		return from, to
	}
	target := from[len(from)-1]
	current, known := a.currentPlace()
	d := a.openPlaceDocument(target.path, target.external)
	if d == nil {
		return from[:len(from)-1], to
	}
	d.reveal(target.position, target.position)
	if known {
		to = appendPlace(to, current)
	}
	return from[:len(from)-1], to
}
