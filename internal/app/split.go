package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/marukolibro/Perch/locales"
)

const (
	initialSplitPercent float32 = 50
	// otherPaneTextAlpha quiets the path of the pane without the keyboard.
	otherPaneTextAlpha float32 = 0.72
	// paneStripHeight is the autonomous tab strip at the top of each island
	// while the editor is split.
	paneStripHeight float32 = 38
	paneTabHeight   float32 = 28
	// dropEdgeBand is how much of an island, from each edge, turns a dragged
	// tab or file into a new split rather than a drop into the island.
	dropEdgeBand float32 = 0.28
)

// twinEditor returns an editor of the same buffer at the same caret, for a
// second pane on one document. It answers no hovers or definitions while it
// is not the focused pane's: adoptEditor gives it those of the document.
func twinEditor(state *editor.State) *editor.State {
	twin := &editor.State{Buffer: state.Buffer, Label: state.Label, LineHeight: state.LineHeight, ReadOnly: state.ReadOnly, DiffBase: state.DiffBase}
	twin.SetSelections(state.Selections()...)
	return twin
}

// adoptEditor makes state the editor of d, with the actions and the change
// bars of the editor it replaces, which keeps none of them.
func adoptEditor(d *document, state *editor.State) {
	previous := d.editor
	if previous == state {
		return
	}
	state.OnDefinition, previous.OnDefinition = previous.OnDefinition, nil
	state.OnHover, previous.OnHover = previous.OnHover, nil
	state.OnCompletion, previous.OnCompletion = previous.OnCompletion, nil
	state.ContextMenu, previous.ContextMenu = previous.ContextMenu, nil
	state.DiffBase = previous.DiffBase
	d.editor = state
}

// paneEdges tells which sides of an island touch the edge of the stage area
// rather than another island.
type paneEdges struct{ top, left, bottom, right bool }

var allPaneEdges = paneEdges{top: true, left: true, bottom: true, right: true}

// panePadding returns the room around an island: the stage margin along the
// edges of the area and half of the glass channel along each neighbor.
func (a *App) panePadding(e paneEdges) (top, right, bottom, left float32) {
	top, right, bottom, left = splitIslandHalfGap, splitIslandHalfGap, splitIslandHalfGap, splitIslandHalfGap
	if e.top {
		top = islandTopGap
	}
	if e.right {
		right = panelMargin
	}
	if e.bottom {
		bottom = panelMargin
	}
	if e.left {
		left = a.islandLeftPad()
	}
	return
}

// singleIsland frames one floating island with the stage margins and accepts
// tab or file drops along its edges to split directly from single-pane mode.
func (a *App) singleIsland(c *ui.Context, content func()) {
	leaf := a.panes.ensure()
	ui.Column(c).Grow(1).FillWidth().Padding(islandTopGap, panelMargin, panelMargin, a.islandLeftPad()).Children(func() {
		island := a.islandShell(c, false)
		zone := dropNone
		if _, over := ui.DragOver[paneDropPayload](island); over {
			if x, y, ok := island.PointerPosition(); ok {
				zone = zoneAt(x, y, leaf.bounds.W, leaf.bounds.H)
			}
			leaf.dropZone = zone
		} else {
			leaf.dropZone = dropNone
		}
		island.Children(func() {
			content()
			if zone != dropNone {
				a.dropOverlay(c, zone)
			}
		})
		leaf.bounds = island.Bounds()
		if payload, dropped := ui.Drop[paneDropPayload](island); dropped {
			targetZone := leaf.dropZone
			if targetZone == dropNone {
				targetZone = dropCenter
			}
			switch {
			case payload.doc != nil:
				a.moveTabToDrop(payload.sourcePaneID, payload.doc, leaf.id, targetZone)
			case payload.relPath != "":
				a.dropFileOnPane(payload.relPath, leaf.id, targetZone)
			}
			c.After(0)
		}
	})
}

