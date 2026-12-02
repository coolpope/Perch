package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/marukolibro/Perch/internal/lsp"
	"github.com/marukolibro/Perch/locales"
)

const (
	diagSyncDelay       time.Duration = 350 * time.Millisecond
	completionTimeout   time.Duration = 8 * time.Second
	explicitCompTimeout time.Duration = 30 * time.Second
	startServerTimeout  time.Duration = 45 * time.Second
)

// lspStatusCache caches the language registry between render frames so the
// status bar never touches disk on every frame.
type lspStatusCache struct {
	registry lsp.Registry
	loaded   bool
	file     string
	disabled []string
}

func (a *App) cachedLanguageRegistry() lsp.Registry {
	c := &a.lspCache
	if c.loaded && c.file == a.languageFile && slices.Equal(c.disabled, a.settings.DisabledLanguages) {
		return c.registry
	}
	registry, _ := a.readLanguageRegistry()
	return registry
}

// applyDiagnostics updates wavy underlines and status bar counts for any open
// document matching absPath.
func (a *App) applyDiagnostics(absPath string, diags []lsp.Diagnostic) {
	for _, d := range a.documents {
		if d.editor == nil || !sameFilePath(d.absolutePath(a.root), absPath) {
			continue
		}
		converted, errCount, warnCount := convertDiagnostics(d, diags)
		d.diagErrors = errCount
		d.diagWarnings = warnCount
		d.editor.SetDiagnostics(d.editor.Buffer.Version(), converted)
		for _, leaf := range a.panes.leaves() {
			for _, tab := range leaf.tabs {
				if tab.doc == d && tab.view != nil && tab.view != d.editor {
					tab.view.SetDiagnostics(tab.view.Buffer.Version(), converted)
				}
			}
		}
	}
}

func convertDiagnostics(d *document, diags []lsp.Diagnostic) ([]editor.Diagnostic, int, int) {
	buffer := d.editor.Buffer
	out := make([]editor.Diagnostic, 0, len(diags))
	errCount, warnCount := 0, 0
	for _, diag := range diags {
		start := buffer.Offset(editorPos(d, diag.Range.Start))
		end := buffer.Offset(editorPos(d, diag.Range.End))
		if end < start {
			end = start
		}
		sev := editor.SeverityError
		switch diag.Severity {
		case lsp.DiagnosticWarning:
			sev = editor.SeverityWarning
			warnCount++
		case lsp.DiagnosticInformation:
			sev = editor.SeverityInfo
		case lsp.DiagnosticHint:
			sev = editor.SeverityHint
		default:
			errCount++
		}
		out = append(out, editor.Diagnostic{
			Start:    start,
			End:      end,
			Severity: sev,
			Message:  diag.Message,
			Source:   diag.Source,
		})
	}
	return out, errCount, warnCount
}

func sameFilePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	if filepath.Base(ca) != filepath.Base(cb) {
		return false
	}
	ra, errA := filepath.EvalSymlinks(ca)
	rb, errB := filepath.EvalSymlinks(cb)
	return errA == nil && errB == nil && ra == rb
}

// syncDiagnostics pushes edited text to an already-running language server
// after a brief debounce so diagnostics stay live without starting servers
// eagerly or costing work while idle.
func (a *App) syncDiagnostics(c *ui.Context, d *document) {
	if d == nil || d.editor == nil || d.isMarkdown() || d.showsSVGPreview() {
		return
	}
	pool := a.definition.pool
	if pool == nil {
		return
	}
	starts := pool.StartCount()
	if starts == 0 {
		return
	}
	version := d.editor.Buffer.Version()
	now := c.Now()
	if version != d.diagSyncVersion || starts != d.diagSyncStarts {
		d.diagSyncVersion = version
		d.diagSyncStarts = starts
		d.diagSyncDue = now.Add(diagSyncDelay)
	}
	if d.diagSyncDue.IsZero() {
		return
	}
	if delay := d.diagSyncDue.Sub(now); delay > 0 {
		c.After(delay)
		return
	}
	d.diagSyncDue = time.Time{}
	a.pushDocumentToRunningServer(d)
}

