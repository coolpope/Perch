package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/marukolibro/Perch/internal/lsp"
	"github.com/marukolibro/Perch/internal/settings"
	"github.com/marukolibro/Perch/locales"
)

func TestVibrancyAndMaterialMapping(t *testing.T) {
	if vibrancyFor(settings.MaterialGlass) != mygo.VibrancyGlass {
		t.Fatalf("MaterialGlass -> %v", vibrancyFor(settings.MaterialGlass))
	}
	if vibrancyFor(settings.MaterialSidebar) != mygo.VibrancySidebar {
		t.Fatalf("MaterialSidebar -> %v", vibrancyFor(settings.MaterialSidebar))
	}
	if vibrancyFor(settings.MaterialSolid) != mygo.VibrancyNone {
		t.Fatalf("MaterialSolid -> %v", vibrancyFor(settings.MaterialSolid))
	}
	if vibrancyTintFor(settings.ThemeGrokBot, settings.MaterialSolid) != "" {
		t.Error("solid material should not emit glass tint")
	}
	if vibrancyTintFor(settings.ThemePerch, settings.MaterialGlass) == "" {
		t.Error("glass material should emit adaptive vibrancy tint")
	}

	a := New()
	if !a.usesGlassChrome() {
		t.Error("default MaterialGlass should enable glass chrome")
	}
	a.settings.Material = settings.MaterialSolid
	if a.usesGlassChrome() {
		t.Error("MaterialSolid should disable glass chrome")
	}
}

func TestDesktopHandleOpenPathQueuesAndResolvesFoldersAndFiles(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	writeFile(t, dirA, "alpha.go", "package alpha\n")
	writeFile(t, dirB, "beta.go", "package beta\n")

	d := NewDesktop()
	// Before Start, paths arriving from macOS Dock drops are queued.
	d.HandleOpenPath(dirA)
	d.HandleOpenPath(dirA) // duplicate ignored
	if len(d.pendingPaths) != 1 || d.pendingPaths[0] != dirA {
		t.Fatalf("pendingPaths = %v, want [%s]", d.pendingPaths, dirA)
	}

	// Collect startup targets merges CLI args (os.Args[1:]) + pendingPaths without duplicates.
	collected := d.collectStartupTargets([]string{dirB}, "")
	if len(collected) != 2 || len(d.pendingPaths) != 0 {
		t.Fatalf("collected = %+v, remaining = %v", collected, d.pendingPaths)
	}

	// Verify openPath logic against an open App without requiring a live native window.
	a := New()
	if err := a.loadFolder(dirA); err != nil {
		t.Fatal(err)
	}
	d.windows = []*App{a}
	d.started = true

	// Dropping a file inside an already open workspace opens it as a tab in that window.
	d.openPath(nil, filepath.Join(dirA, "alpha.go"))
	if active := a.activeDocument(); active == nil || active.path != "alpha.go" {
		t.Fatalf("active after file drop = %v, want alpha.go", active)
	}

	// Dropping a nonexistent path does not panic or close the existing workspace.
	d.openPath(nil, filepath.Join(dirA, "missing-file.go"))
	if a.root == "" {
		t.Fatal("root cleared on invalid drop")
	}
	_ = os.MkdirAll(filepath.Join(dirA, "sub"), 0o755)
}

