package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/marukolibro/Perch/locales"
)

const (
	headerHeight        float32 = 48
	sidebarHeaderHeight float32 = 48
	sidebarFooterHeight float32 = 48
	pathBarHeight       float32 = 34
	statusBarHeight     float32 = 28
	// controlsGap is the room left between the window's own controls and the
	// first of Perch's beside them.
	controlsGap      float32 = 10
	markdownMaxWidth float32 = 760
	// readingPadTop and readingPadSide are the room around rendered Markdown.
	readingPadTop  float32 = 32
	readingPadSide float32 = 40
	smallFontSize  float32 = 12
	iconFontSize   float32 = 14

	sidebarTabWidth    float32 = 30
	sidebarTabHeight   float32 = 26
	sidebarTabIconSize float32 = 14
	// sidebarMarkSize is the dot on the Git button that says files are left
	// to read, and sidebarMarkInset how far in from the button's corner it sits.
	sidebarMarkSize   float32 = 7
	sidebarMarkInset  float32 = 4
	projectNameHeight float32 = 32
	minSidebarWidth   float32 = 240

	tabHeight   float32 = chromeControlHeight
	tabIconSize float32 = 13
	// inactiveTabIconAlpha quiets the icons of the tabs behind the chosen one,
	// as their names are.
	inactiveTabIconAlpha float32 = 0.72
	panelMargin          float32 = 8
	// panelGap is the space the elevated editor island keeps from the sidebar.
	panelGap float32 = 4
	// islandTopGap leaves subtle breathing room below the 48px glass header so
	// each floating island's top shadow renders unclipped.
	islandTopGap float32 = 2
	// splitIslandHalfGap pads each side of the invisible 1px split divider to
	// form a 9px translucent glass channel between independent split islands.
	splitIslandHalfGap float32 = 4
	treeRowInset       float32 = 8
	// tabTextLift raises a tab's name, whose lowercase letters sit below the
	// middle of its line, to the middle of the tab.
	tabTextLift float32 = 1
)

// view builds the window.
func (a *App) view(c *ui.Context) {
	a.pathPopover = nil
	a.look = a.lookFor(c.Theme())
	c.SetTheme(a.look.theme)
	c.SetMenuPresentation(ui.PopoverMenus)
	if a.usesVibrancy(c) {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(a.look.palette.sidebar)
	}
	defer a.grainView(c)
	a.toastsView(c)
	if a.root == "" {
		a.welcomeView(c)
		a.outlineView(c)
		a.settingsView(c)
		return
	}
	a.setWindowHidden(c.WindowHidden())
	a.sidebarWidth = max(a.sidebarWidth, minSidebarWidth)
	if a.sidebarHidden {
		a.mainView(c)
	} else {
		a.themedBox(c, a.shellTheme(c)).Fill().Children(func() {
			ui.Split(c, &a.sidebarWidth, func() {
				a.themedBox(c, a.look.theme).Fill().Children(func() { a.sidebarView(c) })
			}, func() {
				a.themedBox(c, a.look.theme).Fill().Children(func() { a.mainView(c) })
			}).Fill()
		})
	}
	a.quickOpenView(c)
	a.outlineView(c)
	a.projectSymbolsView(c)
	a.referencesView(c)
	a.settingsView(c)
	a.fileDialogView(c)
	a.closeTabAlert(c)
	a.closeWindowAlert(c)
	a.trackSession()
}

// sidebarView builds the full-height native Liquid Glass sidebar.
func (a *App) sidebarView(c *ui.Context) {
	colors := a.look.palette
	col := ui.Column(c).Fill()
	if !a.usesVibrancy(c) {
		col.Background(colors.sidebar)
	}
	col.Children(func() {
		a.sidebarHeaderView(c)
		a.projectNameView(c)
		a.sidebarContentView(c)
		a.sidebarFooterView(c)
	})
}

// sidebarContentView shows the sidebar's chosen view.
func (a *App) sidebarContentView(c *ui.Context) {
	switch a.sidebarTab {
	case sidebarSearch:
		a.findInFilesView(c)
	case sidebarChanges:
		a.changesPanelView(c)
	default:
		a.fileTreeView(c)
	}
}

// islandView builds an independent floating rounded island; when focused is
// true in a split layout, its rounded border takes a subtle luminous accent.
func (a *App) islandView(c *ui.Context, focused bool, content func()) {
	a.islandShell(c, focused).Children(content)
}

func (a *App) islandShell(c *ui.Context, focused bool) ui.Element {
	colors := a.look.palette
	borderColor := colors.chromeBorder
	if focused && c.WindowActive() {
		borderColor = colors.accent.Alpha(0.55)
	}
	stage := ui.Column(c).Fill().Clip().Radius(radiusCard).
		Background(colors.background).
		Border(1, borderColor)
	if a.usesVibrancy(c) {
		switch {
		case a.look.theme.Dark:
			stage.Shadow(0, 4, 18, 0, ui.RGBA(0, 0, 0, 0.38))
		case focused && c.WindowActive():
			stage.Shadow(0, 3, 14, 0, ui.RGBA(15, 23, 42, 0.11))
		default:
			stage.Shadow(0, 2, 12, 0, ui.RGBA(15, 23, 42, 0.08))
		}
	}
	return stage
}

