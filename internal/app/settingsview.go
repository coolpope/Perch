package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/marukolibro/Perch/internal/settings"
	"github.com/marukolibro/Perch/locales"
)

const (
	settingsMaxWidth   float32 = 840
	settingsMaxHeight  float32 = 576
	settingsWidthPart  float32 = 92
	settingsHeightPart float32 = 90
	settingsRailWidth  float32 = 204
	settingsRowHeight  float32 = 54
	settingsNavHeight  float32 = 34
	settingsPagePad    float32 = 24
	themeTileWidth     float32 = 176
	themeTileHeight    float32 = 104

	languageSystem  = ""
	languageEnglish = "en"
	languageChinese = "zh-Hans"
)

// settingsPage is a page of the settings.
type settingsPage uint8

// The pages of the settings, in the order of their list.
const (
	settingsAppearance settingsPage = iota
	settingsEditor
	settingsLanguages
	settingsShortcuts
	settingsUpdates
)

// settingsNavItem is a page in the list beside the settings.
type settingsNavItem struct {
	page        settingsPage
	icon        chromeIcon
	label       string
	description string
}

// settingLine is one row of a group of settings.
type settingLine struct {
	label  string
	detail string
	// control is the row's control, nil for a row that only says something.
	control func()
}

func settingsNavItems() []settingsNavItem {
	return []settingsNavItem{
		{settingsAppearance, symPalette, locales.SectionAppearance(), locales.SettingsAppearanceDesc()},
		{settingsEditor, symCode, locales.SectionEditorReading(), locales.SettingsEditorDesc()},
		{settingsLanguages, symBraces, locales.SettingLanguageServers(), locales.SettingsLanguagesDesc()},
		{settingsShortcuts, symKeyboard, locales.SectionShortcuts(), locales.SettingsShortcutsDesc()},
		{settingsUpdates, symDownload, locales.SectionUpdates(), locales.SettingsUpdatesDesc()},
	}
}

// showSettings opens the settings over the window, on their first page.
func (a *App) showSettings() {
	a.showSettingsPage(settingsAppearance)
}

// showSettingsPage opens the settings directly on page.
func (a *App) showSettingsPage(page settingsPage) {
	a.languages = languagesPage{}
	a.shortcutEdit = shortcutEdit{}
	a.cliChecked = false
	a.settingsOpen = true
	a.chooseSettingsPage(page)
}

// chooseSettingsPage shows a page, finding out what it lists the first time.
func (a *App) chooseSettingsPage(page settingsPage) {
	a.shortcutEdit = shortcutEdit{}
	a.settingsPage = page
	if page == settingsLanguages && !a.languages.open {
		a.showLanguages()
	}
	if page == settingsUpdates && !a.cliChecked {
		a.cliPath = cliInstalledPath()
		a.cliChecked = true
	}
}

// updateSettings applies new settings to every window.
func (a *App) updateSettings(next settings.Settings) {
	if a.desktop != nil {
		a.desktop.settingsChanged(next)
	} else {
		a.setWindowSettings(next)
	}
}

// toggleSidebar hides or shows the sidebar in this window.
func (a *App) toggleSidebar() {
	if a.root == "" {
		return
	}
	wasShowing := a.showsChangesPanel()
	a.sidebarHidden = !a.sidebarHidden
	a.followGitPageVisibility(wasShowing)
}

// changeFontSize steps the code font size within its limits and saves it.
func (a *App) changeFontSize(delta int) {
	next := a.settings
	next.FontSize = max(settings.MinFontSize, min(settings.MaxFontSize, next.FontSize+delta))
	if next.FontSize != a.settings.FontSize {
		a.updateSettings(next)
	}
}

// resetFontSize returns the code font size to its default and saves it.
func (a *App) resetFontSize() {
	if a.settings.FontSize == settings.DefaultFontSize {
		return
	}
	next := a.settings
	next.FontSize = settings.DefaultFontSize
	a.updateSettings(next)
}

