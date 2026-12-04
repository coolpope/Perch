package app

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/marukolibro/Perch/internal/lsp"
	"github.com/marukolibro/Perch/locales"
)

const (
	languageRowHeight float32 = 54
	copiedExample     string  = "\x00example"
)

// languagesPage is the settings page of the language servers.
type languagesPage struct {
	open      bool
	languages []lsp.Language
	// installed holds what has been found out, by language ID, once checked.
	installed map[string]bool
	checked   bool
	// copied is the language whose install command was just copied.
	copied string
}

// languageRegistry reads the languages in use. It reads the configuration file
// each time, so that an edit counts without restarting Perch. A file with a
// mistake is reported, and the built-in languages keep working.
func (a *App) languageRegistry() lsp.Registry {
	registry, err := a.readLanguageRegistry()
	if err != nil {
		slog.Warn("read language servers", "file", a.languageFile, "error", err)
		a.notice = toast{title: locales.LanguageConfigInvalid(), detail: err.Error()}
	}
	return registry
}

// readLanguageRegistry combines the catalog and the current user configuration
// without changing the UI.
func (a *App) readLanguageRegistry() (lsp.Registry, error) {
	if a.languageFile == "" {
		reg := lsp.NewRegistry(nil, a.settings.DisabledLanguages)
		a.lspCache = lspStatusCache{registry: reg, loaded: true, file: "", disabled: slices.Clone(a.settings.DisabledLanguages)}
		return reg, nil
	}
	custom, err := lsp.LoadCustom(a.languageFile)
	reg := lsp.NewRegistry(custom, a.settings.DisabledLanguages)
	a.lspCache = lspStatusCache{registry: reg, loaded: true, file: a.languageFile, disabled: slices.Clone(a.settings.DisabledLanguages)}
	return reg, err
}

// showLanguages opens the page and finds out which servers are installed. The
// goroutine ends with that search, whose result is dropped if the page closed.
func (a *App) showLanguages() {
	languages := a.languageRegistry().Languages()
	a.languages = languagesPage{open: true, languages: languages}
	go func() {
		installed := make(map[string]bool, len(languages))
		for _, language := range languages {
			installed[language.ID] = lsp.Installed(language.Server)
		}
		a.post(func() {
			if a.languages.open {
				a.languages.installed, a.languages.checked = installed, true
			}
		})
	}()
}

// setLanguageEnabled turns a language server on or off in every window.
func (a *App) setLanguageEnabled(id string, enabled bool) {
	disabled := slices.DeleteFunc(slices.Clone(a.settings.DisabledLanguages), func(known string) bool { return known == id })
	if !enabled {
		disabled = append(disabled, id)
		slices.Sort(disabled)
	}
	next := a.settings
	next.DisabledLanguages = disabled
	a.updateSettings(next)
}

// openLanguageConfig opens the configuration file, creating it the first time.
func (a *App) openLanguageConfig(c *ui.Context) {
	if err := writeLanguageTemplate(a.languageFile); err != nil {
		slog.Warn("create language servers file", "file", a.languageFile, "error", err)
		a.notice = toast{title: locales.LanguageConfigWriteFailed(), detail: err.Error()}
		return
	}
	c.OpenURL((&url.URL{Scheme: "file", Path: filepath.ToSlash(a.languageFile)}).String())
}

// writeLanguageTemplate creates the configuration file unless it exists.
func writeLanguageTemplate(file string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("create %q: %w", file, err)
	}
	handle, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("create %q: %w", file, err)
	}
	_, writeErr := handle.WriteString(lsp.ConfigTemplate)
	if err := errors.Join(writeErr, handle.Close()); err != nil {
		return fmt.Errorf("write %q: %w", file, err)
	}
	return nil
}

func (a *App) languagesContent(c *ui.Context) {
	a.settingsCard(c, func() {
		for index, language := range a.languages.languages {
			c.Key(language.ID)
			if index > 0 {
				a.settingsInsetDivider(c)
			}
			a.languageRowView(c, language, !slices.Contains(a.settings.DisabledLanguages, language.ID))
		}
	})
	a.languagesFooterView(c)
}

func (a *App) languageRowView(c *ui.Context, language lsp.Language, enabled bool) {
	colors := a.look.palette
	ui.Row(c).FillWidth().MinHeight(languageRowHeight).Gap(12).Padding(10, 16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Text(c, language.Name).FontSize(13.5).FontWeight(500).MaxLines(1)
				if language.Custom {
					a.statusPill(c, locales.LanguageCustom(), a.activeAccent(c))
				}
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				dotColor := colors.muted.Alpha(0.45)
				switch {
				case !a.languages.checked:
					dotColor = a.activeAccent(c).Alpha(0.75)
				case a.languages.installed[language.ID]:
					dotColor = colors.added
					if dotColor.A == 0 {
						dotColor = ui.Hex("#129b58")
					}
				}
				ui.Box(c).Size(6, 6).Radius(3).Background(dotColor).Shrink(0)
				ui.Text(c, language.Server.Name+" · "+a.languageStatus(language)).
					FontSize(smallFontSize - 0.5).TextColor(colors.muted).MaxLines(1)
			})
		})
		a.languageInstallView(c, language)
		on := enabled
		ui.Switch(c, &on).Label(language.Name)
		if on != enabled {
			a.setLanguageEnabled(language.ID, on)
		}
	})
}

func (a *App) languageStatus(language lsp.Language) string {
	switch {
	case !a.languages.checked:
		return locales.LanguageChecking()
	case a.languages.installed[language.ID]:
		return locales.LanguageInstalled()
	default:
		return locales.LanguageNotInstalled()
	}
}

// languageInstallView offers the install command of a server that is missing.
func (a *App) languageInstallView(c *ui.Context, language lsp.Language) {
	page := &a.languages
	if !page.checked || page.installed[language.ID] || language.Server.Install == "" {
		return
	}
	label := locales.CopyInstallCommand()
	if page.copied == language.ID {
		label = locales.CopiedToClipboard()
	}
	if a.settingsGhostButton(c, label).Clicked() {
		c.WriteClipboard(language.Server.Install)
		page.copied = language.ID
	}
}

func (a *App) languagesFooterView(c *ui.Context) {
	a.settingsCardElement(c).Padding(14, 16).Gap(12).Children(func() {
		ui.Text(c, locales.LanguageConfigHint()).FontSize(smallFontSize).TextColor(a.look.palette.muted)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			label := locales.CopyExample()
			if a.languages.copied == copiedExample {
				label = locales.CopiedToClipboard()
			}
			if a.settingsGhostButton(c, label).Clicked() {
				c.WriteClipboard(lsp.ConfigExample)
				a.languages.copied = copiedExample
			}
			if a.languageFile != "" && a.glassActionButton(c, locales.OpenLanguageConfig()).Clicked() {
				a.openLanguageConfig(c)
			}
		})
	})
}
