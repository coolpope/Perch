package app

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// splitAxis is the orientation of an internal branch of the pane tree.
type splitAxis uint8

const (
	axisNone       splitAxis = iota
	axisHorizontal           // first on left, second on right
	axisVertical             // first on top, second on bottom
)

// dropZone names where a dragged tab or file will land on a target island.
type dropZone uint8

const (
	dropNone dropZone = iota
	dropCenter
	dropLeft
	dropRight
	dropTop
	dropBottom
)

// paneDropPayload is the in-window drag payload for tabs and file-tree items.
type paneDropPayload struct {
	sourcePaneID uint64
	doc          *document
	relPath      string
}

// paneTab is one tab inside a leaf pane. Multiple panes showing the same
// document share one underlying *document and editor.Buffer while keeping
// independent view, scroll, caret, and Markdown/SVG preview state.
type paneTab struct {
	doc           *document
	view          *editor.State
	focus         ui.Handle
	markdownView  int
	previewScroll ui.ScrollState
	scrollTo      float64
	scrollPending bool
}

// paneNode is either an internal binary split branch (axis != axisNone) or a
// leaf island (axis == axisNone) holding its own tab strip.
type paneNode struct {
	id      uint64
	axis    splitAxis
	percent float32
	first   *paneNode
	second  *paneNode

	// Leaf fields:
	tabs     []*paneTab
	active   int
	tabBarW  float32
	tabsMenu bool
	bounds   ui.Rect
	dropZone dropZone
}

func (n *paneNode) isLeaf() bool {
	return n != nil && n.axis == axisNone
}

func (n *paneNode) activeTab() *paneTab {
	if !n.isLeaf() || n.active < 0 || n.active >= len(n.tabs) {
		return nil
	}
	return n.tabs[n.active]
}

func (n *paneNode) activeDoc() *document {
	if tab := n.activeTab(); tab != nil {
		return tab.doc
	}
	return nil
}

func (n *paneNode) tabIndex(d *document) int {
	if !n.isLeaf() || d == nil {
		return noDocument
	}
	return slices.IndexFunc(n.tabs, func(t *paneTab) bool { return t.doc == d })
}

// paneManager owns the recursive binary split tree, focus, zoom, and drag state.
type paneManager struct {
	root    *paneNode
	focused uint64
	zoomed  uint64
	nextID  uint64
	// lastTab is the tab that owned the document's shared Markdown view mode
	// and preview scroll during the previous sync, so focus moves can save
	// and restore each tab's own copies.
	lastTab *paneTab
}

func (m *paneManager) newID() uint64 {
	m.nextID++
	return m.nextID
}

func (m *paneManager) newLeaf() *paneNode {
	return &paneNode{id: m.newID(), active: noDocument}
}

func (m *paneManager) reset() {
	leaf := m.newLeaf()
	m.root = leaf
	m.focused = leaf.id
	m.zoomed = 0
	m.lastTab = nil
}

func (m *paneManager) ensure() *paneNode {
	if m.root == nil {
		m.reset()
	}
	if p := m.findLeaf(m.focused); p != nil {
		return p
	}
	first := m.firstLeaf(m.root)
	if first == nil {
		m.reset()
		return m.root
	}
	m.focused = first.id
	return first
}

func (m *paneManager) isSplit() bool {
	return m.root != nil && !m.root.isLeaf()
}

func (m *paneManager) leaves() []*paneNode {
	var out []*paneNode
	var walk func(*paneNode)
	walk = func(n *paneNode) {
		if n == nil {
			return
		}
		if n.isLeaf() {
			out = append(out, n)
			return
		}
		walk(n.first)
		walk(n.second)
	}
	walk(m.root)
	return out
}

func (m *paneManager) leafCount() int {
	return len(m.leaves())
}

func (m *paneManager) findLeaf(id uint64) *paneNode {
	if id == 0 {
		return nil
	}
	var walk func(*paneNode) *paneNode
	walk = func(n *paneNode) *paneNode {
		if n == nil {
			return nil
		}
		if n.isLeaf() {
			if n.id == id {
				return n
			}
			return nil
		}
		if found := walk(n.first); found != nil {
			return found
		}
		return walk(n.second)
	}
	return walk(m.root)
}

