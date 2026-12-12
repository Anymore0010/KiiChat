// KiiChat is a lightweight, Cherry Studio-style desktop chat client for any
// OpenAI-compatible endpoint, written in Go with MyGo's native UI.
package main

import (
	"log"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/luzov/kiichat/internal/app"
)

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.SetName("KiiChat")

	kiichat := app.New()
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		kiichat.Focus()
	})
	mygo.App.WhenReady(func() {
		titleBar := mygo.TitleBarHidden
		if runtime.GOOS == "darwin" {
			titleBar = mygo.TitleBarHiddenInset
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:         "KiiChat",
			Width:         1180,
			Height:        800,
			MinWidth:      900,
			MinHeight:     600,
			StateKey:      "main-sidebar",
			TitleBarStyle: titleBar,
			Content:       ui.View(kiichat.View),
		})
		kiichat.SetWindow(win)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