func (a *App) setWindowSettings(next settings.Settings) {
	if !maps.Equal(a.settings.Shortcuts, next.Shortcuts) {
		a.editorBindings = editorShortcutBindings(next)
	}
	a.settings = next
}

// toggleDiffLayout switches the diff viewer between unified and side-by-side
// and persists the choice.
func (a *App) toggleDiffLayout() {
	next := a.settings
	if next.DiffLayout == settings.DiffSplit {
		next.DiffLayout = settings.DiffUnified
	} else {
		next.DiffLayout = settings.DiffSplit
	}
	a.updateSettings(next)
}

// diffLayoutButtonView builds the compact toolbar button that toggles between
// unified and side-by-side diff layouts.
func (a *App) diffLayoutButtonView(c *ui.Context) {
	split := a.settings.DiffLayout == settings.DiffSplit
	label := locales.SwitchToSplitDiff()
	if split {
		label = locales.SwitchToUnifiedDiff()
	}
	if a.pathBarButton(c, symSplitRight, label, split).Clicked() {
		a.toggleDiffLayout()
	}
}

// codeFont returns the font of code in the current settings.
func (a *App) codeFont() ui.Font {
	return ui.Font{Size: float32(a.settings.FontSize)}
}

// applyEditorSettings gives an editor the current settings.
func (a *App) applyEditorSettings(state *editor.State) {
	state.Bindings = a.editorBindings
	state.Font = a.codeFont()
	state.TabSize = a.settings.TabSize
	state.SoftWrap = a.settings.WordWrap
}

// applyDiffSettings gives a change's diff the current settings.
func (a *App) applyDiffSettings(diff *editor.DiffState) {
	diff.Bindings = a.editorBindings
	diff.Font = a.codeFont()
	diff.TabSize = a.settings.TabSize
	diff.Wrap = a.settings.WordWrap
	diff.Layout = editor.DiffUnified
	if a.settings.DiffLayout == settings.DiffSplit {
		diff.Layout = editor.DiffSplit
	}
}

// settingsShellBackground returns the calm, uniform outer frame surface of the
// Settings sheet so background editor/sidebar seams never bleed through the
// navigation rail.
func (a *App) settingsShellBackground() ui.Color {
	colors := a.look.palette
	if a.look.theme.Dark {
		return colors.sidebar
	}
	if a.settings.Theme == settings.ThemePerch {
		return ui.Hex("#e9eff7")
	}
	return colors.sidebar
}

// settingsStageBackground returns the lifted inner canvas of the floating
// Settings island so both the rail and the elevated preference cards read with
// three clean tonal steps.
func (a *App) settingsStageBackground() ui.Color {
	colors := a.look.palette
	if a.look.theme.Dark {
		return colors.background
	}
	if a.settings.Theme == settings.ThemePerch {
		return ui.Hex("#f5f8fc")
	}
	return colors.elevated
}

// settingsCardBackground returns the elevated surface of preference cards
// floating on top of the Settings stage canvas.
func (a *App) settingsCardBackground() ui.Color {
	colors := a.look.palette
	if a.look.theme.Dark {
		return colors.elevated
	}
	return colors.background
}

// settingsRecessedBackground returns a quiet recessed fill inside cards (for
// example release notes wells or live typography previews).
func (a *App) settingsRecessedBackground() ui.Color {
	colors := a.look.palette
	if a.look.theme.Dark {
		return colors.background
	}
	return colors.elevated
}

