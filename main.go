package main

// main.go — titik masuk Wails v2. Jendela SELALU dibuka: config rusak
// atau database mati tidak boleh membuat .exe GUI mati diam-diam
// (pelajaran POS Kaskuy).
//
// v0.2.1 (laporan 15 Des 2026: exe v0.2.0 "close sendiri" di Windows
// asli, tanpa pesan apa pun): startup kini dicatat BERTAHAP ke
// %AppData%\DBKuy\dbkuy.log (fallback: folder exe, lalu folder temp),
// panic di main/OnStartup di-recover + stack ditulis ke log, dan
// kegagalan wails.Run/panic ditampilkan sebagai MessageBox Windows
// asli berisi error + lokasi log. Di Windows stdout/stderr proses
// juga dialihkan ke file log yang sama (startup_windows.go), karena
// jalur error WebView2 Wails (go-webview2 edge.Chromium.errorCallback)
// menulis lewat fmt.Printf lalu os.Exit(1) — di .exe GUI tanpa konsol
// pesan itu sebelumnya hilang total dan aplikasi terlihat "close
// sendiri". Jalur data WebView2 kini eksplisit di dalam folder data
// aplikasi, bukan default %AppData%\dbkuy.exe.

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	winoptions "github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

// pathLogAktif = lokasi dbkuy.log yang benar-benar berhasil dibuka
// ("" bila semua fallback gagal). Ditampilkan di MessageBox error.
var pathLogAktif string

// siapkanLog membuka dbkuy.log (append) di folder data pengguna;
// bila tidak bisa, coba folder exe, lalu folder temp. Mengembalikan
// path yang dipakai ("" bila semuanya gagal).
func siapkanLog(dir string) string {
	kandidat := []string{dir}
	if exe, err := os.Executable(); err == nil {
		kandidat = append(kandidat, filepath.Dir(exe))
	}
	kandidat = append(kandidat, os.TempDir())
	for _, d := range kandidat {
		if d == "" {
			continue
		}
		if err := os.MkdirAll(d, 0o755); err != nil {
			continue
		}
		p := filepath.Join(d, "dbkuy.log")
		f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			continue
		}
		log.SetOutput(f)
		log.SetFlags(log.LstdFlags)
		pathLogAktif = p
		// Windows: stdout/stderr proses -> file log juga, supaya
		// fmt.Printf jalur error WebView2 dan panic runtime yang
		// tidak ter-recover tetap tercatat (no-op di platform lain).
		alihkanStdKeLog(f)
		return p
	}
	return ""
}

// gagalFatal mencatat error ke log, menampilkannya ke pengguna
// (MessageBox asli di Windows), lalu keluar dengan kode 1. Tidak
// pernah mati diam-diam.
func gagalFatal(format string, args ...any) {
	pesan := fmt.Sprintf(format, args...)
	log.Printf("FATAL: %s", pesan)
	detail := pesan
	if pathLogAktif != "" {
		detail += "\n\nDetail lengkap ada di file log:\n" + pathLogAktif
	} else {
		detail += "\n\n(File log tidak bisa dibuat di folder data, folder exe, maupun folder temp.)"
	}
	tampilkanErrorFatal("DBKuy gagal jalan", detail)
	os.Exit(1)
}

// jagaPanic dipakai sebagai defer: panic dicatat + stack, lalu
// ditampilkan ke pengguna, bukan menutup proses tanpa jejak.
func jagaPanic(tahap string) {
	if r := recover(); r != nil {
		log.Printf("PANIC di %s: %v\n%s", tahap, r, debug.Stack())
		gagalFatal("DBKuy berhenti karena error tak terduga di %s:\n%v", tahap, r)
	}
}

func main() {
	debug.SetTraceback("all")
	dir := dirDataApp()
	pathLog := siapkanLog(dir)
	defer jagaPanic("startup (main)")
	exe, _ := os.Executable()
	log.Printf("=== DBKuy %s mulai (log: %s) ===", versiApp, pathLog)
	log.Printf("tahap 1/5: platform %s/%s, Go %s, exe %s, folder data %s",
		runtime.GOOS, runtime.GOARCH, runtime.Version(), exe, dir)

	app := newAppDi(dir)
	log.Printf("tahap 2/5: data lokal dimuat (%d koneksi tersimpan, tema %s)",
		len(app.connections), app.theme)

	// Folder data WebView2 eksplisit di dalam folder data aplikasi.
	// Default Wails adalah %AppData%\<nama exe> (dbkuy.exe) — profil
	// lama yang rusak/terkunci di sana bisa membuat WebView2 gagal
	// dibuat; folder khusus ini mulai bersih dan tidak menyentuh
	// connections.json/history.json/settings.json.
	dirWebView := filepath.Join(dir, "WebView2")
	if err := os.MkdirAll(dirWebView, 0o755); err != nil {
		log.Printf("peringatan: folder WebView2 %s tidak bisa dibuat: %v", dirWebView, err)
	}
	log.Printf("tahap 3/5: memanggil wails.Run (WebView2 user data: %s)", dirWebView)

	err := wails.Run(&options.App{
		Title:     "DBKuy",
		Width:     1440,
		Height:    900,
		MinWidth:  1024,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		Windows: &winoptions.Options{
			WebviewUserDataPath: dirWebView,
		},
		OnStartup: func(ctx context.Context) {
			// Wails menjalankan OnStartup di goroutine sendiri, jadi
			// recover di main tidak menjangkaunya — jaga di sini.
			defer jagaPanic("OnStartup")
			app.startup(ctx)
			log.Printf("tahap 4/5: OnStartup selesai, jendela dibuat")
		},
		OnDomReady: func(ctx context.Context) {
			log.Printf("tahap 5/5: frontend siap (DOM ready) — startup tuntas")
		},
		OnShutdown: func(ctx context.Context) {
			log.Printf("DBKuy ditutup normal")
		},
		Bind: []interface{}{app},
	})
	if err != nil {
		gagalFatal("DBKuy gagal jalan: %v", err)
	}
	log.Printf("wails.Run kembali tanpa error")
}