func (m *paneManager) findParent(id uint64) (*paneNode, bool) {
	if m.root == nil || m.root.id == id {
		return nil, false
	}
	var walk func(*paneNode) (*paneNode, bool)
	walk = func(n *paneNode) (*paneNode, bool) {
		if n == nil || n.isLeaf() {
			return nil, false
		}
		if n.first != nil && n.first.id == id {
			return n, true
		}
		if n.second != nil && n.second.id == id {
			return n, false
		}
		if p, first := walk(n.first); p != nil {
			return p, first
		}
		return walk(n.second)
	}
	return walk(m.root)
}

func (m *paneManager) firstLeaf(n *paneNode) *paneNode {
	for n != nil && !n.isLeaf() {
		n = n.first
	}
	return n
}

// splitLeaf replaces target with a branch splitting target and a freshly
// allocated sibling leaf along axis. When newFirst is true, the new leaf sits
// on the left/top; otherwise on the right/bottom.
func (m *paneManager) splitLeaf(target *paneNode, axis splitAxis, newFirst bool) *paneNode {
	if target == nil || !target.isLeaf() {
		return nil
	}
	sibling := m.newLeaf()
	branch := &paneNode{
		id:      m.newID(),
		axis:    axis,
		percent: initialSplitPercent,
		first:   target,
		second:  sibling,
	}
	if newFirst {
		branch.first, branch.second = sibling, target
	}
	if m.root == target {
		m.root = branch
	} else if parent, isFirst := m.findParent(target.id); parent != nil {
		if isFirst {
			parent.first = branch
		} else {
			parent.second = branch
		}
	}
	return sibling
}

// removeLeaf collapses target out of the tree, promoting its sibling up and
// returning the leaf that should receive focus next.
func (m *paneManager) removeLeaf(targetID uint64) *paneNode {
	if m.root == nil || m.root.isLeaf() {
		return m.root
	}
	parent, isFirst := m.findParent(targetID)
	if parent == nil {
		return m.ensure()
	}
	promoted := parent.second
	if !isFirst {
		promoted = parent.first
	}
	if m.root == parent {
		m.root = promoted
	} else if grand, parentIsFirst := m.findParent(parent.id); grand != nil {
		if parentIsFirst {
			grand.first = promoted
		} else {
			grand.second = promoted
		}
	}
	if m.zoomed == targetID {
		m.zoomed = 0
	}
	if !m.isSplit() {
		m.zoomed = 0
	}
	next := m.firstLeaf(promoted)
	if next != nil {
		m.focused = next.id
	}
	return next
}

// equalize sets every branch's percent proportionally to leaf counts along its
// own split axis so nested layouts (e.g. 3 columns) become evenly sized.
func (m *paneManager) equalize() {
	var spanCount func(*paneNode, splitAxis) int
	spanCount = func(n *paneNode, axis splitAxis) int {
		if n == nil || n.isLeaf() || n.axis != axis {
			return 1
		}
		return spanCount(n.first, axis) + spanCount(n.second, axis)
	}
	var walk func(*paneNode)
	walk = func(n *paneNode) {
		if n == nil || n.isLeaf() {
			return
		}
		c1 := spanCount(n.first, n.axis)
		c2 := spanCount(n.second, n.axis)
		n.percent = 100 * float32(c1) / float32(c1+c2)
		walk(n.first)
		walk(n.second)
	}
	walk(m.root)
}