// stageAreaView lays out the stage under the header: one floating island, or
// the tree of independent islands with glass channels between them.
func (a *App) stageAreaView(c *ui.Context) {
	a.syncPaneViews()
	d := a.activeDocument()
	a.syncBreadcrumb(c, d)
	if a.showsChange() || a.showsCommit() {
		a.singleIsland(c, func() { a.singleIslandContentView(c, d) })
		return
	}
	if !a.panes.isSplit() {
		if d != nil && d.showsMarkdownSplit() {
			a.markdownSplitIslandsView(c, d)
			return
		}
		a.singleIsland(c, func() { a.singleIslandContentView(c, d) })
		return
	}
	if leaf := a.panes.findLeaf(a.panes.zoomed); leaf != nil {
		a.paneTreeView(c, leaf, allPaneEdges)
		return
	}
	a.paneTreeView(c, a.panes.root, allPaneEdges)
}

// paneTreeView builds a node of the pane tree: a split of two nodes, or an
// island with its own tab strip.
func (a *App) paneTreeView(c *ui.Context, n *paneNode, e paneEdges) {
	if n == nil {
		return
	}
	if n.isLeaf() {
		top, right, bottom, left := a.panePadding(e)
		a.themedBox(c.Key(n.id), a.look.theme).Fill().Padding(top, right, bottom, left).Children(func() {
			a.paneIsland(c, n)
		})
		return
	}
	firstEdges, secondEdges := e, e
	if n.axis == axisVertical {
		firstEdges.bottom, secondEdges.top = false, false
	} else {
		firstEdges.right, secondEdges.left = false, false
	}
	a.themedBox(c.Key(n.id), a.shellTheme(c)).Grow(1).FillWidth().Fill().Children(func() {
		first := func() { a.paneTreeView(c, n.first, firstEdges) }
		second := func() { a.paneTreeView(c, n.second, secondEdges) }
		if n.axis == axisVertical {
			ui.SplitVerticalPercent(c, &n.percent, first, second).Fill().SplitReset(initialSplitPercent)
			return
		}
		ui.SplitPercent(c, &n.percent, first, second).Fill().SplitReset(initialSplitPercent)
	})
}

// zoneAt returns where in an island of w by h a pointer at (x, y) would drop.
func zoneAt(x, y, w, h float32) dropZone {
	if w <= 0 || h <= 0 {
		return dropCenter
	}
	left, right, top, bottom := x/w, 1-x/w, y/h, 1-y/h
	nearest := min(left, right, top, bottom)
	if nearest > dropEdgeBand {
		return dropCenter
	}
	switch nearest {
	case left:
		return dropLeft
	case right:
		return dropRight
	case top:
		return dropTop
	default:
		return dropBottom
	}
}

// dropOverlay shades the half of an island a dropped tab would take.
func (a *App) dropOverlay(c *ui.Context, zone dropZone) {
	accent := a.look.palette.accent
	box := ui.Box(c).Absolute().PassThrough().Radius(radiusCard-4).
		Background(accent.Alpha(0.16)).Border(2, accent.Alpha(0.7))
	switch zone {
	case dropLeft:
		box.Top(4).Left(4).Bottom(4).WidthPercent(48)
	case dropRight:
		box.Top(4).Right(4).Bottom(4).WidthPercent(48)
	case dropTop:
		box.Top(4).Left(4).Right(4).HeightPercent(48)
	case dropBottom:
		box.Bottom(4).Left(4).Right(4).HeightPercent(48)
	default:
		box.Top(4).Left(4).Right(4).Bottom(4)
	}
}

