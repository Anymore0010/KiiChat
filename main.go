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
			Width:         980,
			Height:        760,
			MinWidth:      640,
			MinHeight:     520,
			StateKey:      "main",
			TitleBarStyle: titleBar,
			Content:       ui.View(kiichat.View),
		})
		kiichat.SetWindow(win)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