func (a *App) settingsView(c *ui.Context) {
	if !a.settingsOpen {
		return
	}
	colors := a.look.palette
	ui.DialogBase(c, &a.settingsOpen, func(backdrop ui.Element, panel ui.Element) {
		if a.look.theme.Dark {
			backdrop.Background(ui.RGBA(0, 0, 0, 0.50))
		} else {
			backdrop.Background(ui.RGBA(14, 24, 44, 0.28))
		}
		panel.WidthPercent(settingsWidthPart).MaxWidth(settingsMaxWidth).
			HeightPercent(settingsHeightPart).MaxHeight(settingsMaxHeight).
			Radius(radiusDialog).Clip().Background(a.settingsShellBackground()).
			Label(locales.SettingsTitle())
		if a.look.theme.Dark {
			panel.Border(1, ui.RGBA(208, 226, 255, 0.13)).
				Shadow(0, 26, 68, 0, ui.RGBA(0, 0, 0, 0.58))
		} else {
			panel.Border(1, colors.chromeBorder).
				Shadow(0, 22, 60, 0, ui.RGBA(14, 24, 44, 0.22))
		}
		ui.Row(c).Fill().Children(func() {
			a.settingsRailView(c)
			a.settingsPageView(c)
		})
	})
}

// settingsRailView lists the pages of Settings on a clean uniform rail with a
// single vertical optical axis from title through icons to the Perch footer.
func (a *App) settingsRailView(c *ui.Context) {
	colors := a.look.palette
	ui.Column(c).Width(settingsRailWidth).Shrink(0).FillHeight().Gap(2).Padding(18, 12, 14, 14).Children(func() {
		ui.Text(c, locales.SettingsTitle()).FontSize(13).FontWeight(600).
			TextColor(colors.muted).Padding(2, 10, 12, 10)
		for _, item := range settingsNavItems() {
			c.Key(item.label)
			a.settingsNavRow(c, item)
		}
		ui.Spacer(c)
		a.settingsRailFooter(c)
	})
}

func (a *App) settingsNavRow(c *ui.Context, item settingsNavItem) {
	colors := a.look.palette
	accent := a.activeAccent(c)
	chosen := a.settingsPage == item.page
	row := ui.Row(c).FillWidth().Height(settingsNavHeight).Gap(10).Padding(0, 10).
		AlignItems(ui.Center).Radius(9).Label(item.label)
	switch {
	case chosen:
		if a.look.theme.Dark {
			row.Background(ui.RGBA(255, 255, 255, 0.10)).
				Border(1, ui.RGBA(208, 226, 255, 0.12))
		} else {
			row.Background(colors.background).
				Border(1, colors.border.Alpha(0.75)).
				Shadow(0, 1, 3, 0, ui.RGBA(14, 24, 44, 0.06))
		}
	case row.Hovered():
		row.Background(a.sidebarPillFill(true))
	}
	if row.Clicked() {
		a.chooseSettingsPage(item.page)
	}
	row.Children(func() {
		iconTint := colors.muted
		textTint, weight := colors.text.Alpha(0.82), 500
		if chosen {
			iconTint = accent
			textTint, weight = colors.text, 600
		} else if row.Hovered() {
			iconTint = colors.text
			textTint = colors.text
		}
		ui.Box(c).Size(18, 18).Center().Shrink(0).Children(func() {
			chromeIconView(c, item.icon, 14.5, iconTint)
		})
		ui.Text(c, item.label).FontSize(13).FontWeight(weight).TextColor(textTint).MaxLines(1)

		if item.page == settingsUpdates {
			a.settingsUpdatesNavBadge(c, accent)
		}
	})
}

func (a *App) settingsUpdatesNavBadge(c *ui.Context, accent ui.Color) {
	if a.updater == nil {
		return
	}
	snap := a.updater.snapshot()
	switch snap.phase {
	case updaterReady:
		emerald := a.look.palette.added
		if emerald.A == 0 {
			emerald = ui.Hex("#129b58")
		}
		ui.Spacer(c)
		ui.Box(c).Size(7, 7).Radius(3.5).Background(emerald).Shrink(0)
	case updaterAvailable, updaterDownloading, updaterInstalling:
		ui.Spacer(c)
		ui.Box(c).Size(7, 7).Radius(3.5).Background(accent).Shrink(0)
	}
}