// sidebarHeaderView puts the Liquid Glass navigation capsule beside macOS
// traffic lights, paired with a matching 32x32 circular Hide Sidebar button.
func (a *App) sidebarHeaderView(c *ui.Context) {
	bar := c.TitleBar()
	ui.Row(c).FillWidth().Height(sidebarHeaderHeight).Shrink(0).Gap(6).
		PaddingStart(bar.Left + controlsGap).PaddingEnd(10).
		AlignItems(ui.Center).DragWindow().Children(func() {
		a.sidebarGlassCapsule(c, func() {
			if a.sidebarTabView(c, symFiles, locales.TabFiles(), a.sidebarTab == sidebarFiles) {
				a.switchSidebarTab(sidebarFiles)
			}
			if a.sidebarTabView(c, symSearch, locales.TabSearch(), a.sidebarTab == sidebarSearch) {
				a.showFindInFiles()
			}
			if a.gitTabView(c, a.sidebarTab == sidebarChanges) {
				a.showChanges()
			}
		})
		ui.Spacer(c)
		if a.sidebarGlassIconButton(c, symSidebar, locales.HideSidebar()) {
			a.toggleSidebar()
		}
	})
}

// sidebarFooterView anchors Quick Open (32px recessed glass well) and Settings
// (32x32 borderless glass icon) aligned with the foot of the floating islands.
func (a *App) sidebarFooterView(c *ui.Context) {
	ui.Row(c).FillWidth().Height(sidebarFooterHeight).Shrink(0).Gap(6).
		Padding(4, 10, panelMargin, 12).AlignItems(ui.Center).Children(func() {
		a.quickOpenTriggerView(c)
		if a.sidebarGlassIconButtonDecorated(c, symSettings, locales.SettingsTitle(), func() { a.updateAvailableDot(c) }) {
			a.showSettings()
		}
	})
}

func (a *App) quickOpenTriggerView(c *ui.Context) {
	pill := ui.ButtonBase(c).Grow(1).Shrink(1).MinWidth(0).Height(chromeControlHeight).
		Padding(0, 11).Gap(6).Radius(radiusPill).Justify(ui.Start).AlignItems(ui.Center).
		Role(ui.RoleButton).Label(locales.GoToFile())
	hovered := pill.Hovered()
	a.styleGlassWell(pill, hovered)
	tint := a.vibrancyInk(hovered)
	if pill.Clicked() {
		a.showQuickOpen()
	}
	pill.Children(func() {
		chromeIconView(c, symSearch, 13, tint)
		ui.Text(c, locales.QuickOpenHint()).FontSize(smallFontSize).TextColor(tint).SingleLine().Shrink(1)
		ui.Spacer(c)
		if key := goToFileKeys.binding(a.settings).label(); key != "" {
			ui.Text(c, key).Font("monospace").FontSize(smallFontSize - 2).TextColor(a.vibrancyInk(false)).Shrink(0)
		}
	})
}

// projectNameView names the project on a line of its own, paired with a compact
// Git branch pill at rest and hover-reveal file tree tools when pointed at.
func (a *App) projectNameView(c *ui.Context) {
	colors := a.look.palette
	row := ui.Row(c).FillWidth().Height(projectNameHeight).Shrink(0).Padding(0, 10, 0, 14).Gap(6).
		AlignItems(ui.Center)
	showTools := row.Hovered() || row.FocusWithin()
	row.Children(func() {
		name := ui.Text(c, filepath.Base(a.root)).FontWeight(600).MaxLines(1).Shrink(1).MinWidth(0)
		sidebarTooltip(c, name, a.root, colors)
		if a.sidebarTab == sidebarFiles && !showTools && !a.review.notRepository {
			if branch := a.displayBranch(); branch != "" {
				a.sidebarBranchPill(c, branch)
			}
		}
		ui.Spacer(c)
		if a.sidebarTab == sidebarFiles {
			toolbar := ui.Row(c).AlignItems(ui.Center).Gap(2).Shrink(0)
			// Keep the buttons in the tab order and accessibility tree while
			// hidden, without reserving horizontal flex space from the title
			// and branch pill.
			if !showTools {
				toolbar.Absolute().Right(10).Opacity(0)
			}
			toolbar.Children(func() { a.fileTreeToolbarView(c) })
		}
	})
}

func (a *App) sidebarBranchPill(c *ui.Context, branch string) {
	pill := ui.ButtonBase(c).Height(20).Padding(0, 7).Gap(4).Radius(radiusPill).Shrink(1).MinWidth(0).
		AlignItems(ui.Center).Role(ui.RoleButton).Label(branch).Tooltip(locales.MenuShowChanges())
	hovered := pill.Hovered()
	pill.Background(a.sidebarPillFill(hovered))
	if pill.Clicked() {
		a.showChanges()
	}
	tint := a.vibrancyInk(hovered)
	pill.Children(func() {
		chromeIconView(c, symGit, 11, tint)
		ui.Text(c, branch).FontSize(smallFontSize - 1).TextColor(tint).SingleLine().Shrink(1).MinWidth(0)
	})
}

