package main

import (
	_ "embed"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed appicon.png
var appIcon []byte

func main() {
	mygo.App.WhenReady(func() {
		if err := mygo.App.Dock.SetIcon(appIcon); err != nil {
			log.Printf("app icon: %v", err)
		}
		a := newApp()
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "Emoji Picker",
			Width:           windowWidth,
			Height:          windowHeight,
			Frameless:       true,
			Transparent:     true,
			CornerRadius:    22,
			BackgroundColor: "#1c1d1f",
			DisableResize:   true,
			Content:         ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
