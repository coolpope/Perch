package app

import (
	"bytes"
	_ "embed"
	"image/png"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/icon-128.png
var embeddedAppIconPNG []byte

var (
	appIconOnce   sync.Once
	appIconBitmap *ui.Bitmap
)

// loadAppIcon decodes Perch's embedded Retina app icon once for reuse across
// Welcome, Settings, and Updates without touching disk on startup.
func loadAppIcon() *ui.Bitmap {
	appIconOnce.Do(func() {
		img, err := png.Decode(bytes.NewReader(embeddedAppIconPNG))
		if err != nil {
			return
		}
		appIconBitmap = ui.NewBitmap(img)
	})
	return appIconBitmap
}

// appIconView renders Perch's full-color macOS squircle icon at size×size DIPs.
func appIconView(c *ui.Context, size float32) ui.Element {
	bmp := loadAppIcon()
	if bmp == nil {
		return ui.Icon(c, iconPerch).FontSize(size * 0.6)
	}
	return ui.Image(c, bmp).Size(size, size).Shrink(0).Fit(ui.Contain).AccessHidden(true)
}