func TestMarkdownThreeModesAndTOCAnchorJump(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "notes.md", "---\ntitle: Perch\n---\n\n# Overview\n\nIntro text.\n\n## Architecture\n\nDetails here.\n")
	a, tester := openWorkspace(t, root)
	a.openFile("notes.md")
	tester.Frame()

	d := a.activeDocument()
	if !d.showsPreview() {
		t.Fatal("expected Markdown to open in Preview mode")
	}

	// Open TOC popover while in Preview and jump to Architecture: stays in Preview and sets Anchor!
	if err := tester.Click(locales.TableOfContents()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !d.tocOpen {
		t.Fatal("TOC popover did not open")
	}
	prevVer := d.markdownOptions.AnchorVersion
	tocItem, found := tester.AccessByRole(ui.RoleButton, "Architecture")
	if !found {
		t.Fatalf("TOC Architecture button not found: %q", tester.Texts())
	}
	tester.ClickAt(tocItem.Bounds.X+tocItem.Bounds.W/2, tocItem.Bounds.Y+tocItem.Bounds.H/2)
	tester.Frame()
	if !d.showsPreview() {
		t.Fatal("TOC click in Preview mode should keep Preview active")
	}
	if d.markdownOptions.Anchor != "architecture" || d.markdownOptions.AnchorVersion != prevVer+1 {
		t.Fatalf("anchor = %q (ver %d), want architecture (%d)", d.markdownOptions.Anchor, d.markdownOptions.AnchorVersion, prevVer+1)
	}

	// Switch to Markdown Split mode via the floating header capsule.
	if err := tester.Click(locales.MarkdownSplit()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !d.showsMarkdownSplit() {
		t.Fatal("clicking Split did not enter markdownSplit mode")
	}

	// Jump via TOC in Split mode: updates BOTH Preview anchor AND Source caret.
	a.jumpToMarkdownHeading(d, outlineSymbol{name: "Overview", level: 1, span: lsp.Range{Start: lsp.Position{Line: 4}}})
	if d.markdownOptions.Anchor != "overview" || d.editor.CursorPos().Line != 4 {
		t.Fatalf("split TOC jump: anchor=%q line=%d", d.markdownOptions.Anchor, d.editor.CursorPos().Line)
	}

	// Internal #anchor link jumps in-place without leaving Preview.
	d.markdownView = markdownPreview
	verBefore := d.markdownOptions.AnchorVersion
	a.openLink(d, "#architecture")
	if d.markdownOptions.Anchor != "architecture" || d.markdownOptions.AnchorVersion != verBefore+1 {
		t.Fatalf("openLink #architecture: anchor=%q ver=%d", d.markdownOptions.Anchor, d.markdownOptions.AnchorVersion)
	}

	// Switch to Source/Edit mode via capsule.
	if err := tester.Click(locales.MarkdownEdit()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if d.markdownView != markdownSource {
		t.Fatalf("markdownView = %d, want markdownSource", d.markdownView)
	}
}

func TestSplitSwapDragAndIndependentMarkdownView(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "doc.md", "# Title\n\nBody.\n")
	writeFile(t, root, "code.go", "package demo\n\nfunc main() {}\n")
	a, tester := openWorkspace(t, root)
	a.openFile("doc.md")
	a.openFile("code.go")
	a.chooseTab(0) // active = doc.md (Preview)
	tester.Frame()

	leftID := a.focusedPane().id
	docMD := a.documents[0]
	docGo := a.documents[1]

	// Drag-drop code.go tab onto the right edge of the single island -> splits and moves tab!
	a.moveTabToDrop(leftID, docGo, leftID, dropRight)
	tester.Frame()
	if !a.panes.isSplit() || a.panes.leafCount() != 2 {
		t.Fatalf("moveTabToDrop did not create 2 panes: leaves=%d", a.panes.leafCount())
	}
	rightID := a.focusedPane().id
	if a.panes.findLeaf(leftID).activeDoc() != docMD || a.panes.findLeaf(rightID).activeDoc() != docGo {
		t.Fatalf("pane docs after drag-split: left=%v right=%v", a.panes.findLeaf(leftID).activeDoc(), a.panes.findLeaf(rightID).activeDoc())
	}

	// Swap panes trades first and second in the parent branch without changing focus.
	a.swapPanes()
	tester.Frame()
	if a.panes.root.first.id != rightID || a.focusedPane().id != rightID {
		t.Fatalf("after swapPanes: first=%d focused=%d, want %d", a.panes.root.first.id, a.focusedPane().id, rightID)
	}

	// Open doc.md in the right pane as well and switch only the right pane's tab
	// to Source while the left pane stays in Preview.
	a.openFile("doc.md")
	a.activeDocument().markdownView = markdownSource
	tester.Frame()
	a.focusPane(leftID)
	tester.Frame()
	if a.activeDocument().markdownView != markdownPreview {
		t.Fatalf("left pane Markdown view = %d, want Preview", a.activeDocument().markdownView)
	}
	a.focusPane(rightID)
	tester.Frame()
	if a.activeDocument().markdownView != markdownSource {
		t.Fatalf("right pane Markdown view = %d, want Source", a.activeDocument().markdownView)
	}

	// Drop a file from the sidebar onto the bottom edge -> creates 3rd island cleanly.
	a.dropFileOnPane("code.go", rightID, dropBottom)
	tester.Frame()
	if a.panes.leafCount() != 3 || a.activeDocument() != docGo {
		t.Fatalf("dropFileOnPane bottom: leaves=%d active=%v", a.panes.leafCount(), a.activeDocument())
	}
}

func TestLSPDiagnosticsAndCompletionConversion(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "main.go", "package main\n\nfunc main() {\n\tbad()\n}\n")
	a, tester := openWorkspace(t, root)
	a.openFile("main.go")
	tester.Frame()

	d := a.activeDocument()
	a.applyDiagnostics(d.absolutePath(a.root), []lsp.Diagnostic{
		{Range: lsp.Range{Start: lsp.Position{Line: 3, Character: 1}, End: lsp.Position{Line: 3, Character: 4}}, Severity: lsp.DiagnosticError, Message: "undefined: bad"},
		{Range: lsp.Range{Start: lsp.Position{Line: 2, Character: 0}, End: lsp.Position{Line: 2, Character: 4}}, Severity: lsp.DiagnosticWarning, Message: "warning sample"},
		{Range: lsp.Range{Start: lsp.Position{Line: 0, Character: 0}, End: lsp.Position{Line: 0, Character: 7}}, Severity: lsp.DiagnosticError, Message: "second error"},
	})
	if d.diagErrors != 2 || d.diagWarnings != 1 {
		t.Fatalf("diagnostics counts = (%d, %d), want (2, 1)", d.diagErrors, d.diagWarnings)
	}
	if !tester.HasText("gopls") {
		t.Fatalf("status bar missing gopls pill: %q", tester.Texts())
	}

	// Verify snippet & kind conversion.
	converted := convertCompletions([]lsp.CompletionItem{
		{Label: "Println", Kind: lsp.CompletionFunction, InsertText: "Println(${1:x})$0", IsSnippet: true},
		{Label: "MyType", Kind: lsp.CompletionStruct, InsertText: "MyType"},
	})
	if len(converted) != 2 || converted[0].Snippet == nil || converted[0].Kind != editor.CompletionFunction {
		t.Fatalf("converted[0] = %+v", converted[0])
	}
	if converted[1].Insert != "MyType" || converted[1].Kind != editor.CompletionType {
		t.Fatalf("converted[1] = %+v", converted[1])
	}
}

