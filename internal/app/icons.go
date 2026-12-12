package app

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

// The icons are Lucide (ISC), embedded so the binary carries no assets of its
// own. MyGo parses an SVG once and draws it in the text color.
//
//go:embed icons/*.svg
var iconFiles embed.FS

//go:embed icons/app.png
var appIconPNG []byte

// appIcon is the window's mark beside the wordmark. Decoded once: bitmaps
// are not free to make.
var appIcon = func() *ui.Bitmap {
	bitmap, err := ui.DecodeBitmap(appIconPNG)
	if err != nil {
		panic("decode app icon: " + err.Error())
	}
	return bitmap
}()

func loadIcon(name string) *ui.SVG {
	data, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic("missing embedded icon: " + name)
	}
	return ui.MustParseSVG(data)
}

var (
	iconPlus         = loadIcon("plus")
	iconMinus        = loadIcon("minus")
	iconSettings     = loadIcon("settings")
	iconPanelClose   = loadIcon("panel-left-close")
	iconPanelOpen    = loadIcon("panel-left-open")
	iconSun          = loadIcon("sun")
	iconMoon         = loadIcon("moon")
	iconArrowUp      = loadIcon("arrow-up")
	iconStop         = loadIcon("square")
	iconCopy         = loadIcon("copy")
	iconBranch       = loadIcon("git-branch")
	iconEdit         = loadIcon("square-pen")
	iconRetry        = loadIcon("rotate-cw")
	iconChevronDown  = loadIcon("chevron-down")
	iconChevronRight = loadIcon("chevron-right")
	iconChevrons     = loadIcon("chevrons-up-down")
	iconCheck        = loadIcon("check")
	iconX            = loadIcon("x")
	iconTrash        = loadIcon("trash-2")
	iconSearch       = loadIcon("search")
	iconGlobe        = loadIcon("globe")
	iconPalette      = loadIcon("palette")
	iconBot          = loadIcon("bot")
	iconBrain        = loadIcon("brain")
	iconCPU          = loadIcon("cpu")
	iconMessage      = loadIcon("message-square")
	iconSpinner      = loadIcon("loader-circle")
	iconBack         = loadIcon("arrow-left")
	iconEye          = loadIcon("eye")
	iconEyeOff       = loadIcon("eye-off")
	iconServer       = loadIcon("server")
	iconKey          = loadIcon("key-round")
)