func (a *App) settingsRailFooter(c *ui.Context) {
	colors := a.look.palette
	ui.Column(c).FillWidth().Padding(12, 10, 2, 10).Gap(0).
		BorderWidth(1, 0, 0, 0).BorderColor(colors.border.Alpha(0.70)).Children(func() {
		ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
			appIconView(c, 20)
			ui.Text(c, "Perch").FontSize(12.5).FontWeight(600).TextColor(colors.text)
			ui.Spacer(c)
			ui.Text(c, a.appVersionShort()).Font("monospace").FontSize(11).TextColor(colors.muted)
		})
	})
}

// settingsPageView floats the active preference stage as a rounded inner
// island inside the Liquid Glass Settings sheet, echoing Perch's main stage.
func (a *App) settingsPageView(c *ui.Context) {
	colors := a.look.palette
	item := settingsNavItems()[a.settingsPage]
	stageBg := a.settingsStageBackground()

	ui.Box(c).Grow(1).Shrink(1).Basis(0).MinWidth(0).FillHeight().Padding(8, 8, 8, 0).Children(func() {
		island := ui.Column(c).Fill().Radius(radiusCard).Background(stageBg).
			Border(1, colors.chromeBorder).Clip()
		if a.usesGlassChrome() && !a.look.theme.Dark {
			island.Shadow(0, 2, 12, 0, ui.RGBA(15, 23, 42, 0.06))
		}
		island.Children(func() {
			a.settingsPageHeader(c, item)
			ui.Box(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Clip().Children(func() {
				c.Key(item.label + a.shortcutEdit.action.id)
				ui.Scroll(c).Fill().Children(func() {
					ui.Column(c).FillWidth().Gap(16).Padding(14, settingsPagePad, settingsPagePad, settingsPagePad).Children(func() {
						a.settingsPageContent(c)
					})
				})
				a.scrollEdgeTop(c, stageBg, 14)
			})
		})
	})
}

func (a *App) settingsPageHeader(c *ui.Context, item settingsNavItem) {
	colors := a.look.palette
	ui.Row(c).FillWidth().Height(66).Shrink(0).Padding(0, 18, 0, settingsPagePad).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(colors.border.Alpha(0.75)).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, item.label).FontSize(17).FontWeight(600).LetterSpacing(-0.2)
			if item.description != "" {
				ui.Text(c, item.description).FontSize(smallFontSize - 0.5).TextColor(colors.muted).MaxLines(1)
			}
		})
		button := ui.ButtonBase(c).Size(28, 28).Center().Radius(radiusPill).Shrink(0).
			Role(ui.RoleButton).Label(locales.CloseSettings())
		hovered := button.Hovered()
		if hovered {
			button.Background(a.sidebarPillFill(true)).Border(1, colors.border)
		} else {
			button.Background(a.sidebarPillFill(false)).Border(1, colors.border.Alpha(0.75))
		}
		if button.Clicked() {
			a.settingsOpen = false
		}
		tint := colors.muted
		if hovered {
			tint = colors.text
		}
		button.Children(func() { chromeIconView(c, symClose, 11, tint) })
	})
}