func (a *App) pushDocumentToRunningServer(d *document) {
	pool := a.definition.pool
	if pool == nil || d.editor == nil {
		return
	}
	file := d.absolutePath(a.root)
	registry := a.cachedLanguageRegistry()
	known, language, supported := registry.Match(file)
	if !supported || !registry.Enabled(known.ID) {
		return
	}
	snapshot := d.editor.Buffer.Snapshot()
	// Goroutine pushes one didOpen/didChange snapshot and exits.
	go func() {
		doc := lsp.Document{
			Path:     file,
			Language: language,
			Version:  snapshot.Version(),
			Text:     snapshot.String(),
		}
		running, err := pool.SyncIfRunning(known.Server, doc)
		if err != nil && !errors.Is(err, lsp.ErrServerStopped) {
			slog.Debug("sync lsp document", "server", known.Server.Name, "path", d.path, "error", err)
		}
		if running {
			a.post(func() {
				if a.definition.pool == pool {
					a.closeIdleServersLater()
				}
			})
		}
	}()
}

// notifyDocumentClosed tells any running server that a tab closed so it can
// release per-file state and memory.
func (a *App) notifyDocumentClosed(d *document) {
	if d == nil || d.editor == nil || a.definition.pool == nil || a.definition.pool.StartCount() == 0 {
		return
	}
	file := d.absolutePath(a.root)
	registry := a.cachedLanguageRegistry()
	known, _, supported := registry.Match(file)
	if !supported {
		return
	}
	pool := a.definition.pool
	go pool.DidCloseIfRunning(known.Server, file)
}

// attachCompletions binds LSP completion requests to state. Typing queries
// only an already-running server; explicit Ctrl+Space starts the server on demand.
func (a *App) attachCompletions(d *document, state *editor.State) {
	if state == nil {
		return
	}
	state.OnCompletion = func(req editor.CompletionRequest) {
		a.answerCompletions(d, state, req)
	}
}

func (a *App) answerCompletions(d *document, state *editor.State, req editor.CompletionRequest) {
	if state == nil || d.showsPreview() || d.showsSVGPreview() {
		return
	}
	if !req.Explicit && (a.definition.pool == nil || a.definition.pool.StartCount() == 0) {
		return
	}
	file := d.absolutePath(a.root)
	var registry lsp.Registry
	if req.Explicit {
		registry = a.languageRegistry()
	} else {
		registry = a.cachedLanguageRegistry()
	}
	known, language, supported := registry.Match(file)
	if !supported || !registry.Enabled(known.ID) {
		return
	}
	buffer := state.Buffer
	if req.Version != buffer.Version() {
		return
	}
	at := buffer.Pos(req.Offset)
	line := buffer.Line(at.Line)
	pos := lsp.Position{Line: at.Line, Character: lsp.UTF16Column(line, at.Col)}
	snapshot := buffer.Snapshot()

	s := &a.definition
	if s.compCancel != nil {
		s.compCancel()
	}
	timeout := completionTimeout
	if req.Explicit {
		timeout = explicitCompTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	s.compRequest++
	reqID := s.compRequest
	s.compCancel = cancel

	pool := a.languagePool()
	startedOnDemand := false
	if req.Explicit && !pool.IsRunning(known.Server, file) {
		s.starting = known.ID
		startedOnDemand = true
	}

	// Goroutine ends when the server answers or a newer completion / stopDefinitions cancels ctx.
	go func() {
		defer cancel()
		doc := lsp.Document{
			Path:     file,
			Language: language,
			Version:  snapshot.Version(),
			Text:     snapshot.String(),
		}
		var (
			items   []lsp.CompletionItem
			running bool
			err     error
		)
		if req.Explicit {
			items, err = pool.Completion(ctx, known.Server, doc, pos)
			running = true
		} else {
			items, running, err = pool.CompletionIfRunning(ctx, known.Server, doc, pos)
		}
		if !running && !startedOnDemand {
			return
		}
		a.post(func() {
			if startedOnDemand && a.definition.starting == known.ID {
				a.definition.starting = ""
			}
			if a.definition.pool == pool {
				a.closeIdleServersLater()
			}
			if reqID != a.definition.compRequest {
				return
			}
			a.completionsAnswered(d, state, req, known.Server, items, err)
		})
	}()
}

func (a *App) completionsAnswered(d *document, state *editor.State, req editor.CompletionRequest, server lsp.Server, items []lsp.CompletionItem, err error) {
	a.definition.compCancel = nil
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded), errors.Is(err, lsp.ErrUnsupported):
		return
	case errors.Is(err, lsp.ErrServerMissing):
		if req.Explicit {
			a.tell(toast{title: locales.ServerMissing(server.Name), detail: locales.ServerInstall(server.Install)})
		}
		return
	case err != nil:
		slog.Debug("lsp completion", "server", server.Name, "path", d.path, "error", err)
		return
	}
	if len(items) == 0 || state == nil || !slices.Contains(a.documents, d) || state.Buffer.Version() != req.Version {
		return
	}
	converted := convertCompletions(items)
	state.ShowCompletions(req.Offset-len(req.Prefix), converted)
}

