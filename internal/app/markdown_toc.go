package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/marukolibro/Perch/locales"
)

const (
	tocPopoverWidth     float32 = 276
	tocPopoverMaxHeight float32 = 340
	tocLevelIndent      float32 = 12
)

// markdownTOCButton renders the Table of Contents trigger on the Markdown
// path bar and its floating heading popover.
func (a *App) markdownTOCButton(c *ui.Context, d *document) {
	btn := a.pathBarButton(c, symOutline, locales.TableOfContents(), d.tocOpen)
	if btn.Clicked() {
		d.tocOpen = !d.tocOpen
	}
	if d.tocOpen {
		a.pathPopover = &d.tocOpen
	}
	ui.Popover(c, btn, &d.tocOpen, func() {
		a.markdownTOCPopoverView(c, d)
	})
}

func (a *App) markdownTOCPopoverView(c *ui.Context, d *document) {
	colors := a.look.palette
	headings := a.markdownHeadingsFor(d)
	ui.Column(c).Width(tocPopoverWidth).Gap(2).Children(func() {
		ui.Text(c, locales.TableOfContents()).FontSize(smallFontSize-1).FontWeight(600).
			TextColor(colors.muted).Padding(2, 8, 6, 8)
		if len(headings) == 0 {
			ui.Text(c, locales.NoHeadings()).FontSize(smallFontSize).TextColor(colors.muted).Padding(8, 8)
			return
		}
		ui.Scroll(c).FillWidth().MaxHeight(tocPopoverMaxHeight).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for i, sym := range headings {
					a.markdownTOCRowView(c.Key(i), d, sym)
				}
			})
		})
	})
}

func (a *App) markdownTOCRowView(c *ui.Context, d *document, sym outlineSymbol) {
	colors := a.look.palette
	depth := max(0, sym.level-1)
	padLeft := 8 + float32(depth)*tocLevelIndent
	row := ui.ButtonBase(c).FillWidth().Padding(5, 8, 5, padLeft).Radius(radiusSmall).
		Justify(ui.Start).AlignItems(ui.Center).Role(ui.RoleButton).Label(sym.name)
	if row.Hovered() {
		row.Background(colors.glassHover)
	}
	if row.Clicked() {
		d.tocOpen = false
		a.jumpToMarkdownHeading(d, sym)
	}
	weight := 400
	color := colors.text
	switch {
	case sym.level <= 1:
		weight = 600
	case sym.level == 2:
		weight = 500
	case sym.level >= 4:
		color = colors.muted
	}
	row.Children(func() {
		ui.Text(c, sym.name).FontSize(smallFontSize).FontWeight(weight).TextColor(color).MaxLines(1).Shrink(1)
	})
}

// markdownHeadingsFor returns the document's headings, reusing the breadcrumb
// parse when up to date.
func (a *App) markdownHeadingsFor(d *document) []outlineSymbol {
	if d == nil || d.editor == nil || !d.isMarkdown() {
		return nil
	}
	if a.breadcrumbMatches(d) && a.breadcrumb.version == d.editor.Buffer.Version() && len(a.breadcrumb.symbols) > 0 {
		return a.breadcrumb.symbols
	}
	return markdownOutlineSymbols(d)
}

// jumpToMarkdownHeading scrolls smoothly inside Preview (without leaving it),
// syncs both panes in Split mode, or reveals the line in Source mode.
func (a *App) jumpToMarkdownHeading(d *document, sym outlineSymbol) {
	if d == nil || d.editor == nil {
		return
	}
	pos := editorPos(d, sym.span.Start)
	slug := markdown.Slug(sym.name)
	switch d.markdownView {
	case markdownPreview:
		if slug != "" {
			d.markdownOptions.Anchor = slug
			d.markdownOptions.AnchorVersion++
		}
	case markdownSplit:
		if slug != "" {
			d.markdownOptions.Anchor = slug
			d.markdownOptions.AnchorVersion++
		}
		d.editor.GoTo(pos)
	default:
		d.reveal(pos, pos)
	}
}