func (a *App) settingsPageContent(c *ui.Context) {
	switch a.settingsPage {
	case settingsEditor:
		a.editorPreviewCard(c)
		a.settingsGroup(c, locales.SectionEditor(),
			settingLine{label: locales.SettingFontSize(), detail: locales.SettingFontSizeDetail(), control: func() { a.fontSizeControl(c) }},
			settingLine{label: locales.SettingTabSize(), detail: locales.SettingTabSizeDetail(), control: func() { a.tabSizeControl(c) }},
			settingLine{label: locales.SettingWrap(), detail: locales.SettingWrapDetail(), control: func() { a.wordWrapControl(c) }},
		)
		a.settingsGroup(c, locales.SectionReading(),
			settingLine{label: locales.SettingMarkdown(), detail: locales.SettingMarkdownDetail(), control: func() { a.markdownViewControl(c) }},
			settingLine{label: locales.SettingDiff(), detail: locales.SettingDiffDetail(), control: func() { a.diffLayoutControl(c) }},
		)
	case settingsShortcuts:
		a.shortcutSettingsView(c)
	case settingsLanguages:
		a.languagesContent(c)
	case settingsUpdates:
		a.updatesSettingsView(c)
	default:
		a.themeGroup(c)
		a.settingsGroup(c, "",
			settingLine{label: locales.SettingMaterial(), detail: locales.SettingMaterialDetail(), control: func() { a.materialControl(c) }},
			settingLine{label: locales.SettingColorMode(), control: func() { a.appearanceControl(c) }},
			settingLine{label: locales.SettingLanguage(), control: func() { a.languageControl(c) }},
		)
	}
}

// settingsTitle names a group of settings.
func (a *App) settingsTitle(c *ui.Context, title string) {
	if title != "" {
		ui.Text(c, title).FontSize(smallFontSize).FontWeight(600).TextColor(a.look.palette.muted).Padding(0, 4)
	}
}

// settingsGroup shows rows of settings on one elevated card, under an optional
// group title.
func (a *App) settingsGroup(c *ui.Context, title string, lines ...settingLine) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		a.settingsTitle(c, title)
		a.settingsCard(c, func() {
			for index, line := range lines {
				c.Key(line.label)
				if index > 0 {
					a.settingsInsetDivider(c)
				}
				a.settingLineView(c, line)
			}
		})
	})
}

// settingsCardElement constructs an elevated rounded preference card floating
// above the tinted Settings stage canvas.
func (a *App) settingsCardElement(c *ui.Context) ui.Element {
	colors := a.look.palette
	card := ui.Column(c).FillWidth().Radius(14).Background(a.settingsCardBackground()).Clip()
	if a.look.theme.Dark {
		card.Border(1, ui.RGBA(255, 255, 255, 0.08)).
			Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.20))
	} else {
		card.Border(1, colors.border.Alpha(0.85)).
			Shadow(0, 1, 3, 0, ui.RGBA(15, 23, 42, 0.045))
	}
	return card
}

// settingsCard is the rounded elevated surface that groups preference rows.
func (a *App) settingsCard(c *ui.Context, rows func()) {
	a.settingsCardElement(c).Children(rows)
}

func (a *App) settingsInsetDivider(c *ui.Context) {
	ui.Box(c).FillWidth().Padding(0, 16).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(a.look.palette.border.Alpha(0.75))
	})
}

func (a *App) settingLineView(c *ui.Context, line settingLine) {
	colors := a.look.palette
	minH, padV := float32(46), float32(8)
	if line.detail != "" {
		minH, padV = settingsRowHeight+2, 11
	}
	ui.Row(c).FillWidth().MinHeight(minH).Gap(16).Padding(padV, 16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, line.label).FontSize(13.5).FontWeight(500).MaxLines(1)
			if line.detail != "" {
				ui.Text(c, line.detail).FontSize(smallFontSize - 0.5).TextColor(colors.muted)
			}
		})
		if line.control != nil {
			line.control()
		}
	})
}

// settingsGhostButton builds a subtle, quiet pill button for secondary actions
// and external links inside Settings cards.
func (a *App) settingsGhostButton(c *ui.Context, label string) ui.Element {
	colors := a.look.palette
	btn := ui.ButtonBase(c).Height(28).Padding(0, 11).Radius(radiusPill).Shrink(0).
		Center().Role(ui.RoleButton).Label(label)
	hovered := btn.Hovered()
	if hovered {
		btn.Background(a.sidebarPillFill(true))
	} else {
		btn.Background(a.sidebarPillFill(false).Alpha(0.55))
	}
	tint := colors.muted
	if hovered {
		tint = colors.text
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(smallFontSize - 0.5).FontWeight(500).TextColor(tint).MaxLines(1)
	})
	return btn
}