func TestLiquidGlassShellIsTransparentAndControlsUniform(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "main.go", "package main\n\nfunc main() {}\n")
	writeFile(t, root, "README.md", "# Perch\n\nNotes.\n")
	writeFile(t, root, ".git/HEAD", "ref: refs/heads/main\n")

	a := New()
	if err := a.loadFolder(root); err != nil {
		t.Fatal(err)
	}
	a.openFile("main.go")
	a.openFile("README.md")

	tester := ui.NewTester(a.view, 1180, 720)
	tester.SetVibrancy(true)
	tester.SetTitleBar(ui.TitleBar{Left: 78, Height: 48})
	tester.Frame()

	// 1. Branch badge should show immediately from .git/HEAD without running git.
	if a.displayBranch() != "main" {
		t.Fatalf("displayBranch() = %q, want main", a.displayBranch())
	}
	if !tester.HasText("main") {
		t.Fatalf("sidebar missing branch pill 'main': %q", tester.Texts())
	}

	// 2. Native glass vibrancy must NOT be painted over by opaque backgrounds on
	// the sidebar, split divider, or outer 8px stage margins.
	img := tester.Image()
	alphaAt := func(x, y int) uint8 {
		_, _, _, alpha := img.At(x, y).RGBA()
		return uint8(alpha >> 8)
	}
	probes := []struct {
		name     string
		x, y     int
		maxAlpha uint8
	}{
		{"sidebar empty area", 120, 420, 0},
		{"split boundary", int(a.sidebarWidth), 420, 0},
		{"top glass tab bar", 900, 12, 0},
		// Stage margins stay transparent to native glass, receiving only the
		// floating editor island's soft drop shadow.
		{"bottom stage margin", int(a.sidebarWidth) + 120, 717, 24},
		{"right stage margin", 1177, 360, 16},
	}
	for _, p := range probes {
		if got := alphaAt(p.x, p.y); got > p.maxAlpha {
			t.Errorf("%s (%d,%d) alpha = %d, want <= %d (transparent for native glass)", p.name, p.x, p.y, got, p.maxAlpha)
		}
	}

	// 3. Editor island interior must remain crisp opaque surface.
	if got := alphaAt(int(a.sidebarWidth)+160, 260); got != 255 {
		t.Errorf("editor island interior alpha = %d, want 255", got)
	}

	// 4. Split Right and Split Down must render independent floating islands
	// separated by a transparent glass channel (no hard solid divider).
	a.splitRight()
	a.hideQuickOpen()
	a.openFile("main.go")
	tester.Frame()
	splitImg := tester.Image()
	splitAlpha := func(x, y int) uint8 {
		_, _, _, alpha := splitImg.At(x, y).RGBA()
		return uint8(alpha >> 8)
	}
	midX := int(a.sidebarWidth) + (1180-int(a.sidebarWidth))/2
	if got := splitAlpha(midX, 360); got > 28 {
		t.Errorf("split-right channel (%d,360) alpha = %d, want <= 28 (independent islands over glass)", midX, got)
	}
	if got := splitAlpha(midX-120, 360); got != 255 {
		t.Errorf("left split island interior alpha = %d, want 255", got)
	}
	if got := splitAlpha(midX+120, 360); got != 255 {
		t.Errorf("right split island interior alpha = %d, want 255", got)
	}

	a.splitDown()
	a.hideQuickOpen()
	a.openFile("README.md")
	tester.Frame()
	downImg := tester.Image()
	rightMidX := midX + (1180-midX)/2
	_, _, _, downAlpha := downImg.At(rightMidX, int(headerHeight)+(720-int(headerHeight))/2).RGBA()
	if got := uint8(downAlpha >> 8); got > 28 {
		t.Errorf("split-down channel alpha = %d, want <= 28 (independent stacked islands over glass)", got)
	}
	a.closeFocusedPane()
	a.closeFocusedPane()
	tester.Frame()

	// 5. Unified 32px chrome control sizing and vertical alignment across
	// sidebar header, main glass tab bar, and sidebar footer.
	hideBtn, ok := tester.Find(locales.HideSidebar())
	if !ok {
		t.Fatalf("HideSidebar button not found")
	}
	splitBtn, ok := tester.Find(splitRightKeys.label())
	if !ok {
		t.Fatalf("SplitRight button not found")
	}
	quickBtn, ok := tester.Find(locales.GoToFile())
	if !ok {
		t.Fatalf("QuickOpen button not found")
	}
	settingsBtn, ok := tester.Find(locales.SettingsTitle())
	if !ok {
		t.Fatalf("Settings button not found")
	}
	if hideBtn.W != chromeControlHeight || hideBtn.H != chromeControlHeight {
		t.Errorf("HideSidebar bounds = %+v, want %.0fx%.0f", hideBtn, chromeControlHeight, chromeControlHeight)
	}
	// HideSidebar and SplitRight buttons both sit directly at the unified 32px height.
	if hideBtn.Y != splitBtn.Y || splitBtn.H != chromeControlHeight {
		t.Errorf("top bar vertical alignment mismatch: HideSidebar=%+v vs SplitRight=%+v", hideBtn, splitBtn)
	}
	if quickBtn.H != chromeControlHeight {
		t.Errorf("QuickOpen height = %.1f, want %.1f", quickBtn.H, chromeControlHeight)
	}
	if settingsBtn.W != chromeControlHeight || settingsBtn.H != chromeControlHeight {
		t.Errorf("Settings bounds = %+v, want %.0fx%.0f", settingsBtn, chromeControlHeight, chromeControlHeight)
	}
	if quickBtn.Y != settingsBtn.Y {
		t.Errorf("footer vertical mismatch: QuickOpen.Y=%.1f vs Settings.Y=%.1f", quickBtn.Y, settingsBtn.Y)
	}
}