// neighborInDirection finds the geometrically closest leaf in direction
// (dx, dy) from the focused leaf using last-frame screen bounds (falling back
// to tree order when bounds are not yet measured).
func (m *paneManager) neighborInDirection(dx, dy int) *paneNode {
	cur := m.ensure()
	leaves := m.leaves()
	if len(leaves) <= 1 {
		return nil
	}
	if cur.bounds.W <= 0 || cur.bounds.H <= 0 {
		idx := slices.Index(leaves, cur)
		step := dx + dy
		if step == 0 {
			step = 1
		}
		return leaves[(idx+step+len(leaves))%len(leaves)]
	}
	curCX := cur.bounds.X + cur.bounds.W/2
	curCY := cur.bounds.Y + cur.bounds.H/2
	var best *paneNode
	bestScore := math.MaxFloat64
	for _, cand := range leaves {
		if cand == cur || cand.bounds.W <= 0 || cand.bounds.H <= 0 {
			continue
		}
		cx := cand.bounds.X + cand.bounds.W/2
		cy := cand.bounds.Y + cand.bounds.H/2
		var primary, perp, overlap float64
		switch {
		case dx > 0:
			if cx <= curCX+1 {
				continue
			}
			primary = float64(max(0, cand.bounds.X-(cur.bounds.X+cur.bounds.W)))
			perp = math.Abs(float64(cy - curCY))
			overlap = float64(min(cand.bounds.Y+cand.bounds.H, cur.bounds.Y+cur.bounds.H) - max(cand.bounds.Y, cur.bounds.Y))
		case dx < 0:
			if cx >= curCX-1 {
				continue
			}
			primary = float64(max(0, cur.bounds.X-(cand.bounds.X+cand.bounds.W)))
			perp = math.Abs(float64(cy - curCY))
			overlap = float64(min(cand.bounds.Y+cand.bounds.H, cur.bounds.Y+cur.bounds.H) - max(cand.bounds.Y, cur.bounds.Y))
		case dy > 0:
			if cy <= curCY+1 {
				continue
			}
			primary = float64(max(0, cand.bounds.Y-(cur.bounds.Y+cur.bounds.H)))
			perp = math.Abs(float64(cx - curCX))
			overlap = float64(min(cand.bounds.X+cand.bounds.W, cur.bounds.X+cur.bounds.W) - max(cand.bounds.X, cur.bounds.X))
		case dy < 0:
			if cy >= curCY-1 {
				continue
			}
			primary = float64(max(0, cur.bounds.Y-(cand.bounds.Y+cand.bounds.H)))
			perp = math.Abs(float64(cx - curCX))
			overlap = float64(min(cand.bounds.X+cand.bounds.W, cur.bounds.X+cur.bounds.W) - max(cand.bounds.X, cur.bounds.X))
		}
		penalty := 0.0
		if overlap <= 0 {
			penalty = 10000
		}
		score := penalty + primary*4 + perp
		if score < bestScore {
			bestScore = score
			best = cand
		}
	}
	return best
}

// refCount counts how many pane tabs across the tree reference d.
func (m *paneManager) refCount(d *document) int {
	if d == nil {
		return 0
	}
	count := 0
	for _, leaf := range m.leaves() {
		for _, tab := range leaf.tabs {
			if tab.doc == d {
				count++
			}
		}
	}
	return count
}

// syncEditorViews ensures the focused pane's active tab owns its document's
// primary editor.State (with hover, definition, completion, and context menu)
// while any other pane showing the same document gets an independent twin view
// sharing the exact same editor.Buffer.
func (a *App) syncPaneViews() {
	focused := a.panes.ensure()
	claimed := map[*document]*editor.State{}

	// The document keeps one shared Markdown view mode for whichever tab has
	// focus; every tab keeps its own mode and ScrollState (never copied by value,
	// since ui.ScrollState embeds a unique ui.Handle).
	cur := focused.activeTab()
	if prev := a.panes.lastTab; prev != nil && prev != cur && prev.doc != nil {
		prev.markdownView = prev.doc.markdownView
	}
	if cur != nil && cur != a.panes.lastTab && cur.doc != nil {
		cur.doc.markdownView = cur.markdownView
	}
	a.panes.lastTab = cur

	if tab := cur; tab != nil && tab.doc != nil {
		d := tab.doc
		if d.editor == nil {
			tab.view = nil
		} else {
			if tab.view != nil && tab.view.Buffer != d.editor.Buffer {
				tab.view = nil
			}
			if tab.view == nil {
				// If another pane already holds d.editor, create a fresh twin
				// and immediately adopt it as d.editor so both stay independent.
				if a.otherPaneHoldsEditor(focused.id, d.editor) {
					tab.view = twinEditor(d.editor)
					adoptEditor(d, tab.view)
				} else {
					tab.view = d.editor
				}
			} else if tab.view != d.editor {
				adoptEditor(d, tab.view)
			}
			claimed[d] = d.editor
		}
		a.active = slices.Index(a.documents, d)
	} else {
		a.active = noDocument
	}

	for _, leaf := range a.panes.leaves() {
		if leaf == focused {
			continue
		}
		for _, tab := range leaf.tabs {
			d := tab.doc
			if d == nil || d.editor == nil {
				tab.view = nil
				continue
			}
			if tab.view != nil && tab.view.Buffer != d.editor.Buffer {
				tab.view = nil
			}
			owner := claimed[d]
			switch {
			case tab.view == nil && owner == nil:
				tab.view = d.editor
				claimed[d] = tab.view
			case tab.view == nil || tab.view == owner:
				tab.view = twinEditor(d.editor)
				tab.scrollTo, tab.scrollPending = d.editor.ScrollY(), true
			case owner == nil && tab.view == d.editor:
				claimed[d] = tab.view
			}
		}
	}
}