// sidebarTabView builds a button of the sidebar's views and reports a click.
func (a *App) sidebarTabView(c *ui.Context, icon chromeIcon, label string, active bool) bool {
	return a.sidebarButtonView(c, icon, label, active, func() {})
}

// gitTabView builds the Git page's button, with the unread dot while the page
// is not the one showing.
func (a *App) gitTabView(c *ui.Context, active bool) bool {
	return a.sidebarButtonView(c, symGit, gitTabLabel, active, func() {
		if !active {
			a.unreadMarkView(c)
		}
	})
}

// showSidebarButtonView builds the 32x32 circular glass button that brings the
// hidden sidebar back, carrying the Git button's unread dot.
func (a *App) showSidebarButtonView(c *ui.Context) bool {
	return a.sidebarGlassIconButtonDecorated(c, symSidebar, locales.ShowSidebar(), func() { a.unreadMarkView(c) })
}

// sidebarButtonView builds a 26px inner glass capsule icon button and reports a click.
func (a *App) sidebarButtonView(c *ui.Context, icon chromeIcon, label string, active bool, decoration func()) bool {
	colors := a.look.palette
	accent := a.activeAccent(c)
	button := ui.Box(c).Size(sidebarTabWidth, sidebarTabHeight).Center().Radius(sidebarTabHeight / 2).Label(label)
	sidebarTooltip(c, button, label, colors)
	color := a.vibrancyInk(false)
	switch {
	case active:
		a.styleActivePill(button)
		color = accent
	case button.Hovered():
		button.Background(colors.glassHover)
		color = colors.text
	}
	clicked := button.Clicked()
	button.Children(func() {
		chromeIconView(c, icon, sidebarTabIconSize, color)
		decoration()
	})
	return clicked
}

// unreadMarkView puts a quiet dot at the top right corner of the button it is
// in while the review has files left to read.
func (a *App) unreadMarkView(c *ui.Context) {
	if a.review.unread == 0 {
		return
	}
	ui.Box(c).Absolute().Top(sidebarMarkInset).Right(sidebarMarkInset).Size(sidebarMarkSize, sidebarMarkSize).
		Radius(sidebarMarkSize / 2).Background(a.activeAccent(c)).IgnoreInput(true).AccessHidden(true)
}

// sidebarTooltip names a sidebar button below it, clear of the window's controls
// above the sidebar.
func sidebarTooltip(c *ui.Context, button ui.Element, label string, colors palette) {
	ui.TooltipBase(c, button, func(tip ui.Element) {
		tip.AttachTo(button, ui.AnchorBottom, ui.AnchorTop).Margin(6, 0, 0, 0).Padding(4, 8).Radius(radiusSmall).
			Background(colors.text).TextColor(colors.background).FontSize(smallFontSize)
		tip.Children(func() { ui.Text(c, label) })
	})
}

func (a *App) fileTreeView(c *ui.Context) {
	treeTheme := a.look.tree
	if a.usesVibrancy(c) {
		treeTheme = a.look.treeGlass
	}
	a.themedBox(c, treeTheme).Grow(1).FillWidth().Children(func() {
		selected := a.selectedTreePath()
		_, listed := a.children["."]
		roots := a.childPaths(".")
		if len(roots) == 0 {
			a.treeRow = noRow
		}
		a.tree.List.Selected = &a.treeRow
		a.tree.List.DragRows = func(rows []int) any {
			if len(rows) == 0 {
				return nil
			}
			r := rows[0]
			if r < 0 || r >= a.tree.Rows() {
				return nil
			}
			item := a.tree.Item(r)
			if a.entries[item].IsDir {
				return nil
			}
			return paneDropPayload{relPath: item}
		}
		clicked := ""
		splitClicked := false
		tree := ui.Outline(c, &a.tree, roots, a.treeChildPaths, func(item string) {
			if clickedRow, alt := a.treeRowView(c, item); clickedRow {
				clicked = item
				splitClicked = alt
			}
		}).Grow(1).FillWidth().Padding(2, treeRowInset).Label(locales.TabFiles()).ContextMenu(func(m *ui.Menu) {
			a.fileMenu(m, ".")
		})
		if !listed {
			a.pruneOpenTreePaths()
		}
		if a.pendingReveal != "" {
			target := a.pendingReveal
			a.pendingReveal = ""
			if row := a.treeRowFor(target); row != noRow {
				a.tree.List.Choose(row)
				a.tree.List.ScrollIntoView(row)
				c.After(0)
			}
		}
		switch {
		case clicked != "":
			if splitClicked && !a.entries[clicked].IsDir {
				a.openFileInSplit(clicked, axisHorizontal)
			} else {
				a.clickTreeItem(clicked)
			}
		case tree.Changed():
			if c.Modifiers()&ui.Alt != 0 {
				if item := a.selectedTreePath(); item != "" && !a.entries[item].IsDir {
					a.openFileInSplit(item, axisHorizontal)
					break
				}
			}
			a.followTreeChoice()
		case selected != "" && a.treeRow == noRow:
			// The list follows its chosen row by key only so far; after a large
			// collapse the row may have moved farther, so it is found again.
			if row := a.treeRowFor(selected); row != noRow {
				a.tree.List.Choose(row)
				c.After(0)
			}
		}
	})
}