// editorPreviewCard shows a live syntax-highlighted Go snippet reflecting the
// current font size, tab size, and line wrapping settings.
func (a *App) editorPreviewCard(c *ui.Context) {
	colors := a.look.palette
	indentWidth := a.settings.TabSize
	if indentWidth <= 0 {
		indentWidth = 4
	}
	indent := strings.Repeat(" ", indentWidth)
	fontSize := float32(a.settings.FontSize)

	ui.Column(c).FillWidth().Gap(8).Children(func() {
		a.settingsTitle(c, locales.EditorPreviewLabel())
		a.settingsCardElement(c).Padding(14, 16).Gap(4).Children(func() {
			codeLine := func(num string, spans ...ui.Span) {
				ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Start).Children(func() {
					ui.Text(c, num).Width(18).Shrink(0).Font("monospace").FontSize(fontSize - 1).
						TextColor(colors.gutter).TextAlign(ui.End)
					el := ui.RichText(c, spans...).Grow(1).Shrink(1).MinWidth(0).Font("monospace").FontSize(fontSize)
					if !a.settings.WordWrap {
						el.MaxLines(1)
					}
				})
			}
			codeLine("1",
				ui.Span{Text: "func ", Color: colors.keyword},
				ui.Span{Text: "describeEditor", Color: colors.function},
				ui.Span{Text: "(size, tabs ", Color: colors.code},
				ui.Span{Text: "int", Color: colors.typeName},
				ui.Span{Text: ", wrap ", Color: colors.code},
				ui.Span{Text: "bool", Color: colors.typeName},
				ui.Span{Text: ") ", Color: colors.code},
				ui.Span{Text: "string", Color: colors.typeName},
				ui.Span{Text: " {", Color: colors.code},
			)
			codeLine("2",
				ui.Span{Text: indent + "// Live typography preview", Color: colors.comment},
			)
			codeLine("3",
				ui.Span{Text: indent + "return ", Color: colors.keyword},
				ui.Span{Text: "fmt.", Color: colors.code},
				ui.Span{Text: "Sprintf", Color: colors.function},
				ui.Span{Text: "(", Color: colors.code},
				ui.Span{Text: `"%d px · tab %d · wrap=%v"`, Color: colors.str},
				ui.Span{Text: ", size, tabs, wrap)", Color: colors.code},
			)
			codeLine("4",
				ui.Span{Text: "}", Color: colors.code},
			)
		})
	})
}

// themeGroup chooses the theme from a small window of each. The arrow keys
// move the choice while a window has the keyboard.
func (a *App) themeGroup(c *ui.Context) {
	choices := themeChoices()
	chosen := max(slices.IndexFunc(choices, func(choice themeChoice) bool { return choice.id == a.settings.Theme }), 0)
	selected := chosen
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		a.settingsTitle(c, locales.SettingTheme())
		tiles := ui.SegmentedBase(c.Key("themes"), &selected, len(choices))
		tiles.Track.FillWidth().Wrap().Gap(12).AlignItems(ui.Start).Label(locales.SettingTheme()).Children(func() {
			for index, choice := range choices {
				a.themeTile(c, tiles.Segment(index), choice, index == selected)
			}
		})
	})
	if selected != chosen {
		next := a.settings
		next.Theme = choices[selected].id
		a.updateSettings(next)
	}
}