func (a *App) otherPaneHoldsEditor(skipPaneID uint64, ed *editor.State) bool {
	if ed == nil {
		return false
	}
	for _, leaf := range a.panes.leaves() {
		if leaf.id == skipPaneID {
			continue
		}
		for _, tab := range leaf.tabs {
			if tab.view == ed {
				return true
			}
		}
	}
	return false
}

// focusedPane returns the active leaf pane, initializing the root if needed.
func (a *App) focusedPane() *paneNode {
	return a.panes.ensure()
}

// focusPane moves keyboard focus to the leaf pane with id and syncs editor ownership.
func (a *App) focusPane(id uint64) {
	leaf := a.panes.findLeaf(id)
	if leaf == nil {
		return
	}
	if a.panes.focused != leaf.id {
		a.forgetCaretWord()
		a.closeOutline()
		a.panes.focused = leaf.id
	}
	if a.panes.zoomed != 0 && a.panes.zoomed != leaf.id {
		a.panes.zoomed = 0
	}
	a.syncPaneViews()
	if tab := leaf.activeTab(); tab != nil && tab.doc != nil && !tab.doc.external {
		a.treeRow = a.treeRowFor(tab.doc.path)
	}
}

// attachDocToFocusedPane adds or activates d in the focused leaf pane.
func (a *App) attachDocToFocusedPane(d *document) {
	if d == nil {
		return
	}
	a.attachDocToPane(a.focusedPane(), d)
}

func (a *App) attachDocToPane(pane *paneNode, d *document) {
	if pane == nil || d == nil {
		return
	}
	if idx := pane.tabIndex(d); idx != noDocument {
		pane.active = idx
	} else {
		pane.tabs = append(pane.tabs, &paneTab{
			doc:          d,
			markdownView: d.markdownView,
		})
		pane.active = len(pane.tabs) - 1
	}
	a.panes.focused = pane.id
	a.syncPaneViews()
}

// showDocument makes d the shown tab of the focused pane.
func (a *App) showDocument(d *document) {
	a.attachDocToFocusedPane(d)
}

// revealDocument focuses a pane already showing d, or shows d in the focused pane.
func (a *App) revealDocument(d *document) {
	if d == nil {
		return
	}
	if focused := a.focusedPane(); focused.tabIndex(d) != noDocument {
		a.choosePaneTab(focused, focused.tabIndex(d))
		return
	}
	for _, leaf := range a.panes.leaves() {
		if idx := leaf.tabIndex(d); idx != noDocument {
			a.choosePaneTab(leaf, idx)
			return
		}
	}
	a.attachDocToFocusedPane(d)
}

// focusActiveEditor moves the keyboard into the shown text of the focused pane.
func (a *App) focusActiveEditor() {
	d := a.activeDocument()
	if d != nil && d.editor != nil && !d.showsPreview() && !d.showsSVGPreview() {
		d.focus.Focus()
	}
}

// attachRestoredDoc appends d to the primary pane without stealing focus away
// from an already active tab during async session restore.
func (a *App) attachRestoredDoc(d *document, activate bool) {
	if d == nil {
		return
	}
	pane := a.focusedPane()
	if idx := pane.tabIndex(d); idx == noDocument {
		pane.tabs = append(pane.tabs, &paneTab{
			doc:          d,
			markdownView: d.markdownView,
		})
		if pane.active == noDocument || activate {
			pane.active = len(pane.tabs) - 1
		}
	} else if activate {
		pane.active = idx
	}
	a.syncPaneViews()
}

// choosePaneTab selects tab index within pane and focuses that pane.
func (a *App) choosePaneTab(pane *paneNode, index int) {
	if pane == nil || index < 0 || index >= len(pane.tabs) {
		return
	}
	a.closeOutline()
	a.leaveGitView()
	pane.active = index
	a.panes.focused = pane.id
	a.syncPaneViews()
	if d := pane.activeDoc(); d != nil && !d.external {
		a.recordRecentFile(d.path)
		a.treeRow = a.treeRowFor(d.path)
	}
}