// treeChildPaths gives the tree a folder's children, and nothing for a file.
func (a *App) treeChildPaths(item string) []string {
	if !a.entries[item].IsDir {
		return nil
	}
	return a.childPaths(item)
}

// selectedTreePath returns the chosen row's path, empty when none is chosen.
func (a *App) selectedTreePath() string {
	if a.treeRow < 0 || a.treeRow >= a.tree.Rows() {
		return ""
	}
	return a.tree.Item(a.treeRow)
}

// treeRowFor returns the row that shows a path, noRow when it is hidden.
func (a *App) treeRowFor(item string) int {
	for row := range a.tree.Rows() {
		if a.tree.Item(row) == item {
			return row
		}
	}
	return noRow
}

// treeRowView builds one row of the tree and reports a click on it (and
// whether Option/Alt was held to open directly in a new split island).
func (a *App) treeRowView(c *ui.Context, item string) (bool, bool) {
	entry := a.entries[item]
	colors := a.look.palette
	ignored := a.treeRowIgnored(item)
	quiet := colors.muted.Alpha(ignoredRowAlpha)
	row := ui.Row(c).Grow(1).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
		a.treeIconView(c, item, entry.IsDir, ignored)
		name := ui.Text(c, entry.Name).MaxLines(1).Shrink(1)
		if color, changed := a.treeNameColor(item); changed {
			name.TextColor(color)
		} else if ignored {
			name.TextColor(quiet)
		}
		a.treeStatusView(c, item, entry.IsDir)
	}).ContextMenu(func(m *ui.Menu) {
		a.fileMenu(m, item)
	})
	clicked := row.RowClicked()
	alt := clicked && c.Modifiers()&ui.Alt != 0
	return clicked, alt
}

// clickTreeItem opens or closes a clicked folder, on every click of its row
// and not only the one that chooses it, and opens a clicked file.
func (a *App) clickTreeItem(item string) {
	if a.entries[item].IsDir {
		toggleOpen(&a.tree.Open, item)
		return
	}
	a.openFile(item)
}

// followTreeChoice opens the file the keys chose. A folder they choose stays
// as it is: Right and Left open and close it.
func (a *App) followTreeChoice() {
	item := a.selectedTreePath()
	if item == "" || a.entries[item].IsDir {
		return
	}
	a.openFile(item)
}

func toggleOpen(open *ui.Selection[string], item string) {
	if open.Has(item) {
		open.Remove(item)
		return
	}
	open.Add(item)
}

// chooseTab shows a tab and marks its file in the tree when the row shows.
func (a *App) chooseTab(index int) {
	if index < 0 || index >= len(a.documents) {
		return
	}
	a.revealDocument(a.documents[index])
}

// mainView anchors the unified 48px Liquid Glass tab bar aligned with the
// sidebar header, and floats one or more independent rounded islands below it.
func (a *App) mainView(c *ui.Context) {
	a.tabShortcuts(c)
	a.paneShortcuts(c)
	colors := a.look.palette
	wrap := ui.Column(c).Fill()
	if !a.usesVibrancy(c) {
		wrap.Background(colors.sidebar)
	}
	wrap.Children(func() {
		a.tabsView(c)
		a.stageAreaView(c)
	})
}

func (a *App) islandLeftPad() float32 {
	if a.sidebarHidden {
		return panelMargin
	}
	return panelGap
}

func (a *App) shellTheme(c *ui.Context) *ui.Theme {
	if a.usesVibrancy(c) {
		return a.look.shellGlass
	}
	return a.look.shell
}

// themedBox applies theme t to its subtree while keeping the wrapper element
// itself transparent over native macOS vibrancy, so t.Background stays opaque
// for tooltips, popovers, context menus, and controls.
func (a *App) themedBox(c *ui.Context, t *ui.Theme) ui.Element {
	box := ui.Themed(c, t)
	if a.usesVibrancy(c) {
		box.Background(ui.Transparent)
	}
	return box
}

// singleIslandContentView fills a single floating editor island.
func (a *App) singleIslandContentView(c *ui.Context, d *document) {
	if a.showsChange() {
		a.changeView(c)
		return
	}
	if a.showsCommit() {
		a.commitView(c)
		return
	}
	if d == nil {
		a.noFileView(c)
		return
	}
	a.pathBarView(c, d)
	a.conflictView(c, d)
	a.documentView(c, d)
	a.statusView(c, d)
}

// tabsView is the unified 48px Liquid Glass header aligned horizontally with
// the sidebar header: sidebar toggle (when collapsed), the tabs of the one
// island while the editor is not split (each island has its own strip once it
// is), and the contextual mode and split controls.
func (a *App) tabsView(c *ui.Context) {
	closeIdx := -1
	bar := c.TitleBar()
	leftPad := a.islandLeftPad()
	if a.sidebarHidden {
		leftPad = max(panelMargin, bar.Left+controlsGap)
	}
	rightPad := panelMargin
	if bar.Right > 0 {
		rightPad = max(panelMargin, bar.Right+controlsGap)
	}
	header := ui.Row(c).FillWidth().Height(headerHeight).Shrink(0).Gap(8).
		PaddingStart(leftPad).PaddingEnd(rightPad).
		AlignItems(ui.Center).
		DragWindow()
	root := a.panes.ensure()
	header.Children(func() {
		if a.sidebarHidden {
			if a.showSidebarButtonView(c) {
				a.toggleSidebar()
			}
		}
		if a.panes.isSplit() {
			if a.panes.zoomed != 0 {
				a.zoomedBadgeView(c)
			}
			ui.Spacer(c)
		} else {
			closeIdx = a.paneTabStrip(c, root, false)
		}
		a.stageRightControls(c)
	})
	if closeIdx >= 0 {
		a.requestClosePaneTab(root, closeIdx)
	}
}

