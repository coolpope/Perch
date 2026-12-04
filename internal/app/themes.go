package app

import (
	"image"
	"image/color"

	"github.com/egoist/mygo/ui"

	"github.com/marukolibro/Perch/internal/settings"
	"github.com/marukolibro/Perch/locales"
)

const (
	// grainTile is the side of the paper grain's tile, in pixels and points.
	grainTile int = 192
	// paperGrainLight and paperGrainDark are how strongly the grain marks
	// the sheet, as a fraction of full black or white.
	paperGrainLight float32 = 0.035
	paperGrainDark  float32 = 0.03
)

// themeChoice is a theme the settings offer.
type themeChoice struct {
	id    settings.Theme
	name  func() string
	about func() string
}

// themeChoices lists the themes in the order the settings show them.
func themeChoices() []themeChoice {
	return []themeChoice{
		{settings.ThemePerch, func() string { return "Perch" }, locales.ThemePerchAbout},
		{settings.ThemePaper, func() string { return "Paper" }, locales.ThemePaperAbout},
		{settings.ThemeWarm, func() string { return "Warm" }, locales.ThemeWarmAbout},
	}
}

// paletteFor returns the colors of a theme in one appearance.
func paletteFor(theme settings.Theme, dark bool) palette {
	switch {
	case theme == settings.ThemePaper && dark:
		return paperDarkPalette().completed(true)
	case theme == settings.ThemePaper:
		return paperLightPalette().completed(false)
	case theme == settings.ThemeWarm && dark:
		return warmDarkPalette().completed(true)
	case theme == settings.ThemeWarm:
		return warmLightPalette().completed(false)
	case dark:
		return perchDarkPalette().completed(true)
	default:
		return perchLightPalette().completed(false)
	}
}

// completed fills the colors a theme leaves to follow from its others.
func (p palette) completed(dark bool) palette {
	if p.elevated.A == 0 {
		p.elevated = p.sidebar
	}
	if p.glassHover.A == 0 {
		if dark {
			p.glassHover = ui.RGBA(255, 255, 255, 0.075)
		} else {
			p.glassHover = ui.RGBA(15, 23, 42, 0.065)
		}
	}
	if p.glassSelected.A == 0 {
		if dark {
			p.glassSelected = ui.RGBA(255, 255, 255, 0.12)
		} else {
			p.glassSelected = ui.RGBA(15, 23, 42, 0.105)
		}
	}
	if p.chromeBorder.A == 0 {
		if dark {
			p.chromeBorder = ui.RGBA(255, 255, 255, 0.11)
		} else {
			p.chromeBorder = ui.RGBA(15, 23, 42, 0.09)
		}
	}
	if p.accentText.A == 0 {
		p.accentText = ui.Hex("#ffffff")
	}
	if p.fill.A == 0 {
		p.fill = p.accent
	}
	if p.code.A == 0 {
		p.code = p.text
	}
	if p.gutter.A == 0 {
		p.gutter = p.muted.Alpha(0.55)
	}
	if p.gutterNow.A == 0 {
		p.gutterNow = p.text
	}
	if p.selection.A == 0 {
		p.selection = p.accent.Alpha(0.22)
	}
	return p
}

// perchLightPalette is the daylight twin of Perch's obsidian-and-sapphire app
// icon: optical white surfaces, cool titanium glass chrome, and electric
// sapphire accents.
func perchLightPalette() palette {
	return palette{
		background:   ui.Hex("#ffffff"),
		elevated:     ui.Hex("#f4f7fb"),
		sidebar:      ui.Hex("#edf2f8"),
		hover:        ui.Hex("#e3ebf5"),
		border:       ui.RGBA(14, 24, 44, 0.09),
		chromeBorder: ui.RGBA(14, 24, 44, 0.10),
		text:         ui.Hex("#101622"),
		muted:        ui.Hex("#5c6b82"),
		accent:       ui.Hex("#1877f7"),
		warning:      ui.Hex("#b4690e"),
		danger:       ui.Hex("#d93044"),
		keyword:      ui.Hex("#5a4be0"),
		typeName:     ui.Hex("#087f7c"),
		function:     ui.Hex("#0f62d8"),
		str:          ui.Hex("#0c8252"),
		number:       ui.Hex("#b9560a"),
		comment:      ui.Hex("#8190a7"),
		markup:       ui.Hex("#7849c2"),
		code:         ui.Hex("#172030"),
		gutter:       ui.Hex("#8c9bb1"),
		gutterNow:    ui.Hex("#101622"),
		selection:    ui.RGBA(24, 119, 247, 0.17),
		added:        ui.Hex("#10985c"),
		changed:      ui.Hex("#1877f7"),
		removed:      ui.Hex("#e03647"),
	}
}

