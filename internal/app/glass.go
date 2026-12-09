package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/marukolibro/Perch/internal/settings"
)

// chromeControlHeight is the unified height of every floating glass capsule
// and standalone circular/pill chrome button across sidebar and stage headers.
const chromeControlHeight float32 = 32

// chromeIcon pairs an Apple SF Symbol (drawn natively on macOS via AppKit with
// bounded LRU caching) with a Lucide SVG fallback for other platforms.
type chromeIcon struct {
	symbol string
	svg    *ui.SVG
}

var (
	symFiles        = chromeIcon{"folder", iconFiles}
	symSearch       = chromeIcon{"magnifyingglass", iconSearch}
	symGit          = chromeIcon{"arrow.triangle.branch", iconChanges}
	symSettings     = chromeIcon{"gearshape", iconSettings}
	symSidebar      = chromeIcon{"sidebar.left", iconSidebar}
	symSplitRight   = chromeIcon{"rectangle.split.2x1", iconColumns}
	symSplitDown    = chromeIcon{"rectangle.split.1x2", iconRows}
	symSwap         = chromeIcon{"arrow.left.arrow.right", iconSwap}
	symClose        = chromeIcon{"xmark", iconClose}
	symOutline      = chromeIcon{"list.bullet.indent", iconOutline}
	symBlame        = chromeIcon{"person.text.rectangle", iconBlame}
	symHistory      = chromeIcon{"clock.arrow.circlepath", iconHistory}
	symFilePlus     = chromeIcon{"doc.badge.plus", iconFilePlus}
	symFolderPlus   = chromeIcon{"folder.badge.plus", iconFolderPlus}
	symLocate       = chromeIcon{"scope", iconLocate}
	symRefresh      = chromeIcon{"arrow.clockwise", iconRefresh}
	symCollapse     = chromeIcon{"rectangle.compress.vertical", iconCollapse}
	symFilter       = chromeIcon{"line.3.horizontal.decrease", iconFilter}
	symTree         = chromeIcon{"list.bullet.indent", iconTree}
	symEyeOff       = chromeIcon{"eye.slash", iconEyeOff}
	symWorktrees    = chromeIcon{"square.stack.3d.up", iconWorktrees}
	symCircle       = chromeIcon{"circle", iconCircle}
	symCheck        = chromeIcon{"checkmark.circle.fill", iconCheck}
	symChevronRight = chromeIcon{"chevron.right", iconChevronRight}
	symChevronDown  = chromeIcon{"chevron.down", iconChevronDown}
	symArrowUp      = chromeIcon{"chevron.up", iconArrowUp}
	symArrowDown    = chromeIcon{"chevron.down", iconArrowDown}
	symAlert        = chromeIcon{"exclamationmark.circle.fill", iconAlert}
	symWarning      = chromeIcon{"exclamationmark.triangle.fill", iconWarning}
	symInfo         = chromeIcon{"info.circle.fill", iconInfo}
	symPalette      = chromeIcon{"paintpalette", iconPalette}
	symCode         = chromeIcon{"chevron.left.forwardslash.chevron.right", iconCode}
	symBook         = chromeIcon{"book", iconBook}
	symBraces       = chromeIcon{"curlybraces", iconBraces}
	symKeyboard     = chromeIcon{"keyboard", iconKeyboard}
	symFolder       = chromeIcon{"folder.fill", iconFolder}
	symLSP          = chromeIcon{"cpu", iconLSP}
	symWrap         = chromeIcon{"arrow.turn.down.left", iconWrap}
	symZoomPane     = chromeIcon{"arrow.up.left.and.arrow.down.right", iconZoomIn}
	symRestorePane  = chromeIcon{"arrow.down.right.and.arrow.up.left", iconZoomOut}
	symEqualize     = chromeIcon{"square.grid.2x2", iconEqualize}
	symDownload     = chromeIcon{"arrow.down.circle.fill", iconRefresh}
	symBrowser      = chromeIcon{"globe", iconBrowser}
)

// vibrancyFor maps Perch's material preference to the native window vibrancy.
func vibrancyFor(material settings.Material) mygo.Vibrancy {
	switch material {
	case settings.MaterialSolid:
		return mygo.VibrancyNone
	case settings.MaterialSidebar:
		return mygo.VibrancySidebar
	default:
		return mygo.VibrancyGlass
	}
}