func (a *App) zoomedBadgeView(c *ui.Context) {
	accent := a.activeAccent(c)
	pill := ui.ButtonBase(c).Height(chromeControlHeight-4).Padding(0, 10).Gap(5).Radius(radiusPill).Shrink(0).
		Center().Role(ui.RoleButton).Label(locales.MenuRestorePane()).Tooltip(locales.MenuRestorePane())
	pill.Background(accent.Alpha(0.14))
	if pill.Hovered() {
		pill.Background(accent.Alpha(0.22))
	}
	if pill.Clicked() {
		a.toggleZoomPane()
	}
	pill.Children(func() {
		chromeIconView(c, symRestorePane, 11, accent)
		ui.Text(c, locales.PaneZoomedBadge()).FontSize(smallFontSize - 1).FontWeight(500).TextColor(accent)
	})
}

func (a *App) navCapsuleButton(c *ui.Context, ico chromeIcon, label string, enabled bool) bool {
	colors := a.look.palette
	btn := ui.ButtonBase(c).Size(26, 26).Center().Radius(13).
		Role(ui.RoleButton).Label(label).Tooltip(label).Disabled(!enabled)
	tint := colors.muted
	switch {
	case !enabled:
		tint = colors.muted.Alpha(0.50)
	case btn.Hovered():
		btn.Background(colors.glassHover)
		tint = colors.text
	}
	clicked := enabled && btn.Clicked()
	btn.Children(func() {
		chromeIconView(c, ico, 12, tint)
	})
	return clicked
}

func (a *App) stageRightControls(c *ui.Context) {
	d := a.activeDocument()
	if !a.showsChange() && !a.showsCommit() {
		if d != nil {
			switch {
			case d.isMarkdown():
				a.markdownModeCapsule(c, d)
			case d.isSVG():
				a.svgModeCapsule(c, d)
			case d.isHTML():
				a.htmlBrowserCapsule(c, d)
			}
		}
		a.splitButtonsView(c)
	}
	if a.sidebarHidden {
		if a.sidebarGlassIconButton(c, symSettings, locales.SettingsTitle()) {
			a.showSettings()
		}
	}
}

func (a *App) markdownModeCapsule(c *ui.Context, d *document) {
	a.modePillSwitcher(c, &d.markdownView, []modeOption{
		{value: markdownPreview, label: locales.MarkdownPreview()},
		{value: markdownSplit, label: locales.MarkdownSplit()},
		{value: markdownSource, label: locales.MarkdownEdit()},
	})
}

func (a *App) svgModeCapsule(c *ui.Context, d *document) {
	a.modePillSwitcher(c, &d.markdownView, []modeOption{
		{value: markdownPreview, label: locales.MarkdownPreview()},
		{value: markdownSource, label: locales.MarkdownSource()},
	})
}

func (a *App) htmlBrowserCapsule(c *ui.Context, d *document) {
	label := locales.OpenInBrowser()
	tip := label
	if key := openInBrowserKeys.binding(a.settings).label(); key != "" {
		tip = label + "  " + key
	}
	btn := ui.ButtonBase(c).Height(chromeControlHeight).Padding(0, 11).Gap(5).Radius(radiusPill).Shrink(0).
		Center().Role(ui.RoleButton).Label(label).Tooltip(tip)
	hovered := btn.Hovered()
	a.styleGlassWell(btn, hovered)
	tint := a.vibrancyInk(hovered)
	if hovered {
		tint = a.look.palette.text
	}
	if btn.Clicked() {
		a.openDocumentInBrowser(d)
	}
	btn.Children(func() {
		chromeIconView(c, symBrowser, 13, tint)
		ui.Text(c, locales.OpenInBrowserShort()).FontSize(smallFontSize).FontWeight(500).TextColor(tint)
	})
}

type modeOption struct {
	value int
	label string
}

func (a *App) modePillSwitcher(c *ui.Context, current *int, options []modeOption) {
	colors := a.look.palette
	accent := a.activeAccent(c)
	a.sidebarGlassCapsule(c, func() {
		for _, opt := range options {
			active := *current == opt.value
			btn := ui.ButtonBase(c.Key(opt.label)).Height(26).Padding(0, 9).Radius(13).
				Center().Role(ui.RoleButton).Label(opt.label)
			tint := a.vibrancyInk(false)
			weight := 400
			switch {
			case active:
				a.styleActivePill(btn)
				tint = accent
				weight = 500
			case btn.Hovered():
				btn.Background(colors.glassHover)
				tint = colors.text
			}
			if btn.Clicked() {
				*current = opt.value
			}
			btn.Children(func() {
				ui.Text(c, opt.label).FontSize(smallFontSize).FontWeight(weight).TextColor(tint)
			})
		}
	})
}