// paneIsland builds one autonomous island: its tab strip, and its document.
func (a *App) paneIsland(c *ui.Context, leaf *paneNode) {
	focused := leaf.id == a.panes.focused
	island := a.islandShell(c, focused)
	zone := dropNone
	if _, over := ui.DragOver[paneDropPayload](island); over {
		if x, y, ok := island.PointerPosition(); ok {
			zone = zoneAt(x, y, leaf.bounds.W, leaf.bounds.H)
		}
		leaf.dropZone = zone
	} else {
		leaf.dropZone = dropNone
	}
	island.Children(func() {
		a.paneHeaderView(c, leaf)
		a.paneBodyView(c, leaf, focused)
		if zone != dropNone {
			a.dropOverlay(c, zone)
		}
	})
	leaf.bounds = island.Bounds()
	if payload, dropped := ui.Drop[paneDropPayload](island); dropped {
		zone := leaf.dropZone
		if zone == dropNone {
			zone = dropCenter
		}
		switch {
		case payload.doc != nil:
			a.moveTabToDrop(payload.sourcePaneID, payload.doc, leaf.id, zone)
		case payload.relPath != "":
			a.dropFileOnPane(payload.relPath, leaf.id, zone)
		}
		c.After(0)
		return
	}
	if !focused && island.PressedInside() {
		a.focusPane(leaf.id)
		c.After(0)
	}
}

// paneHeaderView is the island's own tab strip, with a button closing the pane.
func (a *App) paneHeaderView(c *ui.Context, leaf *paneNode) {
	colors := a.look.palette
	closeIdx := -1
	closePane := false
	ui.Row(c).FillWidth().Height(paneStripHeight).Shrink(0).Padding(0, 6, 0, 8).Gap(4).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(colors.border).Children(func() {
		closeIdx = a.paneTabStrip(c, leaf, true)
		btn := ui.ButtonBase(c).Size(24, 24).Center().Radius(radiusSmall).Shrink(0).
			Role(ui.RoleButton).Label(locales.MenuClosePane()).Tooltip(locales.MenuClosePane())
		tint := colors.muted
		if btn.Hovered() {
			btn.Background(colors.glassHover)
			tint = colors.text
		}
		closePane = btn.Clicked()
		btn.Children(func() { chromeIconView(c, symClose, 11, tint) })
	})
	if closeIdx >= 0 {
		a.requestClosePaneTab(leaf, closeIdx)
	}
	if closePane {
		a.closePane(leaf.id)
	}
}

// paneTabStrip builds the tabs of a pane, with an overflow menu for those that
// do not fit, and returns the index of a tab whose close button was clicked.
func (a *App) paneTabStrip(c *ui.Context, leaf *paneNode, inIsland bool) int {
	closeIdx := -1
	strip := ui.Row(c).Grow(1).Shrink(1).Basis(0).MinWidth(0).FillHeight().Gap(3).AlignItems(ui.Center)
	if w := strip.Bounds().W; w > 0 {
		leaf.tabBarW = w
	}
	visible := visibleTabIndices(leaf.tabBarW, len(leaf.tabs), leaf.active)
	strip.Children(func() {
		for _, i := range visible {
			c.Key(leaf.tabs[i].doc.path)
			if a.tabViewIn(c, leaf, i, inIsland) {
				closeIdx = i
			}
		}
		if hidden := len(leaf.tabs) - len(visible); hidden > 0 {
			a.tabsOverflowButton(c, leaf, hidden, inIsland, &closeIdx)
		}
	})
	return closeIdx
}

// visibleTabIndices picks the tabs that fit in width, keeping the shown one.
func visibleTabIndices(width float32, n int, active int) []int {
	all := func() []int {
		out := make([]int, n)
		for i := range n {
			out[i] = i
		}
		return out
	}
	if n == 0 || width <= 0 || float32(n)*104 <= width {
		return all()
	}
	maxTabs := max(1, int((width-54)/112))
	if n <= maxTabs {
		return all()
	}
	start := 0
	if active >= 0 {
		start = max(0, min(active-maxTabs/2, n-maxTabs))
	}
	out := make([]int, 0, maxTabs)
	for i := start; i < start+maxTabs && i < n; i++ {
		out = append(out, i)
	}
	return out
}