func convertCompletions(items []lsp.CompletionItem) []editor.Completion {
	out := make([]editor.Completion, 0, len(items))
	for _, it := range items {
		comp := editor.Completion{
			Label:         it.Label,
			Detail:        it.Detail,
			Kind:          editorCompletionKind(it.Kind),
			Documentation: it.Documentation,
			FilterText:    it.FilterText,
		}
		raw := it.InsertText
		if raw == "" {
			raw = it.Label
		}
		if it.IsSnippet {
			if snip, err := editor.ParseSnippet(raw); err == nil {
				comp.Snippet = snip
			} else {
				comp.Insert = raw
			}
		} else if it.InsertText != "" {
			comp.Insert = it.InsertText
		}
		out = append(out, comp)
	}
	return out
}

func editorCompletionKind(kind lsp.CompletionKind) editor.CompletionKind {
	switch kind {
	case lsp.CompletionKeyword:
		return editor.CompletionKeyword
	case lsp.CompletionFunction, lsp.CompletionConstructor:
		return editor.CompletionFunction
	case lsp.CompletionMethod:
		return editor.CompletionMethod
	case lsp.CompletionVariable:
		return editor.CompletionVariable
	case lsp.CompletionField, lsp.CompletionProperty:
		return editor.CompletionField
	case lsp.CompletionClass, lsp.CompletionInterface, lsp.CompletionStruct, lsp.CompletionEnum, lsp.CompletionTypeParameter:
		return editor.CompletionType
	case lsp.CompletionModule:
		return editor.CompletionModule
	case lsp.CompletionConstant:
		return editor.CompletionConstant
	case lsp.CompletionSnippet:
		return editor.CompletionSnippet
	default:
		return editor.CompletionText
	}
}

