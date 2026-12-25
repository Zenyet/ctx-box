package main

import (
	"context"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	ctx := context.Background()
	InitObservability(ctx)

	lib := NewLibrary()
	a := newApp(lib)
	mygo.App.OnLocaleChanged(func(string) { a.localeChanged() })

	mygo.App.WhenReady(func() {
		a.localeChoice = mygo.App.ChosenLocale()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:                "ctx-box",
			Width:                1440,
			Height:               900,
			MinWidth:             1040,
			MinHeight:            640,
			BackgroundColor:      "light-dark(#E7EAF0, #0A0C10)",
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 18, Y: 19},
			StateKey:             "main",
			Content:              ui.View(a.view),
		})
		a.win = win
		go a.load()
	})
	if err := mygo.App.Run(); err != nil {
		obsError(ctx, "app stopped", "error", err)
		ShutdownObservability(ctx)
		log.Fatal(err)
	}
	ShutdownObservability(ctx)
}
