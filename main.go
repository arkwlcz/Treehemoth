package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed all:frontend/dist
var assets embed.FS

// version is set at build time: -ldflags "-X main.version=1.2.3"
var version = "1.0.1"

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:            "Treehemoth File Explorer",
		Width:            1400,
		Height:           880,
		MinWidth:         960,
		MinHeight:        600,
		BackgroundColour: &options.RGBA{R: 248, G: 249, B: 250, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		Menu:             app.buildMenu(),
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		OnBeforeClose:    app.beforeClose,
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
		},
		Bind: []interface{}{app},
		Mac: &mac.Options{
			About: &mac.AboutInfo{
				Title:   "Treehemoth File Explorer " + version,
				Message: "Large XML / JSON file explorer",
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// Version returns the application version.
func (a *App) Version() string { return version }