func (a *App) tabsOverflowButton(c *ui.Context, leaf *paneNode, hidden int, inIsland bool, closeIdx *int) {
	colors := a.look.palette
	label := fmt.Sprintf("+%d", hidden)
	height := chromeControlHeight
	if inIsland {
		height = paneTabHeight
	}
	btn := ui.ButtonBase(c).Height(height).Padding(0, 9).Gap(3).Radius(height / 2).Shrink(0).
		Center().Role(ui.RoleButton).Label(label)
	hovered := btn.Hovered() || leaf.tabsMenu
	switch {
	case inIsland && hovered:
		btn.Background(colors.glassSelected)
	case inIsland:
		btn.Background(colors.glassHover)
	default:
		btn.Background(a.sidebarPillFill(hovered))
	}
	if btn.Clicked() {
		leaf.tabsMenu = !leaf.tabsMenu
	}
	tint := a.vibrancyInk(hovered)
	if inIsland {
		tint = colors.muted
		if hovered {
			tint = colors.text
		}
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(smallFontSize - 1).FontWeight(500).TextColor(tint)
		chromeIconView(c, symChevronDown, 10, tint)
	})
	ui.Popover(c, btn, &leaf.tabsMenu, func() {
		ui.Column(c).Width(240).Gap(2).Children(func() {
			ui.Scroll(c).FillWidth().MaxHeight(300).Children(func() {
				ui.Column(c).FillWidth().Gap(1).Children(func() {
					for i, tab := range leaf.tabs {
						a.tabsOverflowRow(c.Key(tab.doc.path), leaf, i, closeIdx)
					}
				})
			})
		})
	})
}

func (a *App) tabsOverflowRow(c *ui.Context, leaf *paneNode, index int, closeIdx *int) {
	colors := a.look.palette
	d := leaf.tabs[index].doc
	active := index == leaf.active
	row := ui.Row(c).FillWidth().Height(28).Padding(0, 8).Gap(7).Radius(radiusSmall).AlignItems(ui.Center)
	switch {
	case active:
		row.Background(colors.accent.Alpha(0.12))
	case row.Hovered():
		row.Background(colors.glassHover)
	}
	if row.Clicked() {
		a.choosePaneTab(leaf, index)
		leaf.tabsMenu = false
	}
	hovered := row.Hovered()
	row.Children(func() {
		a.fileIconView(c, d.path, tabIconSize)
		name := ui.Text(c, d.name()).FontSize(smallFontSize).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		if active {
			name.FontWeight(500)
		}
		if a.tabCloseView(c, d, hovered || active) {
			*closeIdx = index
		}
	})
}

// tabViewIn builds a tab of a pane, flex-shrinking with an ellipsis rather than
// being cut mid-word, and reports a click on its close button. inIsland tabs
// sit on the island's own opaque surface; the others on the glass header.
func (a *App) tabViewIn(c *ui.Context, leaf *paneNode, index int, inIsland bool) bool {
	colors := a.look.palette
	d := leaf.tabs[index].doc
	closed := false
	inGitView := a.showsChange() || a.showsCommit()
	tabActive := index == leaf.active && !inGitView
	paneFocused := leaf.id == a.panes.focused

	height := tabHeight
	if inIsland {
		height = paneTabHeight
	}
	tab := ui.Row(c).Height(height).Gap(6).PaddingStart(10).
		AlignItems(ui.Center).Radius(height / 2).Shrink(1).
		Drag(paneDropPayload{sourcePaneID: leaf.id, doc: d}).
		ContextMenu(func(m *ui.Menu) { a.tabMenu(m, leaf, d, index) })
	if tabActive {
		tab.MinWidth(116).MaxWidth(210)
	} else {
		tab.MinWidth(84).MaxWidth(164)
	}
	hovered := tab.Hovered()
	showAccessory := tabActive || hovered || d.modified()
	if showAccessory {
		tab.PaddingEnd(6)
	} else {
		tab.PaddingEnd(10)
	}
	switch {
	case tabActive && inIsland && paneFocused:
		tab.Background(a.activeAccent(c).Alpha(0.13))
	case tabActive && inIsland:
		tab.Background(colors.glassSelected)
	case tabActive:
		a.styleActiveTab(tab)
	case hovered && inIsland:
		tab.Background(colors.glassHover)
	case hovered:
		tab.Background(a.sidebarPillFill(false))
	}
	if tab.Clicked() {
		a.choosePaneTab(leaf, index)
	}
	tab.Children(func() {
		icon := a.fileIconView(c, d.path, tabIconSize)
		if !tabActive && !hovered {
			icon.Opacity(inactiveTabIconAlpha)
		}
		name := ui.Text(c, d.name()).SingleLine().Shrink(1).MinWidth(0).Padding(0, 0, tabTextLift, 0)
		switch {
		case tabActive:
			name.FontWeight(500).TextColor(colors.text)
		case hovered:
			name.TextColor(colors.text)
		case inIsland:
			name.TextColor(colors.muted)
		default:
			name.TextColor(a.vibrancyInk(false))
		}
		if showAccessory {
			closed = a.tabCloseView(c, d, hovered || tabActive)
		}
	})
	return closed
}