// vibrancyTintFor returns the whisper-light adaptive tint for macOS
// NSGlassEffectView so real desktop translucency breathes cleanly through the
// sidebar and floating stage frame.
func vibrancyTintFor(theme settings.Theme, material settings.Material) string {
	if material != settings.MaterialGlass {
		return ""
	}
	switch theme {
	case settings.ThemePaper:
		return "light-dark(rgba(240, 240, 238, 0.12), rgba(20, 20, 22, 0.16))"
	case settings.ThemeWarm:
		return "light-dark(rgba(248, 243, 232, 0.16), rgba(28, 26, 22, 0.18))"
	default:
		return "light-dark(rgba(238, 244, 252, 0.12), rgba(14, 19, 29, 0.22))"
	}
}

// usesVibrancy reports whether the window shows native system translucency
// behind its transparent root and sidebar.
func (a *App) usesVibrancy(c *ui.Context) bool {
	return c.Vibrancy() && a.settings.Material != settings.MaterialSolid
}

// usesGlassChrome reports whether floating capsules and overlays use the
// Liquid Glass aesthetic.
func (a *App) usesGlassChrome() bool {
	return a.settings.Material != settings.MaterialSolid
}

// activeAccent returns the theme's accent while the window is key, and quiets
// it to muted while another window is in front, matching AppKit.
func (a *App) activeAccent(c *ui.Context) ui.Color {
	if !c.WindowActive() {
		return a.look.palette.muted
	}
	return a.look.palette.accent
}

// chromeIconView renders an SF Symbol on macOS with automatic SVG fallback.
func chromeIconView(c *ui.Context, ico chromeIcon, size float32, color ui.Color) ui.Element {
	return sfsymbols.Symbol(c, ico.symbol).
		Size(size).
		Color(color).
		Weight(sfsymbols.Medium).
		Natural().
		Fallback(ico.svg).
		Label("").
		AccessHidden(true)
}

// sidebarPillFill returns the Apple-native recessed translucent tint used for
// segmented tracks, search wells, and cards sitting on native macOS vibrancy.
// Using low-alpha ink rather than milky white lets the surface absorb whatever
// wallpaper color breathes through NSGlassEffectView cleanly.
func (a *App) sidebarPillFill(hovered bool) ui.Color {
	if !a.usesGlassChrome() {
		if hovered {
			return a.look.palette.hover
		}
		return a.look.palette.elevated
	}
	if a.look.theme.Dark {
		if hovered {
			return ui.RGBA(255, 255, 255, 0.14)
		}
		return ui.RGBA(255, 255, 255, 0.09)
	}
	if hovered {
		return ui.RGBA(15, 23, 42, 0.11)
	}
	return ui.RGBA(15, 23, 42, 0.068)
}

// vibrancyInk returns high-contrast icon and secondary text ink for controls
// sitting directly on native translucent macOS glass over light or dark wallpaper.
func (a *App) vibrancyInk(hovered bool) ui.Color {
	if hovered {
		return a.look.palette.text
	}
	if a.look.theme.Dark {
		return a.look.palette.text.Alpha(0.76)
	}
	return a.look.palette.text.Alpha(0.74)
}

// activeTabFill returns the elevated luminous pill surface for the chosen tab
// floating on the translucent macOS glass titlebar.
func (a *App) activeTabFill() ui.Color {
	if !a.usesGlassChrome() {
		return a.look.palette.background
	}
	if a.look.theme.Dark {
		return ui.RGBA(255, 255, 255, 0.16)
	}
	return ui.RGBA(255, 255, 255, 0.78)
}

// styleActiveTab styles the active document tab pill on the glass bar with a
// crisp specular rim and whisper shadow instead of a heavy dark outline.
func (a *App) styleActiveTab(el ui.Element) {
	el.Background(a.activeTabFill())
	if !a.usesGlassChrome() {
		el.Border(1, a.look.palette.border)
		return
	}
	if a.look.theme.Dark {
		el.Border(1, ui.RGBA(255, 255, 255, 0.12)).
			Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.22))
		return
	}
	el.Border(1, ui.RGBA(255, 255, 255, 0.55)).
		Shadow(0, 1, 3, 0, ui.RGBA(15, 23, 42, 0.08))
}

// stagePillFill returns the crisp translucent glass surface used for capsules
// and pill buttons sitting on the opaque elevated editor stage header.
func (a *App) stagePillFill(hovered bool) ui.Color {
	if !a.usesGlassChrome() {
		if hovered {
			return a.look.palette.hover
		}
		return a.look.palette.elevated
	}
	if a.look.theme.Dark {
		if hovered {
			return ui.RGBA(62, 68, 82, 0.68)
		}
		return ui.RGBA(44, 48, 58, 0.52)
	}
	if hovered {
		return ui.RGBA(236, 240, 246, 0.92)
	}
	return ui.RGBA(243, 245, 249, 0.82)
}

func (a *App) glassOverlayTint() ui.Color {
	if a.look.theme.Dark {
		return ui.Color{}
	}
	return ui.RGBA(250, 251, 253, 0.22)
}