// tabCloseView shows the unsaved mark of a tab until the pointer comes to
// the tab, and then its close button.
func (a *App) tabCloseView(c *ui.Context, d *document, showClose bool) bool {
	colors := a.look.palette
	button := ui.Box(c).Size(18, 18).Center().Radius(radiusSmall).Label(locales.ClosePath(d.path))
	if button.Hovered() {
		button.Background(colors.glassSelected)
	}
	clicked := button.Clicked()
	button.Children(func() {
		switch {
		case d.modified() && !button.Hovered():
			ui.Box(c).Size(6, 6).Radius(3).Background(a.activeAccent(c))
		case showClose:
			chromeIconView(c, symClose, 10, colors.muted)
		}
	})
	return clicked
}

// fitsInView reports whether every line of an editor shows at once, as
// laid out in the last frame.
func fitsInView(state *editor.State) bool {
	viewport := state.ViewportHeight()
	return viewport > 0 && state.LineTop(state.Buffer.LineCount()) <= viewport
}

// pathCrumbsView shows a file's path, its folders quieter than its name.
func (a *App) pathCrumbsView(c *ui.Context, relPath string) {
	colors := a.look.palette
	ui.Row(c).MinWidth(0).ClipX().Gap(5).AlignItems(ui.Center).Children(func() {
		for {
			part, rest, folder := strings.Cut(relPath, "/")
			text := ui.Text(c, part).FontSize(smallFontSize).MinWidth(0).MaxLines(1)
			if !folder {
				text.FontWeight(500)
				break
			}
			text.TextColor(colors.muted)
			ui.Text(c, "›").FontSize(smallFontSize).TextColor(colors.muted)
			relPath = rest
		}
	})
}

// pathBarView shows the contextual breadcrumb ribbon and document actions.
func (a *App) pathBarView(c *ui.Context, d *document) {
	colors := a.look.palette
	ui.Row(c).FillWidth().Height(pathBarHeight).Shrink(0).Gap(5).Padding(0, 12, 0, 14).
		AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.border).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
			if a.panes.isSplit() {
				ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(a.activeAccent(c)).AccessHidden(true)
			}
			if d.external {
				a.pathCrumbsView(c, d.displayPath())
			} else {
				a.pathLinksView(c, d.path)
			}
			a.symbolCrumbsView(c, d)
		})
		ui.Row(c).Shrink(0).Gap(4).AlignItems(ui.Center).Children(func() {
			if d.external {
				ui.Text(c, locales.ReadOnly()).FontSize(smallFontSize-1).TextColor(colors.muted).
					Padding(2, 7).Radius(radiusPill).Background(colors.elevated)
			}
			if d.isMarkdown() {
				a.markdownTOCButton(c, d)
			} else if d.editor != nil && !d.showsSVGPreview() {
				if a.pathBarButton(c, symOutline, locales.GoToSymbol(), false).Clicked() {
					a.showOutline()
				}
			}
			a.gitButtonsView(c, d)
		})
	})
}

// bannerView shows a message tinted with color, with actions at its end.
func (a *App) bannerView(c *ui.Context, message string, color ui.Color, actions func()) {
	ui.Row(c).FillWidth().Shrink(0).Gap(8).Padding(7, 14).AlignItems(ui.Center).Background(color.Alpha(0.1)).Children(func() {
		ui.Text(c, message).TextColor(color).Grow(1).Shrink(1)
		actions()
	})
}

// conflictView asks which version wins when the file on disk disagrees with
// the document.
func (a *App) conflictView(c *ui.Context, d *document) {
	if d.conflict == conflictNone {
		return
	}
	message, keep, drop := conflictWording(d.conflict)
	a.bannerView(c, message, a.look.palette.warning, func() {
		if ui.Button(c, drop).Clicked() {
			a.useDisk(d)
		}
		if d.editor == nil {
			return
		}
		if ui.PrimaryButton(c, keep).Clicked() {
			a.keepMine(d)
		}
	})
}

func conflictWording(kind conflict) (message string, keep string, drop string) {
	if kind == conflictRemoved {
		return locales.ConflictRemoved(), locales.RestoreFile(), locales.CloseTab()
	}
	return locales.ConflictChanged(), locales.KeepMine(), locales.UseDiskVersion()
}

// activePreviewScroll returns the ScrollState owned by the focused pane's
// active tab for d so every pane keeps an independent handle and position.
func (a *App) activePreviewScroll(d *document) *ui.ScrollState {
	if tab := a.focusedPane().activeTab(); tab != nil && tab.doc == d {
		return &tab.previewScroll
	}
	return &d.previewScroll
}

// documentView shows the active document in the focused pane.
func (a *App) documentView(c *ui.Context, d *document) {
	c.Key(d.path)
	a.followLineBaseline(d)
	a.syncDiagnostics(c, d)
	if d.showsMarkdownSplit() {
		a.markdownSplitView(c, d)
		return
	}
	if a.documentPreviewView(c, d, a.activePreviewScroll(d)) {
		a.forgetCaretWord()
		return
	}
	if d.scrollPending && d.editor.ViewportHeight() > 0 {
		d.editor.SetScrollY(d.restoredScroll)
		d.scrollPending = false
	}
	a.markCaretWord(d.editor)
	a.codeView(c, d.editor, &d.focus)
	if d.scrollPending {
		c.After(0)
	}
}