// perchDarkPalette pulls directly from Perch's obsidian Liquid Glass app icon:
// deep blue-slate titanium surfaces, optical frosted-white typography, and the
// icon's electric sapphire horizontal accent.
func perchDarkPalette() palette {
	return palette{
		background:    ui.Hex("#131822"),
		elevated:      ui.Hex("#1b2230"),
		sidebar:       ui.Hex("#0d1118"),
		hover:         ui.Hex("#242d3e"),
		glassHover:    ui.RGBA(216, 232, 255, 0.08),
		glassSelected: ui.RGBA(46, 139, 255, 0.16),
		border:        ui.RGBA(208, 226, 255, 0.095),
		chromeBorder:  ui.RGBA(208, 226, 255, 0.125),
		text:          ui.Hex("#eaf1fb"),
		muted:         ui.Hex("#8696ae"),
		accent:        ui.Hex("#2e8bff"),
		warning:       ui.Hex("#efb348"),
		danger:        ui.Hex("#ff6470"),
		keyword:       ui.Hex("#a89cff"),
		typeName:      ui.Hex("#4fd8ca"),
		function:      ui.Hex("#66b2ff"),
		str:           ui.Hex("#73dca6"),
		number:        ui.Hex("#f0b86b"),
		comment:       ui.Hex("#62728b"),
		markup:        ui.Hex("#c6a4ff"),
		code:          ui.Hex("#dde6f4"),
		gutter:        ui.Hex("#58677e"),
		gutterNow:     ui.Hex("#eaf1fb"),
		selection:     ui.RGBA(46, 139, 255, 0.24),
		added:         ui.Hex("#27c983"),
		changed:       ui.Hex("#2e8bff"),
		removed:       ui.Hex("#ff6470"),
	}
}

// paperLightPalette is one neutral grey sheet with near-black ink and a single
// blue accent, under a fine grain.
func paperLightPalette() palette {
	return palette{
		background: ui.Hex("#f4f4f2"),
		elevated:   ui.Hex("#ecece9"),
		sidebar:    ui.Hex("#e8e8e5"),
		hover:      ui.Hex("#deded9"),
		border:     ui.RGBA(15, 23, 42, 0.09),
		text:       ui.Hex("#111111"),
		muted:      ui.Hex("#666666"),
		accent:     ui.Hex("#3d75f0"),
		warning:    ui.Hex("#8A5A00"),
		danger:     ui.Hex("#B3261E"),
		keyword:    ui.Hex("#2F5FD0"),
		typeName:   ui.Hex("#2F6F6A"),
		function:   ui.Hex("#3A4A6B"),
		str:        ui.Hex("#4F6B2E"),
		number:     ui.Hex("#8A5A00"),
		comment:    ui.Hex("#8C8C8C"),
		markup:     ui.Hex("#6A4FB0"),
		fillText:   ui.Hex("#FFFFFF"),
		grain:      paperGrainLight,
	}
}

// paperDarkPalette is the paper theme on a dark sheet.
func paperDarkPalette() palette {
	return palette{
		background: ui.Hex("#181818"),
		elevated:   ui.Hex("#202020"),
		sidebar:    ui.Hex("#141414"),
		hover:      ui.Hex("#2C2C2C"),
		border:     ui.RGBA(255, 255, 255, 0.09),
		text:       ui.Hex("#EDEDED"),
		muted:      ui.Hex("#A0A0A0"),
		accent:     ui.Hex("#7AA2FF"),
		warning:    ui.Hex("#D9A441"),
		danger:     ui.Hex("#E5705F"),
		keyword:    ui.Hex("#7AA2FF"),
		typeName:   ui.Hex("#7CC4BC"),
		function:   ui.Hex("#C6CFE0"),
		str:        ui.Hex("#A9C77A"),
		number:     ui.Hex("#DDB061"),
		comment:    ui.Hex("#707070"),
		markup:     ui.Hex("#C3A0E0"),
		fillText:   ui.Hex("#111111"),
		grain:      paperGrainDark,
	}
}

// warmLightPalette is warm paper with cobalt accents for long reading sessions.
func warmLightPalette() palette {
	return palette{
		background: ui.Hex("#fbfaf7"),
		elevated:   ui.Hex("#f3f1eb"),
		sidebar:    ui.Hex("#efece5"),
		hover:      ui.Hex("#e7e3da"),
		border:     ui.RGBA(42, 40, 36, 0.10),
		text:       ui.Hex("#2a2824"),
		muted:      ui.Hex("#787268"),
		accent:     ui.Hex("#1464f0"),
		warning:    ui.Hex("#9A6A10"),
		danger:     ui.Hex("#B3382C"),
		keyword:    ui.Hex("#A8461F"),
		typeName:   ui.Hex("#1F7A6D"),
		function:   ui.Hex("#2F5FA8"),
		str:        ui.Hex("#55792A"),
		number:     ui.Hex("#9A6A10"),
		comment:    ui.Hex("#9A9487"),
		markup:     ui.Hex("#7A4A9E"),
	}
}

// warmDarkPalette is warm graphite with soft cobalt accents.
func warmDarkPalette() palette {
	return palette{
		background: ui.Hex("#1c1b19"),
		elevated:   ui.Hex("#24221f"),
		sidebar:    ui.Hex("#161513"),
		hover:      ui.Hex("#2d2b27"),
		border:     ui.RGBA(255, 250, 240, 0.095),
		text:       ui.Hex("#e7e2d9"),
		muted:      ui.Hex("#938d82"),
		accent:     ui.Hex("#4a9dff"),
		warning:    ui.Hex("#D9A441"),
		danger:     ui.Hex("#E5705F"),
		keyword:    ui.Hex("#E59068"),
		typeName:   ui.Hex("#6CC4B4"),
		function:   ui.Hex("#8DB4EA"),
		str:        ui.Hex("#A9C77A"),
		number:     ui.Hex("#DDB061"),
		comment:    ui.Hex("#6F6A60"),
		markup:     ui.Hex("#C3A0E0"),
	}
}