// startLSPForDocument explicitly starts the document's language server when the
// user clicks the idle LSP status bar pill.
func (a *App) startLSPForDocument(d *document) {
	if d == nil || d.editor == nil {
		return
	}
	file := d.absolutePath(a.root)
	registry := a.languageRegistry()
	known, language, supported := registry.Match(file)
	if !supported {
		return
	}
	if !registry.Enabled(known.ID) {
		a.openLanguageSettings()
		return
	}
	s := &a.definition
	if s.starting == known.ID {
		return
	}
	if s.startCancel != nil {
		s.startCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), startServerTimeout)
	s.startCancel = cancel
	s.starting = known.ID
	pool := a.languagePool()
	snapshot := d.editor.Buffer.Snapshot()

	// Goroutine starts one server and syncs the active file; cancelled on stopDefinitions.
	go func() {
		defer cancel()
		doc := lsp.Document{
			Path:     file,
			Language: language,
			Version:  snapshot.Version(),
			Text:     snapshot.String(),
		}
		err := pool.StartServer(ctx, known.Server, doc)
		a.post(func() {
			if a.definition.starting == known.ID {
				a.definition.starting = ""
			}
			a.definition.startCancel = nil
			if a.definition.pool == pool {
				a.closeIdleServersLater()
			}
			switch {
			case err == nil, errors.Is(err, context.Canceled):
			case errors.Is(err, lsp.ErrServerMissing):
				a.tell(toast{title: locales.ServerMissing(known.Server.Name), detail: locales.ServerInstall(known.Server.Install)})
			default:
				slog.Warn("start language server", "server", known.Server.Name, "error", err)
				a.tell(toast{title: known.Server.Name, detail: err.Error()})
			}
		})
	}()
}

func (a *App) openLanguageSettings() {
	a.showSettings()
	a.chooseSettingsPage(settingsLanguages)
}

// statusLSPPill displays the active file's language server state (idle,
// starting, or live with diagnostic error/warning counts) in the status bar.
func (a *App) statusLSPPill(c *ui.Context, d *document) {
	if d == nil || d.editor == nil || d.isMarkdown() || d.showsSVGPreview() {
		return
	}
	file := d.absolutePath(a.root)
	registry := a.cachedLanguageRegistry()
	known, _, supported := registry.Match(file)
	if !supported {
		return
	}
	colors := a.look.palette
	enabled := registry.Enabled(known.ID)
	starting := a.definition.starting == known.ID
	running := a.definition.pool != nil && a.definition.pool.StartCount() > 0 && a.definition.pool.IsRunning(known.Server, file)

	tooltip := locales.LspClickToStart()
	if running || !enabled {
		tooltip = locales.LspClickSettings()
	}
	pill := ui.ButtonBase(c).Height(20).Padding(0, 7).Gap(5).Radius(radiusPill).Shrink(0).
		AlignItems(ui.Center).Role(ui.RoleButton).Label(known.Server.Name).Tooltip(tooltip)
	if pill.Hovered() {
		pill.Background(colors.glassHover)
	}
	if pill.Clicked() {
		if running || !enabled {
			a.openLanguageSettings()
		} else {
			a.startLSPForDocument(d)
		}
	}
	pill.Children(func() {
		switch {
		case starting:
			chromeIconView(c, symLSP, 11, a.activeAccent(c))
			ui.Text(c, locales.LspStatusStarting()).FontSize(smallFontSize - 1).TextColor(a.activeAccent(c))
		case running:
			ui.Box(c).Size(6, 6).Radius(3).Background(colors.added)
			ui.Text(c, known.Server.Name).FontSize(smallFontSize - 1).TextColor(colors.text)
			if d.diagErrors > 0 {
				ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
					chromeIconView(c, symAlert, 11, colors.removed)
					ui.Text(c, fmt.Sprintf("%d", d.diagErrors)).FontSize(smallFontSize - 1).FontWeight(500).TextColor(colors.removed)
				})
			}
			if d.diagWarnings > 0 {
				ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
					chromeIconView(c, symWarning, 11, colors.warning)
					ui.Text(c, fmt.Sprintf("%d", d.diagWarnings)).FontSize(smallFontSize - 1).FontWeight(500).TextColor(colors.warning)
				})
			}
		default:
			tint := colors.muted
			if !enabled {
				tint = colors.muted.Alpha(0.55)
			}
			chromeIconView(c, symLSP, 11, tint)
			ui.Text(c, known.Server.Name).FontSize(smallFontSize - 1).TextColor(tint)
		}
	})
}