func TestTooltipsAndPopoversRenderVisibleUnderVibrancy(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "doc.md", "# Title\n\n## Section\n\nBody.\n")
	a := New()
	if err := a.loadFolder(root); err != nil {
		t.Fatal(err)
	}
	a.openFile("doc.md")

	tester := ui.NewTester(a.view, 1180, 720)
	tester.SetVibrancy(true)
	tester.SetTitleBar(ui.TitleBar{Left: 78, Height: 48})
	tester.Frame()

	// Every ui.Theme must keep an opaque Background so MyGo's tooltips,
	// popovers, context menus, and controls never render transparent text or boxes.
	if a.look.theme.Background.A != 255 || a.look.treeGlass.Background.A != 255 || a.look.shellGlass.Background.A != 255 {
		t.Fatalf("theme backgrounds must stay opaque: theme=%+v treeGlass=%+v shellGlass=%+v",
			a.look.theme.Background, a.look.treeGlass.Background, a.look.shellGlass.Background)
	}

	// Hover Split Down button in top-right and verify its tooltip paints visible
	// bright text on dark background (not a solid empty black box).
	splitDownBtn, ok := tester.Find(splitDownKeys.label())
	if !ok {
		t.Fatal("SplitDown button not found")
	}
	tester.Move(splitDownBtn.X+splitDownBtn.W/2, splitDownBtn.Y+splitDownBtn.H/2)
	tester.Advance(time.Second)
	tester.Frame()

	tip, shown := tester.AccessByRole(ui.RoleTooltip, "")
	if !shown {
		t.Fatal("SplitDown tooltip did not show after hover")
	}
	img := tester.Image()
	brightTextPixels := 0
	for y := int(tip.Bounds.Y) + 2; y < int(tip.Bounds.Y+tip.Bounds.H)-2; y++ {
		for x := int(tip.Bounds.X) + 2; x < int(tip.Bounds.X+tip.Bounds.W)-2; x++ {
			r, g, b, alpha := img.At(x, y).RGBA()
			if uint8(alpha>>8) > 200 && uint8(r>>8) > 180 && uint8(g>>8) > 180 && uint8(b>>8) > 180 {
				brightTextPixels++
			}
		}
	}
	if brightTextPixels < 15 {
		t.Fatalf("SplitDown tooltip (%+v) has only %d visible light text pixels — text may be invisible", tip.Bounds, brightTextPixels)
	}

	// Open Markdown TOC popover under vibrancy and verify its panel is opaque.
	if err := tester.Click(locales.TableOfContents()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	secBtn, found := tester.AccessByRole(ui.RoleButton, "Section")
	if !found {
		t.Fatal("TOC Section row not found in popover")
	}
	popImg := tester.Image()
	_, _, _, popAlpha := popImg.At(int(secBtn.Bounds.X+secBtn.Bounds.W-4), int(secBtn.Bounds.Y+secBtn.Bounds.H/2)).RGBA()
	if uint8(popAlpha>>8) != 255 {
		t.Fatalf("TOC popover alpha = %d, want 255 (opaque popover surface)", uint8(popAlpha>>8))
	}
}