// tabMenu builds the context menu of a tab.
func (a *App) tabMenu(m *ui.Menu, leaf *paneNode, d *document, index int) {
	icons := menuIcons()
	if m.Item(locales.CloseTab()).Chosen() {
		a.requestClosePaneTab(leaf, index)
	}
	if len(a.documents) > 1 && m.Item(locales.TabCloseOthers()).Chosen() {
		a.closeOtherTabs(d)
	}
	if index < len(leaf.tabs)-1 && m.Item(locales.TabCloseRight()).Chosen() {
		a.closeTabsToRight(index)
	}
	if m.Item(locales.TabCloseAll()).Chosen() {
		a.closeAllTabs()
	}
	m.Separator()
	if len(leaf.tabs) > 1 {
		if m.Item(locales.MoveToSplitRight()).Chosen() {
			a.moveTabToDrop(leaf.id, d, leaf.id, dropRight)
		}
		if m.Item(locales.MoveToSplitDown()).Chosen() {
			a.moveTabToDrop(leaf.id, d, leaf.id, dropBottom)
		}
		m.Separator()
	}
	if d.external {
		if m.Item(locales.FileMenuCopyPath()).Icon(icons.copyPath).Chosen() {
			a.copyText(d.path)
		}
		if d.isHTML() && m.Item(locales.OpenInBrowser()).Icon(icons.browser).Chosen() {
			a.openDocumentInBrowser(d)
		}
		return
	}
	if m.Item(locales.FileMenuCopyPath()).Icon(icons.copyPath).Chosen() {
		a.copyText(a.fullPath(d.path))
	}
	if m.Item(locales.FileMenuCopyRelativePath()).Icon(icons.copyLink).Chosen() {
		a.copyText(d.path)
	}
	if m.Item(locales.MenuRevealInTree()).Icon(icons.locate).Chosen() {
		a.revealInTree(d.path)
	}
	if d.isHTML() && m.Item(locales.OpenInBrowser()).Icon(icons.browser).Chosen() {
		a.openDocumentInBrowser(d)
	}
}

// withTabView shows d in the Markdown/SVG view mode this tab keeps, for the
// document's views of a pane that does not have the keyboard.
func (a *App) withTabView(tab *paneTab, fn func()) {
	d := tab.doc
	saved := d.markdownView
	d.markdownView = tab.markdownView
	fn()
	tab.markdownView = d.markdownView
	d.markdownView = saved
}

// paneBodyView shows what a pane's shown tab holds. The pane with the keyboard
// has the full path bar and status bar; the others a quiet one, so that no
// command reaches a document the keyboard is not in.
func (a *App) paneBodyView(c *ui.Context, leaf *paneNode, focused bool) {
	tab := leaf.activeTab()
	if tab == nil {
		a.emptyPaneView(c, leaf)
		return
	}
	d := tab.doc
	if focused {
		a.pathBarView(c, d)
		a.conflictView(c, d)
		a.documentView(c, d)
		a.statusView(c, d)
		return
	}
	a.withTabView(tab, func() {
		a.otherPathBarView(c, d)
		a.conflictView(c, d)
		a.otherDocumentView(c, tab)
		a.otherStatusView(c, d, d.showsPreview() || d.showsSVGPreview())
	})
}