// grainHash is a small integer hash that makes the grain the same every time.
func grainHash(x uint32, y uint32) uint32 {
	h := x*374761393 + y*668265263
	h = (h ^ (h >> 13)) * 1274126177
	return h ^ (h >> 16)
}

// grainImage bakes a tile of faint specks: dark ones for a light sheet and
// light ones for a dark sheet. Its pixels are premultiplied by their alpha.
func grainImage(strength float32, dark bool) *image.RGBA {
	tile := image.NewRGBA(image.Rect(0, 0, grainTile, grainTile))
	for y := range grainTile {
		for x := range grainTile {
			noise := float32(grainHash(uint32(x), uint32(y))&0xFF) / 255
			alpha := uint8(noise*strength*255 + 0.5)
			ink := uint8(0)
			if dark {
				ink = alpha
			}
			tile.SetRGBA(x, y, color.RGBA{R: ink, G: ink, B: ink, A: alpha})
		}
	}
	return tile
}

// grainView lays the theme's grain over the window, where the pointer passes
// through it.
func (a *App) grainView(c *ui.Context) {
	grain := a.look.grain
	if grain == nil {
		return
	}
	size := float32(grainTile)
	ui.Box(c.Key("grain")).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().IgnoreInput(true).AccessHidden(true).
		Draw(func(p *ui.Painter, r ui.Rect) {
			for y := float32(0); y < r.H; y += size {
				for x := float32(0); x < r.W; x += size {
					tile := ui.Rect{X: r.X + x, Y: r.Y + y, W: min(size, r.W-x), H: min(size, r.H-y)}
					p.ImageRegion(grain, ui.Rect{W: tile.W, H: tile.H}, tile, ui.ImageOptions{})
				}
			}
		})
}

// themePreview draws a small macOS Tahoe glass-sidebar + floating-stage window
// in a theme's colors.
func themePreview(p *ui.Painter, r ui.Rect, colors palette) {
	p.Fill(r, colors.sidebar, 0)
	rail := r.W * 0.30
	// Mini traffic light dots in the glass sidebar header.
	for i, c := range []ui.Color{ui.Hex("#FF5F57"), ui.Hex("#FEBC2E"), ui.Hex("#28C840")} {
		p.Fill(ui.Rect{X: r.X + 7 + float32(i)*6, Y: r.Y + 7, W: 3.5, H: 3.5}, c, 1.75)
	}
	// Floating rounded editor stage card.
	panel := ui.Rect{X: r.X + rail + 2, Y: r.Y + 5, W: r.W - rail - 7, H: r.H - 10}
	p.Fill(panel, colors.background, 7)
	// Pill tab strip inside the stage header.
	p.Fill(ui.Rect{X: panel.X + 6, Y: panel.Y + 5, W: 26, H: 7}, colors.elevated, 3.5)
	p.Fill(ui.Rect{X: panel.X + 35, Y: panel.Y + 5, W: 20, H: 7}, colors.glassHover, 3.5)
	p.Fill(ui.Rect{X: panel.X, Y: panel.Y + 15, W: panel.W, H: 1}, colors.border, 0)
	// Sidebar rows.
	for row, width := range []float32{0.68, 0.50, 0.74, 0.42} {
		bar := ui.Rect{X: r.X + 8, Y: r.Y + 20 + float32(row)*11, W: (rail - 14) * width * 1.25, H: 4}
		tint := colors.muted.Alpha(0.55)
		if row == 1 {
			tint = colors.accent.Alpha(0.85)
		}
		p.Fill(bar, tint, 2)
	}
	lines := []struct {
		indent float32
		parts  []ui.Color
		widths []float32
	}{
		{0, []ui.Color{colors.keyword, colors.function}, []float32{14, 26}},
		{8, []ui.Color{colors.typeName, colors.code}, []float32{20, 18}},
		{8, []ui.Color{colors.keyword, colors.str}, []float32{12, 34}},
		{8, []ui.Color{colors.comment}, []float32{42}},
		{0, []ui.Color{colors.number, colors.code}, []float32{10, 24}},
	}
	for row, line := range lines {
		x := panel.X + 8 + line.indent
		for index, part := range line.parts {
			width := min(line.widths[index], panel.X+panel.W-x-6)
			if width <= 0 {
				break
			}
			p.Fill(ui.Rect{X: x, Y: panel.Y + 22 + float32(row)*10, W: width, H: 4}, part, 2)
			x += width + 4
		}
	}
	dot := ui.Rect{X: panel.X + panel.W - 22, Y: panel.Y + panel.H - 12, W: 16, H: 7}
	p.Fill(dot, colors.accent, 3.5)
}
