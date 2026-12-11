package main

import (
	"embed"
	"log"

	"github.com/nawfal-btw/CE1-Group-3/apps/desktop/internal/app"
	"github.com/nawfal-btw/CE1-Group-3/apps/desktop/internal/auth"
	"github.com/nawfal-btw/CE1-Group-3/apps/desktop/internal/config"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	cfg := config.Load()
	application := app.New(cfg, auth.NewManager(cfg))
	if err := wails.Run(&options.App{Title: "Emergency Coordination", Width: 1280, Height: 820, MinWidth: 1024, MinHeight: 680, AssetServer: &assetserver.Options{Assets: assets}, OnStartup: application.Startup, Bind: []interface{}{application}}); err != nil {
		log.Fatal(err)
	}
}
