package app

import (
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/marukolibro/Perch/internal/workspace"
)

const (
	// lastTabNumber is the number that always means the last tab, as in browsers.
	lastTabNumber int = 9
	// maxClosedTabs bounds the stack that Reopen Closed Tab walks back through.
	maxClosedTabs int = 20
	// maxRecentFiles bounds the recently viewed files prioritized in Quick Open.
	maxRecentFiles int = 30
)

// closedTab is the lightweight state kept to reopen a recently closed tab.
type closedTab struct {
	path     string
	external bool
	line     int
	col      int
	source   bool
}

// tabAfter returns the tab step places from active, going round the ends.
func tabAfter(active int, count int, step int) int {
	return (active + step + count) % count
}

// tabAtNumber returns the tab a number key chooses, and whether there is one.
func tabAtNumber(number int, count int) (int, bool) {
	if number == lastTabNumber {
		return count - 1, count > 0
	}
	return number - 1, number <= count
}

// nextTab shows the tab after the current one in the focused pane.
func (a *App) nextTab() {
	pane := a.focusedPane()
	if len(pane.tabs) > 0 {
		a.showPaneTab(pane, tabAfter(pane.active, len(pane.tabs), 1))
	}
}

// previousTab shows the tab before the current one in the focused pane.
func (a *App) previousTab() {
	pane := a.focusedPane()
	if len(pane.tabs) > 0 {
		a.showPaneTab(pane, tabAfter(pane.active, len(pane.tabs), -1))
	}
}

// showPaneTab shows a tab in pane and moves the keyboard to its text.
func (a *App) showPaneTab(pane *paneNode, index int) {
	a.choosePaneTab(pane, index)
	a.focusActiveEditor()
}

// tabShortcuts switches tabs within the focused pane using the configured keys.
func (a *App) tabShortcuts(c *ui.Context) {
	if cycleNextKeys.pressed(c, a.settings) {
		a.nextTab()
	}
	if cyclePreviousKeys.pressed(c, a.settings) {
		a.previousTab()
	}
	pane := a.focusedPane()
	for place, key := range numberedTabKeys {
		if !key.pressed(c, a.settings) {
			continue
		}
		if index, found := tabAtNumber(place+1, len(pane.tabs)); found {
			a.showPaneTab(pane, index)
		}
	}
}

// paneShortcuts runs terminal-style split, directional focus, zoom, equalize,
// and close-pane shortcuts inside the window (also bound in the app menu).
func (a *App) paneShortcuts(c *ui.Context) {
	switch {
	case splitRightKeys.pressed(c, a.settings):
		a.splitRight()
	case splitDownKeys.pressed(c, a.settings):
		a.splitDown()
	case focusPaneLeftKeys.pressed(c, a.settings):
		a.focusPaneDirection(-1, 0)
	case focusPaneRightKeys.pressed(c, a.settings):
		a.focusPaneDirection(1, 0)
	case focusPaneUpKeys.pressed(c, a.settings):
		a.focusPaneDirection(0, -1)
	case focusPaneDownKeys.pressed(c, a.settings):
		a.focusPaneDirection(0, 1)
	case zoomPaneKeys.pressed(c, a.settings):
		a.toggleZoomPane()
	case equalizePanesKeys.pressed(c, a.settings):
		a.equalizePanes()
	case closePaneKeys.pressed(c, a.settings):
		a.closeFocusedPane()
	}
}

// closeOtherTabs closes every open tab except keep, asking for unsaved ones.
func (a *App) closeOtherTabs(keep *document) {
	targets := make([]*document, 0, len(a.documents))
	for _, d := range a.documents {
		if d != keep {
			targets = append(targets, d)
		}
	}
	a.closeTabs(targets)
}

// closeTabsToRight closes the tabs after index in the focused pane, asking for
// unsaved ones when no other pane still shows them.
func (a *App) closeTabsToRight(index int) {
	pane := a.focusedPane()
	if index < 0 || index+1 >= len(pane.tabs) {
		return
	}
	targets := make([]*document, 0, len(pane.tabs)-index-1)
	for _, tab := range pane.tabs[index+1:] {
		targets = append(targets, tab.doc)
	}
	a.closeTabsInPane(pane, targets)
}

// closeAllTabs closes every open tab, asking for unsaved ones.
func (a *App) closeAllTabs() {
	a.closeTabs(slices.Clone(a.documents))
}

func (a *App) closeTabsInPane(pane *paneNode, targets []*document) {
	a.pendingClose = nil
	var dirty []*document
	for _, d := range targets {
		idx := pane.tabIndex(d)
		if idx == noDocument {
			continue
		}
		if d.modified() && a.panes.refCount(d) == 1 {
			dirty = append(dirty, d)
			continue
		}
		a.closePaneTab(pane, idx, true)
	}
	if len(dirty) == 0 {
		return
	}
	a.pendingClose = dirty[1:]
	a.askCloseModifiedTab(dirty[0])
}