// documentPreviewView shows an image or rendered Markdown, and reports
// whether the document shows one rather than its text.
func (a *App) documentPreviewView(c *ui.Context, d *document, previewScroll *ui.ScrollState) bool {
	switch {
	case d.isRasterImage():
		a.rasterImageView(c, d)
		return true
	case d.showsSVGPreview():
		a.svgImageView(c, d)
		return true
	case d.showsPreview():
		a.markdownRenderedPane(c, d, previewScroll)
		return true
	}
	return false
}

// markdownRenderedPane renders Markdown with a soft macOS top scroll edge.
func (a *App) markdownRenderedPane(c *ui.Context, d *document, previewScroll *ui.ScrollState) {
	d.markdownOptions.Theme = a.look.markdown
	ui.Box(c).Grow(1).FillWidth().Clip().Children(func() {
		ui.Scroll(c).TrackScroll(previewScroll).Fill().Padding(readingPadTop, readingPadSide).AlignItems(ui.Center).Children(func() {
			a.markdownPreviewView(c, d, func(body string) ui.Element { return markdown.View(c, body, d.markdownOptions) })
		})
		a.scrollEdgeTop(c, a.look.palette.background, 20)
	})
}

// markdownSplitIslandsView floats Markdown source and live rendered preview as
// two independent rounded islands separated by a translucent glass channel.
func (a *App) markdownSplitIslandsView(c *ui.Context, d *document) {
	if d.markdownSplitPercent <= 0 {
		d.markdownSplitPercent = initialSplitPercent
	}
	leftPad := a.islandLeftPad()
	a.themedBox(c, a.shellTheme(c)).Grow(1).FillWidth().Children(func() {
		ui.SplitPercent(c, &d.markdownSplitPercent, func() {
			a.themedBox(c, a.look.theme).Fill().Padding(islandTopGap, splitIslandHalfGap, panelMargin, leftPad).Children(func() {
				a.islandView(c, false, func() {
					c.Key(d.path + ":md-source")
					a.followLineBaseline(d)
					a.syncDiagnostics(c, d)
					a.pathBarView(c, d)
					a.conflictView(c, d)
					if d.scrollPending && d.editor.ViewportHeight() > 0 {
						d.editor.SetScrollY(d.restoredScroll)
						d.scrollPending = false
					}
					a.markCaretWord(d.editor)
					a.codeView(c, d.editor, &d.focus)
					a.statusView(c, d)
				})
			})
		}, func() {
			a.themedBox(c, a.look.theme).Fill().Padding(islandTopGap, panelMargin, panelMargin, splitIslandHalfGap).Children(func() {
				a.islandView(c, false, func() {
					a.markdownPreviewHeaderView(c, d)
					a.markdownRenderedPane(c, d, a.activePreviewScroll(d))
					a.otherStatusView(c, d, true)
				})
			})
		}).Fill()
	})
	if d.scrollPending {
		c.After(0)
	}
}

func (a *App) markdownPreviewHeaderView(c *ui.Context, d *document) {
	colors := a.look.palette
	ui.Row(c).FillWidth().Height(pathBarHeight).Shrink(0).Gap(6).Padding(0, 12, 0, 14).
		AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(colors.border).Children(func() {
		chromeIconView(c, symBook, 13, colors.muted)
		ui.Text(c, d.name()).FontSize(smallFontSize).FontWeight(500).TextColor(colors.muted).MaxLines(1).Shrink(1)
		ui.Spacer(c)
		ui.Text(c, locales.MarkdownPreview()).FontSize(smallFontSize - 1).TextColor(colors.muted).Shrink(0)
	})
}

// markdownSplitView shows Markdown source on the left and live rendered preview on the right.
func (a *App) markdownSplitView(c *ui.Context, d *document) {
	if d.markdownSplitPercent <= 0 {
		d.markdownSplitPercent = initialSplitPercent
	}
	ui.SplitPercent(c, &d.markdownSplitPercent, func() {
		ui.Column(c).Fill().Children(func() {
			if d.scrollPending && d.editor.ViewportHeight() > 0 {
				d.editor.SetScrollY(d.restoredScroll)
				d.scrollPending = false
			}
			a.markCaretWord(d.editor)
			a.codeView(c, d.editor, &d.focus)
		})
	}, func() {
		ui.Column(c).Fill().Children(func() {
			a.markdownRenderedPane(c, d, a.activePreviewScroll(d))
		})
	}).Grow(1).FillWidth()
	if d.scrollPending {
		c.After(0)
	}
}

// codeView shows an editor with the current settings and Liquid Glass overlays.
func (a *App) codeView(c *ui.Context, state *editor.State, focus *ui.Handle) {
	state.Theme = a.look.code
	a.applyEditorSettings(state)
	a.attachEditorOverlays(state)
	state.NoScrollPastEnd = fitsInView(state)
	editor.View(c, state).Bind(focus).Grow(1).FillWidth()
}