func (a *App) themeTile(c *ui.Context, tile ui.Element, choice themeChoice, chosen bool) {
	colors := a.look.palette
	accent := a.activeAccent(c)
	preview := paletteFor(choice.id, c.Theme().Dark)
	tile.Column().Width(themeTileWidth).Shrink(0).Padding(8).Gap(8).AlignItems(ui.Start).
		Radius(14).Background(a.settingsCardBackground()).
		Label(choice.name()).Tooltip(choice.about())
	hovered := tile.Hovered()
	switch {
	case chosen:
		tile.Border(2, accent).Shadow(0, 4, 14, 0, accent.Alpha(0.16))
	case hovered:
		tile.Border(1, colors.muted.Alpha(0.55))
	default:
		tile.Border(1, colors.border.Alpha(0.85))
	}
	tile.Children(func() {
		ui.Box(c.Key("preview")).FillWidth().Height(themeTileHeight - 16).Shrink(0).Children(func() {
			ui.Box(c.Key("window")).Fill().Radius(radiusSmall + 2).Clip().
				Draw(func(p *ui.Painter, r ui.Rect) { themePreview(p, r, preview) })
			ui.Box(c.Key("edge")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(radiusSmall+2).
				Border(1, preview.border).PassThrough()
			if chosen {
				badge := ui.Box(c.Key("chosen")).Absolute().Top(6).Right(6).Size(18, 18).Radius(9).Center().
					Background(accent).PassThrough()
				badge.Children(func() {
					chromeIconView(c, symCheck, 11, colors.accentText)
				})
			}
		})
		ui.Column(c.Key("name")).FillWidth().Padding(0, 2).Gap(1).Children(func() {
			ui.Text(c, choice.name()).FontSize(13).FontWeight(600).MaxLines(1)
			ui.Text(c, choice.about()).FontSize(smallFontSize - 1).TextColor(colors.muted).MaxLines(2)
		})
	})
}

// choiceControl shows options in Perch's unified Liquid Glass segmented pill
// track and returns the one chosen.
func (a *App) choiceControl(c *ui.Context, key string, label string, current int, labels ...string) int {
	selected := max(current, 0)
	parts := ui.SegmentedBase(c.Key(key), &selected, len(labels))
	parts.Track.Height(30).Padding(2.5).Gap(2).Radius(9).Shrink(0).AlignItems(ui.Center).
		Background(a.sidebarPillFill(false)).Label(label)
	if !a.usesGlassChrome() {
		parts.Track.Border(1, a.look.palette.border)
	}
	parts.Track.Children(func() {
		for index, text := range labels {
			seg := parts.Segment(index)
			active := index == selected
			seg.Height(25).Padding(0, 10).Radius(7).Center().Shrink(0).Label(text)
			switch {
			case active:
				a.styleActivePill(seg)
			case seg.Hovered():
				seg.Background(a.look.palette.glassHover)
			}
			tint, weight := a.look.palette.muted, 500
			if active {
				tint, weight = a.look.palette.text, 600
			} else if seg.Hovered() {
				tint = a.look.palette.text
			}
			seg.Children(func() {
				ui.Text(c, text).FontSize(smallFontSize).FontWeight(weight).TextColor(tint).MaxLines(1)
			})
		}
	})
	return selected
}

func choiceIndex[T comparable](current T, values []T) int {
	return max(slices.Index(values, current), 0)
}

// languageControl names each language in itself, so that a person who cannot
// read the current one still finds their own.
func (a *App) languageControl(c *ui.Context) {
	current := a.chosenLanguage()
	values := []string{languageSystem, languageEnglish, languageChinese}
	idx := a.choiceControl(c, "language", locales.SettingLanguage(), choiceIndex(current, values),
		locales.FollowSystem(), "English", "简体中文")
	if values[idx] != current {
		a.setLanguage(values[idx])
	}
}

func (a *App) materialControl(c *ui.Context) {
	values := []settings.Material{settings.MaterialGlass, settings.MaterialSidebar, settings.MaterialSolid}
	idx := a.choiceControl(c, "material", locales.SettingMaterial(), choiceIndex(a.settings.Material, values),
		locales.MaterialGlass(), locales.MaterialSidebar(), locales.MaterialSolid())
	if values[idx] != a.settings.Material {
		next := a.settings
		next.Material = values[idx]
		a.updateSettings(next)
	}
}

func (a *App) appearanceControl(c *ui.Context) {
	values := []settings.Appearance{settings.AppearanceSystem, settings.AppearanceLight, settings.AppearanceDark}
	idx := a.choiceControl(c, "appearance", locales.SettingColorMode(), choiceIndex(a.settings.Appearance, values),
		locales.FollowSystem(), locales.ThemeLight(), locales.ThemeDark())
	if values[idx] != a.settings.Appearance {
		next := a.settings
		next.Appearance = values[idx]
		a.updateSettings(next)
	}
}

func (a *App) fontSizeControl(c *ui.Context) {
	colors := a.look.palette
	capsule := ui.Row(c).Height(30).Padding(2.5).Gap(2).Radius(9).Shrink(0).AlignItems(ui.Center).
		Background(a.sidebarPillFill(false))
	if !a.usesGlassChrome() {
		capsule.Border(1, colors.border)
	}
	capsule.Children(func() {
		stepBtn := func(symbol string, delta int, disabled bool) {
			btn := ui.ButtonBase(c).Size(26, 25).Radius(7).Center().Shrink(0).
				Role(ui.RoleButton).Label(symbol).Disabled(disabled)
			if !disabled && btn.Hovered() {
				btn.Background(a.look.palette.glassHover)
			}
			tint := colors.text
			if disabled {
				tint = colors.muted.Alpha(0.45)
			}
			btn.Children(func() {
				ui.Text(c, symbol).FontSize(14).FontWeight(600).TextColor(tint)
			})
			if !disabled && btn.Clicked() {
				a.changeFontSize(delta)
			}
		}
		stepBtn("−", -1, a.settings.FontSize <= settings.MinFontSize)
		val := ui.Box(c).Height(25).MinWidth(52).Padding(0, 8).Radius(7).Center()
		a.styleActivePill(val)
		val.Children(func() {
			ui.Text(c, fmt.Sprintf("%d px", a.settings.FontSize)).Font("monospace").FontSize(smallFontSize).FontWeight(600)
		})
		stepBtn("+", 1, a.settings.FontSize >= settings.MaxFontSize)
	})
}

func (a *App) tabSizeControl(c *ui.Context) {
	idx := a.choiceControl(c, "tabSize", locales.SettingTabSize(), choiceIndex(a.settings.TabSize, settings.TabSizes),
		locales.TabSizeAuto(), "2", "4", "8")
	if settings.TabSizes[idx] != a.settings.TabSize {
		next := a.settings
		next.TabSize = settings.TabSizes[idx]
		a.updateSettings(next)
	}
}

func (a *App) wordWrapControl(c *ui.Context) {
	wrap := a.settings.WordWrap
	ui.Switch(c, &wrap).Label(locales.SettingWrap())
	if wrap != a.settings.WordWrap {
		next := a.settings
		next.WordWrap = wrap
		a.updateSettings(next)
	}
}

func (a *App) markdownViewControl(c *ui.Context) {
	values := []settings.MarkdownView{settings.MarkdownPreview, settings.MarkdownSource}
	idx := a.choiceControl(c, "markdownView", locales.SettingMarkdown(), choiceIndex(a.settings.MarkdownView, values),
		locales.MarkdownPreview(), locales.MarkdownSource())
	if values[idx] != a.settings.MarkdownView {
		next := a.settings
		next.MarkdownView = values[idx]
		a.updateSettings(next)
	}
}

func (a *App) diffLayoutControl(c *ui.Context) {
	values := []settings.DiffLayout{settings.DiffUnified, settings.DiffSplit}
	idx := a.choiceControl(c, "diffLayout", locales.SettingDiff(), choiceIndex(a.settings.DiffLayout, values),
		locales.DiffUnified(), locales.DiffSideBySide())
	if values[idx] != a.settings.DiffLayout {
		next := a.settings
		next.DiffLayout = values[idx]
		a.updateSettings(next)
	}
}
