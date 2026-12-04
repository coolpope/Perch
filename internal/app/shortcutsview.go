package app

import (
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/marukolibro/Perch/locales"
)

// shortcutEdit keeps the draft in its window until Save.
type shortcutEdit struct {
	action shortcutAction
	keys   keyCombo
}

func (a *App) shortcutSettingsView(c *ui.Context) {
	if a.shortcutEdit.action.id != "" {
		a.editShortcutView(c)
		return
	}
	colors := a.look.palette
	for _, group := range shortcutGroups {
		var rows []settingLine
		for _, action := range group.actions {
			name := strings.TrimSuffix(action.label(), "…")
			rows = append(rows, settingLine{label: name, control: func() {
				keys := action.binding(a.settings)
				label := keys.label()
				btn := ui.ButtonBase(c).Height(28).Padding(0, 10).Radius(8).Shrink(0).Center().
					Role(ui.RoleButton).Label(locales.ChangeShortcut(name))
				hovered := btn.Hovered()
				switch {
				case label == "":
					if hovered {
						btn.Background(a.sidebarPillFill(true))
					} else {
						btn.Background(a.sidebarPillFill(false).Alpha(0.5))
					}
				case hovered:
					btn.Background(a.sidebarPillFill(true)).Border(1, a.activeAccent(c).Alpha(0.55))
				default:
					btn.Background(a.settingsRecessedBackground()).Border(1, colors.border)
				}
				if btn.Clicked() {
					a.shortcutEdit = shortcutEdit{action, keys}
				}
				btn.Children(func() {
					if label == "" {
						ui.Text(c, locales.ShortcutUnassigned()).FontSize(smallFontSize - 0.5).TextColor(colors.muted)
						return
					}
					ui.Text(c, label).Font("monospace").FontSize(smallFontSize).FontWeight(500).TextColor(colors.text)
				})
			}})
		}
		a.settingsGroup(c, group.title(), rows...)
	}
}

func (a *App) editShortcutView(c *ui.Context) {
	colors := a.look.palette
	accent := a.activeAccent(c)
	edit := &a.shortcutEdit
	title := strings.TrimSuffix(edit.action.label(), "…")
	a.settingsGroup(c, title,
		settingLine{label: locales.ShortcutModifiers(), control: func() {
			ui.Row(c).Gap(6).Wrap().Children(func() {
				for _, m := range shortcutModifiers {
					on := edit.keys.mods&m.mod != 0
					pill := ui.ButtonBase(c).Height(28).Padding(0, 11).Radius(8).Shrink(0).Center().
						Role(ui.RoleButton).Label(m.name)
					switch {
					case on:
						pill.Background(accent.Alpha(0.16)).Border(1, accent.Alpha(0.55))
					case pill.Hovered():
						pill.Background(a.sidebarPillFill(true)).Border(1, colors.border)
					default:
						pill.Background(a.sidebarPillFill(false)).Border(1, colors.border.Alpha(0.7))
					}
					if pill.Clicked() {
						on = !on
						if on {
							edit.keys.mods |= m.mod
						} else {
							edit.keys.mods &^= m.mod
						}
					}
					tint, weight := colors.muted, 500
					if on {
						tint, weight = accent, 600
					} else if pill.Hovered() {
						tint = colors.text
					}
					pill.Children(func() {
						ui.Text(c, m.name).FontSize(smallFontSize).FontWeight(weight).TextColor(tint)
					})
				}
			})
		}},
		settingLine{label: locales.ShortcutKey(), control: func() {
			ui.Combobox(c, &edit.keys.key, shortcutKeyNames).Width(148).Label(locales.ChooseShortcutKey())
		}},
	)
	if slices.ContainsFunc(numberedTabKeys[:recentNumbered], func(action shortcutAction) bool { return action.id == edit.action.id }) {
		ui.Text(c, locales.ShortcutRecentHint()).FontSize(smallFontSize).TextColor(colors.muted).Padding(0, 4)
	}
	issue := ""
	if !edit.keys.valid() {
		issue = locales.ShortcutNeedsModifier()
	} else if owner := shortcutConflict(a.settings, edit.action, edit.keys, mygo.App.Menu()); owner != "" {
		issue = locales.ShortcutConflict(strings.TrimSuffix(owner, "…"))
	}
	if issue != "" {
		ui.Row(c).FillWidth().Padding(10, 14).Gap(8).AlignItems(ui.Center).Radius(radiusControl).
			Background(colors.warning.Alpha(0.12)).Border(1, colors.warning.Alpha(0.35)).Children(func() {
			chromeIconView(c, symWarning, 14, colors.warning)
			ui.Text(c, issue).FontSize(smallFontSize).TextColor(colors.warning)
		})
	}
	ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		if a.settingsGhostButton(c, locales.ShortcutDefault()).Clicked() {
			edit.keys = edit.action.defaults
		}
		if a.settingsGhostButton(c, locales.ShortcutClear()).Clicked() {
			edit.keys = keyCombo{}
		}
		ui.Spacer(c)
		if a.glassActionButton(c, locales.Cancel()).Clicked() {
			a.shortcutEdit = shortcutEdit{}
			return
		}
		saveBtn := a.glassTintButton(c, locales.Save()).Disabled(issue != "")
		if saveBtn.Clicked() && issue == "" {
			a.saveShortcut(edit.action, edit.keys)
			a.shortcutEdit = shortcutEdit{}
		}
	})
}

func (a *App) saveShortcut(action shortcutAction, keys keyCombo) {
	next := a.settings
	next.Shortcuts = maps.Clone(next.Shortcuts)
	if keys == action.defaults {
		delete(next.Shortcuts, action.id)
	} else {
		if next.Shortcuts == nil {
			next.Shortcuts = make(map[string]string)
		}
		next.Shortcuts[action.id] = keys.accelerator()
	}
	a.updateSettings(next)
}