// emptyPaneView invites choosing a file for a pane that holds none.
func (a *App) emptyPaneView(c *ui.Context, leaf *paneNode) {
	colors := a.look.palette
	ui.Column(c).Grow(1).FillWidth().Center().Gap(8).Padding(0, 24).Children(func() {
		ui.Icon(c, iconPerch).FontSize(30).TextColor(colors.border)
		ui.Text(c, locales.EmptyPaneTitle()).TextColor(colors.muted).FontWeight(500)
		ui.Text(c, locales.EmptyPaneHint()).FontSize(smallFontSize).TextColor(colors.muted).TextAlign(ui.Center)
		ui.Box(c).Height(4)
		if a.glassActionButton(c, locales.QuickOpenHint()).Clicked() {
			a.focusPane(leaf.id)
			a.showQuickOpen()
		}
	})
}

// otherPathBarView is the quiet path of a pane without the keyboard, with the
// Preview/Source switch of its own Markdown or SVG tab.
func (a *App) otherPathBarView(c *ui.Context, d *document) {
	colors := a.look.palette
	ui.Row(c).FillWidth().Height(pathBarHeight).Shrink(0).Gap(6).Padding(0, 10, 0, 14).
		AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.border).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Opacity(otherPaneTextAlpha).Children(func() {
			a.pathCrumbsView(c, d.displayPath())
		})
		if d.isMarkdown() || d.isSVG() {
			a.otherPaneModeSwitch(c, d)
		} else if d.isHTML() {
			if a.pathBarButton(c, symBrowser, locales.OpenInBrowser(), false).Clicked() {
				a.openDocumentInBrowser(d)
			}
		}
	})
}

func (a *App) otherPaneModeSwitch(c *ui.Context, d *document) {
	colors := a.look.palette
	accent := a.activeAccent(c)
	options := []modeOption{
		{value: markdownPreview, label: locales.MarkdownPreview()},
		{value: markdownSource, label: locales.MarkdownSource()},
	}
	ui.Row(c).Shrink(0).Padding(2).Gap(1).Radius(radiusPill).Background(colors.glassHover).AlignItems(ui.Center).Children(func() {
		for _, opt := range options {
			active := d.markdownView == opt.value
			btn := ui.ButtonBase(c.Key("other-"+opt.label)).Height(20).Padding(0, 7).Radius(radiusPill - 3).
				Center().Role(ui.RoleButton).Label(opt.label)
			tint := colors.muted
			if active {
				btn.Background(colors.background)
				tint = accent
			} else if btn.Hovered() {
				tint = colors.text
			}
			if btn.Clicked() {
				d.markdownView = opt.value
			}
			btn.Children(func() {
				ui.Text(c, opt.label).FontSize(smallFontSize - 1).TextColor(tint)
			})
		}
	})
}

// otherDocumentView shows a tab's document in the editor and the Markdown
// preview scroll that tab keeps, never the focused pane's.
func (a *App) otherDocumentView(c *ui.Context, tab *paneTab) {
	d := tab.doc
	c.Key(d.path)
	if a.documentPreviewView(c, d, &tab.previewScroll) {
		return
	}
	if tab.view == nil {
		return
	}
	if d.showsMarkdownSplit() {
		a.markdownSplitViewTab(c, d, tab)
		return
	}
	if tab.scrollPending && tab.view.ViewportHeight() > 0 {
		tab.view.SetScrollY(tab.scrollTo)
		tab.scrollPending = false
	}
	a.codeView(c, tab.view, &tab.focus)
	if tab.scrollPending {
		c.After(0)
	}
}