func (a *App) statusView(c *ui.Context, d *document) {
	colors := a.look.palette
	item := func(text string) {
		ui.Text(c, text).FontSize(smallFontSize - 1).TextColor(colors.muted)
	}
	if d.isRasterImage() || d.showsSVGPreview() {
		ui.Row(c).FillWidth().Height(statusBarHeight).Shrink(0).Gap(10).Padding(0, 12).
			AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(colors.border).Children(func() {
			a.statusGitPill(c)
			ui.Spacer(c)
			item(d.image.status())
		})
		return
	}
	position := d.editor.CursorPos()
	language := locales.PlainText()
	if l := d.editor.Buffer.Language(); l != nil {
		language = l.Name
	}
	state := locales.StatusSaved()
	dotColor := colors.added
	if d.modified() {
		state = locales.StatusEdited()
		dotColor = colors.warning
	}
	ui.Row(c).FillWidth().Height(statusBarHeight).Shrink(0).Gap(10).Padding(0, 12).
		AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(colors.border).Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(dotColor)
			item(state)
		})
		a.statusGitPill(c)
		a.statusLSPPill(c, d)
		if a.definition.pending {
			item(locales.FindingDefinition())
		}
		ui.Spacer(c)
		posBtn := ui.ButtonBase(c).Height(20).Padding(0, 6).Radius(radiusPill).
			Center().Role(ui.RoleButton).Label(locales.MenuGoToLine())
		if posBtn.Hovered() {
			posBtn.Background(colors.glassHover)
		}
		if posBtn.Clicked() {
			a.showGoToLine()
		}
		posBtn.Children(func() {
			item(locales.CursorPosition(position.Line+1, position.Col+1))
		})
		item(locales.LineCount(d.editor.Buffer.LineCount()))
		a.statusWrapPill(c)
		ui.Text(c, language).FontSize(smallFontSize - 1).FontWeight(500).TextColor(colors.text)
	})
}

func (a *App) statusGitPill(c *ui.Context) {
	if !a.inGit() || a.review.head.Branch == "" {
		return
	}
	colors := a.look.palette
	pill := ui.ButtonBase(c).Height(20).Padding(0, 7).Gap(4).Radius(radiusPill).Shrink(0).
		AlignItems(ui.Center).Role(ui.RoleButton).Label(a.review.head.Branch).Tooltip(locales.MenuShowChanges())
	if pill.Hovered() {
		pill.Background(colors.glassHover)
	}
	if pill.Clicked() {
		a.showChanges()
	}
	pill.Children(func() {
		chromeIconView(c, symGit, 11, colors.muted)
		ui.Text(c, a.review.head.Branch).FontSize(smallFontSize - 1).TextColor(colors.muted).MaxLines(1)
		if a.review.unread > 0 {
			ui.Text(c, fmt.Sprintf("· %s", locales.UnreadChangesCount(a.review.unread))).
				FontSize(smallFontSize - 1).FontWeight(500).TextColor(a.activeAccent(c)).MaxLines(1)
		}
	})
}

func (a *App) statusWrapPill(c *ui.Context) {
	colors := a.look.palette
	pill := ui.ButtonBase(c).Height(20).Padding(0, 7).Gap(3).Radius(radiusPill).Shrink(0).
		AlignItems(ui.Center).Role(ui.RoleButton).Label(locales.SettingWrap()).Tooltip(locales.SettingWrap())
	tint := colors.muted
	switch {
	case a.settings.WordWrap:
		pill.Background(colors.accent.Alpha(0.12))
		tint = a.activeAccent(c)
	case pill.Hovered():
		pill.Background(colors.glassHover)
		tint = colors.text
	}
	if pill.Clicked() {
		next := a.settings
		next.WordWrap = !next.WordWrap
		a.updateSettings(next)
	}
	pill.Children(func() {
		chromeIconView(c, symWrap, 11, tint)
		ui.Text(c, locales.WordWrapShort()).FontSize(smallFontSize - 1).TextColor(tint)
	})
}

const (
	alertDiscard int = 1
	alertSave    int = 2
)

func (a *App) closeTabAlert(c *ui.Context) {
	if a.closingDocument == nil {
		return
	}
	d := a.closingDocument
	title := locales.SaveChangesTo(d.name())
	proceed := false
	switch ui.AlertDialog(c, &a.askCloseTab, title, locales.UnsavedDetail(), locales.Cancel(), locales.DontSave(), locales.Save()) {
	case alertDiscard:
		a.closeTab(d)
		proceed = true
	case alertSave:
		if err := a.save(d); err != nil {
			a.notice = saveFailure(d.name(), err)
			a.pendingClose = nil
		} else {
			a.closeTab(d)
			proceed = true
		}
	}
	if !a.askCloseTab {
		a.closingDocument = nil
		if proceed {
			a.continuePendingClose()
		} else {
			a.pendingClose = nil
		}
	}
}

func (a *App) closeWindowAlert(c *ui.Context) {
	if !a.askCloseWindow {
		return
	}
	switch ui.AlertDialog(c, &a.askCloseWindow, locales.SaveBeforeClosing(), locales.UnsavedDetail(), locales.Cancel(), locales.DontSave(), locales.SaveAll()) {
	case alertDiscard:
		a.confirmCloseWindow()
	case alertSave:
		if a.saveAll() {
			a.confirmCloseWindow()
		}
	}
}