// styleActivePill styles the selected segment inside any 32px glass track so
// it sits as a crisp luminous floating cap inside the recessed track.
func (a *App) styleActivePill(el ui.Element) {
	if a.look.theme.Dark {
		el.Background(ui.RGBA(255, 255, 255, 0.16)).
			Border(1, ui.RGBA(255, 255, 255, 0.12))
		return
	}
	if a.usesGlassChrome() {
		el.Background(ui.RGBA(255, 255, 255, 0.82)).
			Shadow(0, 1, 2, 0, ui.RGBA(15, 23, 42, 0.10))
		return
	}
	el.Background(a.look.palette.background).
		Shadow(0, 1, 3, 0, ui.RGBA(15, 23, 42, 0.10))
}

func (a *App) stylePillChrome(el ui.Element, bg ui.Color) {
	colors := a.look.palette
	el.Background(bg).Border(1, colors.chromeBorder)
	if a.usesGlassChrome() {
		if a.look.theme.Dark {
			el.Shadow(0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.24))
		} else {
			el.Shadow(0, 1, 3, 0, ui.RGBA(15, 23, 42, 0.06))
		}
	}
}

// styleGlassWell styles a recessed search bar or action well on native macOS
// vibrancy without milky borders or muddy drop shadows.
func (a *App) styleGlassWell(el ui.Element, hovered bool) {
	el.Background(a.sidebarPillFill(hovered))
	if !a.usesGlassChrome() {
		el.Border(1, a.look.palette.border)
		return
	}
	if a.look.theme.Dark {
		el.Border(1, ui.RGBA(255, 255, 255, 0.08))
		return
	}
	el.Border(1, ui.RGBA(15, 23, 42, 0.06))
}

// sidebarGlassCapsule wraps a segmented switcher (Files/Search/Git or
// Preview/Split/Edit) in a sleek recessed translucent track over native glass.
func (a *App) sidebarGlassCapsule(c *ui.Context, content func()) ui.Element {
	row := ui.Row(c).Height(chromeControlHeight).Shrink(0).Padding(3).Gap(2).
		AlignItems(ui.Center).Radius(radiusPill).Background(a.sidebarPillFill(false))
	if !a.usesGlassChrome() {
		row.Border(1, a.look.palette.border)
	}
	row.Children(content)
	return row
}

// sidebarGlassIconButton builds a clean, borderless 32x32 circular icon button
// directly on native translucent glass chrome (hover reveals a soft glass ring).
func (a *App) sidebarGlassIconButton(c *ui.Context, ico chromeIcon, label string) bool {
	return a.sidebarGlassIconButtonDecorated(c, ico, label, nil)
}

// sidebarGlassIconButtonDecorated builds a clean, borderless 32x32 circular
// icon button on native glass with an optional badge overlay (e.g. unread dot).
func (a *App) sidebarGlassIconButtonDecorated(c *ui.Context, ico chromeIcon, label string, decoration func()) bool {
	colors := a.look.palette
	button := ui.ButtonBase(c).Size(chromeControlHeight, chromeControlHeight).
		Center().Radius(radiusPill).Shrink(0).Role(ui.RoleButton).Label(label)
	sidebarTooltip(c, button, label, colors)
	hovered := button.Hovered()
	if hovered {
		button.Background(a.sidebarPillFill(true))
	}
	tint := a.vibrancyInk(hovered)
	clicked := button.Clicked()
	button.Children(func() {
		chromeIconView(c, ico, sidebarTabIconSize, tint)
		if decoration != nil {
			decoration()
		}
	})
	return clicked
}

// glassCapsule wraps a cluster of toolbar controls inside an elevated opaque
// editor island (such as the Git diff header) at the unified 32px height.
func (a *App) glassCapsule(c *ui.Context, content func()) ui.Element {
	row := ui.Row(c).Height(chromeControlHeight).Shrink(0).Padding(2).Gap(2).
		AlignItems(ui.Center).Radius(radiusPill)
	a.stylePillChrome(row, a.stagePillFill(false))
	row.Children(content)
	return row
}

// glassOverlay styles a floating panel (Quick Open, Outline, References,
// Settings, Toasts, Welcome card) with a luminous translucent frosted surface
// that composes cleanly over both the native macOS NSGlassEffectView shell and
// the elevated editor stage without dark-alpha seam artifacts.
func (a *App) glassOverlay(panel ui.Element, radius float32) {
	colors := a.look.palette
	if a.usesGlassChrome() {
		bg := ui.RGBA(252, 253, 255, 0.96)
		shadow := ui.RGBA(15, 23, 42, 0.16)
		if a.look.theme.Dark {
			bg = ui.RGBA(26, 29, 36, 0.96)
			shadow = ui.RGBA(0, 0, 0, 0.44)
		}
		panel.Background(bg).Radius(radius).
			Border(1, colors.chromeBorder).
			Shadow(0, 18, 48, 0, shadow)
		return
	}
	panel.Background(colors.background).Radius(radius).
		Border(1, colors.border).
		Shadow(0, 16, 44, 0, ui.RGBA(0, 0, 0, 0.24))
}