// markdownSplitViewTab shows Markdown source beside its live preview in a pane
// without the keyboard, each with the state of that pane's tab.
func (a *App) markdownSplitViewTab(c *ui.Context, d *document, tab *paneTab) {
	if d.markdownSplitPercent <= 0 {
		d.markdownSplitPercent = initialSplitPercent
	}
	ui.SplitPercent(c, &d.markdownSplitPercent, func() {
		ui.Column(c).Fill().Children(func() {
			a.codeView(c, tab.view, &tab.focus)
		})
	}, func() {
		ui.Column(c).Fill().Children(func() {
			a.markdownRenderedPane(c, d, &tab.previewScroll)
		})
	}).Grow(1).FillWidth()
}

// otherStatusView gives a pane without the keyboard a quiet 28px footer, as
// tall as statusView, so that the lines of neighbors keep level.
func (a *App) otherStatusView(c *ui.Context, d *document, previewing bool) {
	colors := a.look.palette
	item := func(text string) {
		ui.Text(c, text).FontSize(smallFontSize - 1).TextColor(colors.muted)
	}
	ui.Row(c).FillWidth().Height(statusBarHeight).Shrink(0).Gap(10).Padding(0, 12).
		AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(colors.border).Children(func() {
		if d.isRasterImage() || (d.isSVG() && previewing) {
			ui.Spacer(c)
			item(d.image.status())
			return
		}
		if d.editor == nil {
			return
		}
		language := locales.PlainText()
		if l := d.editor.Buffer.Language(); l != nil {
			language = l.Name
		}
		if previewing {
			item(locales.MarkdownPreview())
		} else if d.external {
			item(locales.ReadOnly())
		}
		ui.Spacer(c)
		item(locales.LineCount(d.editor.Buffer.LineCount()))
		ui.Text(c, language).FontSize(smallFontSize - 1).FontWeight(500).TextColor(colors.muted)
	})
}

// splitButtonsView renders the split controls on the glass header: split
// right and down always, and with a split the equalize, zoom and swap ones.
func (a *App) splitButtonsView(c *ui.Context) {
	if a.activeDocument() == nil && !a.panes.isSplit() {
		return
	}
	split := a.panes.isSplit()
	ui.Row(c).Height(chromeControlHeight).Shrink(0).Gap(2).AlignItems(ui.Center).Children(func() {
		if a.splitCapsuleButton(c, symSplitRight, locales.MenuSplitRight(), splitRightKeys, false) {
			a.splitRight()
		}
		if a.splitCapsuleButton(c, symSplitDown, locales.MenuSplitDown(), splitDownKeys, false) {
			a.splitDown()
		}
		if !split {
			return
		}
		if a.splitCapsuleButton(c, symEqualize, locales.MenuEqualizePanes(), equalizePanesKeys, false) {
			a.equalizePanes()
		}
		zoomed := a.panes.zoomed != 0
		zoomIcon, zoomLabel := symZoomPane, locales.MenuZoomPane()
		if zoomed {
			zoomIcon, zoomLabel = symRestorePane, locales.MenuRestorePane()
		}
		if a.splitCapsuleButton(c, zoomIcon, zoomLabel, zoomPaneKeys, zoomed) {
			a.toggleZoomPane()
		}
		if a.splitCapsuleButton(c, symSwap, locales.SwapPanes(), shortcutAction{}, false) {
			a.swapPanes()
		}
	})
}

func (a *App) splitCapsuleButton(c *ui.Context, ico chromeIcon, label string, keys shortcutAction, active bool) bool {
	accent := a.activeAccent(c)
	tip := label
	if keys.id != "" {
		if key := keys.binding(a.settings).label(); key != "" {
			tip = label + "  " + key
		}
	}
	btn := ui.ButtonBase(c).Size(30, chromeControlHeight).Center().Radius(radiusPill).
		Role(ui.RoleButton).Label(label).Tooltip(tip)
	tint := a.vibrancyInk(false)
	switch {
	case active:
		btn.Background(accent.Alpha(0.16))
		tint = accent
	case btn.Hovered():
		btn.Background(a.sidebarPillFill(true))
		tint = a.look.palette.text
	}
	clicked := btn.Clicked()
	btn.Children(func() {
		chromeIconView(c, ico, 13, tint)
	})
	return clicked
}
