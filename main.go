package main

// main.go — titik masuk Wails v2. Jendela SELALU dibuka: config rusak
// atau database mati tidak boleh membuat .exe GUI mati diam-diam
// (pelajaran POS Kaskuy). Log ke dbkuy.log di folder data pengguna.

import (
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func siapkanLog(dir string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "dbkuy.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		log.SetOutput(f)
		log.SetFlags(log.LstdFlags)
	}
}

func main() {
	dir := dirDataApp()
	siapkanLog(dir)
	app := newAppDi(dir)
	err := wails.Run(&options.App{
		Title:     "DBKuy",
		Width:     1440,
		Height:    900,
		MinWidth:  1024,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup: app.startup,
		Bind:      []interface{}{app},
	})
	if err != nil {
		log.Fatalf("DBKuy gagal jalan: %v", err)
	}
}