// closeTabs closes clean targets immediately and queues modified ones for
// confirmation in order.
func (a *App) closeTabs(targets []*document) {
	a.pendingClose = nil
	var dirty []*document
	for _, d := range targets {
		if d.modified() {
			dirty = append(dirty, d)
			continue
		}
		a.closeTab(d)
	}
	if len(dirty) == 0 {
		return
	}
	a.pendingClose = dirty[1:]
	a.askCloseModifiedTab(dirty[0])
}

func (a *App) askCloseModifiedTab(d *document) {
	a.revealDocument(d)
	a.closingDocument = d
	a.askCloseTab = true
}

// continuePendingClose advances a batch close after one modified tab was
// confirmed.
func (a *App) continuePendingClose() {
	for len(a.pendingClose) > 0 {
		next := a.pendingClose[0]
		a.pendingClose = a.pendingClose[1:]
		if slices.Index(a.documents, next) == noDocument {
			continue
		}
		if !next.modified() {
			a.closeTab(next)
			continue
		}
		a.askCloseModifiedTab(next)
		return
	}
}

// recordClosedTab pushes a closed tab onto the reopen stack, deduplicating by
// path.
func (a *App) recordClosedTab(d *document) {
	if d == nil || d.path == "" {
		return
	}
	entry := closedTab{path: d.path, external: d.external}
	if d.editor != nil {
		pos := d.editor.CursorPos()
		entry.line, entry.col = pos.Line, pos.Col
	}
	if d.isMarkdown() || d.isSVG() {
		entry.source = d.markdownView == markdownSource
	}
	tabs := slices.DeleteFunc(slices.Clone(a.closedTabs), func(item closedTab) bool {
		return item.path == entry.path && item.external == entry.external
	})
	tabs = append(tabs, entry)
	if len(tabs) > maxClosedTabs {
		tabs = tabs[len(tabs)-maxClosedTabs:]
	}
	a.closedTabs = tabs
}

// reopenClosedTab opens the most recently closed tab that is not currently open
// and still exists on disk.
func (a *App) reopenClosedTab() {
	for len(a.closedTabs) > 0 {
		last := a.closedTabs[len(a.closedTabs)-1]
		a.closedTabs = a.closedTabs[:len(a.closedTabs)-1]
		if a.isTabOpen(last.path, last.external) {
			continue
		}
		if !a.closedTabExists(last) {
			continue
		}
		d := a.openPlaceDocument(last.path, last.external)
		if d == nil {
			continue
		}
		if d.isMarkdown() || d.isSVG() {
			if last.source {
				d.markdownView = markdownSource
			} else {
				d.markdownView = markdownPreview
			}
		}
		if d.editor != nil {
			pos := d.editor.Buffer.Pos(d.editor.Buffer.Offset(editor.Pos{Line: last.line, Col: last.col}))
			d.editor.GoTo(pos)
			if !d.showsPreview() && !d.showsSVGPreview() {
				d.focus.Focus()
			}
		}
		return
	}
}

func (a *App) isTabOpen(filePath string, external bool) bool {
	return slices.ContainsFunc(a.documents, func(d *document) bool {
		return d.external == external && d.path == filePath
	})
}

func (a *App) closedTabExists(entry closedTab) bool {
	if entry.external {
		info, err := os.Stat(entry.path)
		return err == nil && !info.IsDir()
	}
	stat, err := workspace.Stat(a.root, entry.path)
	return err == nil && !stat.IsDir
}

// recordRecentFile places a workspace file at the front of the recent list.
func (a *App) recordRecentFile(relPath string) {
	if relPath == "" {
		return
	}
	recent := slices.DeleteFunc(slices.Clone(a.recentFiles), func(p string) bool { return p == relPath })
	recent = slices.Insert(recent, 0, relPath)
	if len(recent) > maxRecentFiles {
		recent = recent[:maxRecentFiles]
	}
	a.recentFiles = recent
}

// renameTrackedPaths updates recent files and closed tabs after a rename.
func (a *App) renameTrackedPaths(oldPath string, newPath string) {
	for index, entry := range a.closedTabs {
		if !entry.external && removesDocument(oldPath, entry.path) {
			a.closedTabs[index].path = newPath + strings.TrimPrefix(entry.path, oldPath)
		}
	}
	for index, relPath := range a.recentFiles {
		if removesDocument(oldPath, relPath) {
			a.recentFiles[index] = newPath + strings.TrimPrefix(relPath, oldPath)
		}
	}
}

// removeTrackedPaths drops trashed paths from recent files and closed tabs.
func (a *App) removeTrackedPaths(target string) {
	a.closedTabs = slices.DeleteFunc(slices.Clone(a.closedTabs), func(entry closedTab) bool {
		return !entry.external && removesDocument(target, entry.path)
	})
	a.recentFiles = slices.DeleteFunc(slices.Clone(a.recentFiles), func(relPath string) bool {
		return removesDocument(target, relPath)
	})
}