// glassTintButton builds an interactive accent-tinted Liquid Glass primary CTA
// (falling back to a crisp solid accent button in MaterialSolid).
func (a *App) glassTintButton(c *ui.Context, label string) ui.Element {
	colors := a.look.palette
	accent := a.activeAccent(c)
	button := ui.ButtonBase(c).Height(chromeControlHeight).Padding(0, 14).Radius(radiusPill).Shrink(0).
		Center().Role(ui.RoleButton).Label(label)
	if a.usesGlassChrome() {
		button.Material(glass.Glass{Style: glass.Regular, Tint: accent, Interactive: true}).
			Shadow(0, 2, 8, 0, accent.Alpha(0.30))
	} else {
		bg := accent
		if button.Hovered() {
			bg = accent.Alpha(0.88)
		}
		button.Background(bg)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(smallFontSize).FontWeight(600).TextColor(colors.accentText)
	})
	return button
}

// glassActionButton builds a compact pill action button for diff & modal headers.
func (a *App) glassActionButton(c *ui.Context, label string) ui.Element {
	colors := a.look.palette
	button := ui.ButtonBase(c).Height(chromeControlHeight).Padding(0, 12).Radius(radiusPill).Shrink(0).
		Center().Role(ui.RoleButton).Label(label)
	a.stylePillChrome(button, a.stagePillFill(button.Hovered()))
	button.Children(func() {
		ui.Text(c, label).FontSize(smallFontSize).FontWeight(500).TextColor(colors.text)
	})
	return button
}

// sidebarGlassActionButton builds a sleek 32px recessed glass action pill
// sitting directly on the native translucent macOS sidebar.
func (a *App) sidebarGlassActionButton(c *ui.Context, label string) ui.Element {
	colors := a.look.palette
	button := ui.ButtonBase(c).Height(chromeControlHeight).Padding(0, 12).Radius(radiusPill).Shrink(0).
		Center().Role(ui.RoleButton).Label(label)
	a.styleGlassWell(button, button.Hovered())
	button.Children(func() {
		ui.Text(c, label).FontSize(smallFontSize).FontWeight(500).TextColor(colors.text)
	})
	return button
}

// scrollEdgeTop lays a macOS 26/27 soft scroll edge across the top of a scroll
// viewport so scrolling content gently fades into its background.
func (a *App) scrollEdgeTop(c *ui.Context, bg ui.Color, height float32) {
	if !a.usesGlassChrome() {
		return
	}
	ui.Box(c.Key("scroll-edge-top")).Absolute().Top(0).Left(0).Right(0).Height(height).
		PassThrough().IgnoreInput(true).AccessHidden(true).
		Material(glass.ScrollEdge{Background: bg})
}

// attachEditorOverlays styles the editor's built-in find bar, go-to-line bar,
// hover card, and completion list with Perch's Liquid Glass aesthetic while
// preserving all native keyboard handling and accessibility.
func (a *App) attachEditorOverlays(state *editor.State) {
	if state == nil {
		return
	}
	state.RenderFindBar = func(c *ui.Context, bar ui.Element, f *editor.FindBar) {
		editor.DefaultFindBar(c, bar, f)
		a.styleEditorOverlay(bar, radiusCard)
	}
	state.RenderGoToLine = func(c *ui.Context, bar ui.Element, g *editor.GoToLineBar) {
		editor.DefaultGoToLine(c, bar, g)
		a.styleEditorOverlay(bar, radiusCard)
	}
	state.RenderHover = func(c *ui.Context, panel ui.Element, h *editor.HoverCard) {
		editor.DefaultHover(c, panel, h)
		a.styleEditorOverlay(panel, radiusCard)
	}
	state.RenderCompletions = func(c *ui.Context, panel ui.Element, m *editor.CompletionMenu) {
		editor.DefaultCompletions(c, panel, m)
		a.styleEditorOverlay(panel, radiusCard)
	}
}

func (a *App) styleEditorOverlay(panel ui.Element, radius float32) {
	if !a.usesGlassChrome() {
		return
	}
	panel.Radius(radius).
		Background(ui.Transparent).
		Material(glass.Glass{Style: glass.Regular, Tint: a.glassOverlayTint(), Clarity: 0.45}).
		Border(1, a.look.palette.chromeBorder)
}