// splitFocusedPane splits target (or the focused pane if nil) along axis.
// When openFinder is true, the new empty island receives focus and Quick Open
// opens automatically so the user can immediately choose a file.
func (a *App) splitFocusedPane(target *paneNode, axis splitAxis, openFinder bool) *paneNode {
	if target == nil {
		target = a.focusedPane()
	}
	a.leaveGitView()
	a.panes.zoomed = 0
	created := a.panes.splitLeaf(target, axis, false)
	if created == nil {
		return nil
	}
	a.focusPane(created.id)
	if openFinder && a.root != "" {
		a.showQuickOpen()
	}
	return created
}

// openFileInNewSplit splits target (or the focused pane) along axis and opens
// relPath directly in the new island without prompting Quick Open.
func (a *App) openFileInNewSplit(target *paneNode, relPath string, axis splitAxis) {
	if relPath == "" {
		return
	}
	created := a.splitFocusedPane(target, axis, false)
	if created == nil {
		return
	}
	a.openFile(relPath)
	a.focusActiveEditor()
}

func (a *App) splitRight() {
	a.splitFocusedPane(nil, axisHorizontal, true)
}

func (a *App) splitDown() {
	a.splitFocusedPane(nil, axisVertical, true)
}

// openFileInSplit opens relPath in a new island beside the focused pane.
func (a *App) openFileInSplit(relPath string, axis splitAxis) {
	a.openFileInNewSplit(nil, relPath, axis)
}

func (a *App) swapPanes() {
	cur := a.focusedPane()
	if parent, _ := a.panes.findParent(cur.id); parent != nil {
		parent.first, parent.second = parent.second, parent.first
	}
}

func (a *App) toggleZoomPane() {
	if !a.panes.isSplit() {
		a.panes.zoomed = 0
		return
	}
	cur := a.focusedPane()
	if a.panes.zoomed == cur.id {
		a.panes.zoomed = 0
		return
	}
	a.panes.zoomed = cur.id
}

func (a *App) equalizePanes() {
	a.panes.zoomed = 0
	a.panes.equalize()
}

func (a *App) focusPaneDirection(dx, dy int) {
	if !a.panes.isSplit() {
		return
	}
	if a.panes.zoomed != 0 {
		a.panes.zoomed = 0
	}
	next := a.panes.neighborInDirection(dx, dy)
	if next == nil {
		return
	}
	a.focusPane(next.id)
	a.focusActiveEditor()
}

func (a *App) closeFocusedPane() {
	a.closePane(a.focusedPane().id)
}

// closePane closes a split leaf pane, asking first if closing it would drop
// the last open copy of a modified document.
func (a *App) closePane(paneID uint64) {
	if !a.panes.isSplit() {
		return
	}
	pane := a.panes.findLeaf(paneID)
	if pane == nil {
		return
	}
	var dirty []*document
	for _, tab := range pane.tabs {
		if tab.doc != nil && tab.doc.modified() && a.panes.refCount(tab.doc) == 1 {
			dirty = append(dirty, tab.doc)
		}
	}
	if len(dirty) > 0 {
		a.focusPane(pane.id)
		a.pendingClose = dirty[1:]
		a.askCloseModifiedTab(dirty[0])
		return
	}
	docs := make([]*document, 0, len(pane.tabs))
	for _, tab := range pane.tabs {
		docs = append(docs, tab.doc)
	}
	pane.tabs = nil
	pane.active = noDocument
	a.panes.removeLeaf(pane.id)
	for _, d := range docs {
		a.cleanupUnreferencedDoc(d, true)
	}
	a.syncPaneViews()
}

// requestClosePaneTab closes one tab in pane, prompting only when it is the
// last open view of a modified document.
func (a *App) requestClosePaneTab(pane *paneNode, tabIndex int) {
	if pane == nil || tabIndex < 0 || tabIndex >= len(pane.tabs) {
		return
	}
	d := pane.tabs[tabIndex].doc
	if d != nil && d.modified() && a.panes.refCount(d) == 1 {
		a.focusPane(pane.id)
		a.askCloseModifiedTab(d)
		return
	}
	a.closePaneTab(pane, tabIndex, true)
}

// closePaneTab removes tabIndex from pane, cleans up its document if no other
// pane still shows it, and collapses an empty split pane automatically.
func (a *App) closePaneTab(pane *paneNode, tabIndex int, record bool) {
	if pane == nil || tabIndex < 0 || tabIndex >= len(pane.tabs) {
		return
	}
	a.closeOutline()
	tab := pane.tabs[tabIndex]
	pane.tabs = slices.Delete(slices.Clone(pane.tabs), tabIndex, tabIndex+1)
	pane.active = activeAfterClose(pane.active, tabIndex, len(pane.tabs))
	if len(pane.tabs) == 0 && a.panes.isSplit() {
		a.panes.removeLeaf(pane.id)
	}
	a.cleanupUnreferencedDoc(tab.doc, record)
	a.syncPaneViews()
}

// cleanupUnreferencedDoc drops d from a.documents once no pane holds it.
func (a *App) cleanupUnreferencedDoc(d *document, record bool) {
	if d == nil || a.panes.refCount(d) > 0 {
		return
	}
	if record {
		a.recordClosedTab(d)
	}
	index := slices.Index(a.documents, d)
	if index == noDocument {
		return
	}
	a.documents = slices.Delete(slices.Clone(a.documents), index, index+1)
	a.treeRow = noRow
	a.notifyDocumentClosed(d)
	if d.image != nil {
		d.image.release()
	}
}

// removeDocFromAllPanes strips every pane tab showing d (used when a file is
// deleted/trashed or closed globally via closeTab).
func (a *App) removeDocFromAllPanes(d *document) {
	if d == nil {
		return
	}
	for _, leaf := range a.panes.leaves() {
		for idx := leaf.tabIndex(d); idx != noDocument; idx = leaf.tabIndex(d) {
			leaf.tabs = slices.Delete(slices.Clone(leaf.tabs), idx, idx+1)
			leaf.active = activeAfterClose(leaf.active, idx, len(leaf.tabs))
		}
		if len(leaf.tabs) == 0 && a.panes.isSplit() {
			a.panes.removeLeaf(leaf.id)
		}
	}
	a.syncPaneViews()
}

// moveTabToDrop moves a dragged tab from sourcePane to dstPane (either merging
// into dstPane on dropCenter, or splitting dstPane on an edge).
func (a *App) moveTabToDrop(srcPaneID uint64, d *document, dstPaneID uint64, zone dropZone) {
	if d == nil || zone == dropNone {
		return
	}
	src := a.panes.findLeaf(srcPaneID)
	dst := a.panes.findLeaf(dstPaneID)
	if dst == nil {
		return
	}
	if src == dst {
		if zone == dropCenter || len(src.tabs) <= 1 {
			return
		}
	}
	var target *paneNode
	if zone == dropCenter {
		target = dst
	} else {
		axis, newFirst := dropAxis(zone)
		a.panes.zoomed = 0
		target = a.panes.splitLeaf(dst, axis, newFirst)
	}
	if target == nil {
		return
	}
	a.attachDocToPane(target, d)
	if src != nil && src != target {
		if idx := src.tabIndex(d); idx != noDocument {
			src.tabs = slices.Delete(slices.Clone(src.tabs), idx, idx+1)
			src.active = activeAfterClose(src.active, idx, len(src.tabs))
			if len(src.tabs) == 0 && a.panes.isSplit() {
				a.panes.removeLeaf(src.id)
			}
		}
	}
	a.focusPane(target.id)
}

// dropFileOnPane opens a file dragged from the sidebar into dstPane or a new
// split island along the dropped edge.
func (a *App) dropFileOnPane(relPath string, dstPaneID uint64, zone dropZone) {
	if relPath == "" || zone == dropNone {
		return
	}
	dst := a.panes.findLeaf(dstPaneID)
	if dst == nil {
		return
	}
	if zone == dropCenter {
		a.focusPane(dst.id)
		a.openFile(relPath)
		return
	}
	axis, newFirst := dropAxis(zone)
	a.panes.zoomed = 0
	created := a.panes.splitLeaf(dst, axis, newFirst)
	if created == nil {
		return
	}
	a.focusPane(created.id)
	a.openFile(relPath)
}

func dropAxis(zone dropZone) (splitAxis, bool) {
	switch zone {
	case dropLeft:
		return axisHorizontal, true
	case dropRight:
		return axisHorizontal, false
	case dropTop:
		return axisVertical, true
	default:
		return axisVertical, false
	}
}
