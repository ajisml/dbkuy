package main

// app.go — keadaan aplikasi + penyimpanan lokal.
// Folder data: os.UserConfigDir()/DBKuy (%AppData%\DBKuy di Windows);
// folder instalasi tidak pernah ditulis. Isi: connections.json (TANPA
// password), history.json, settings.json (tema), dbkuy.log.
// Password MySQL: Windows Credential Manager; non-Windows hanya memori
// sesi. passwordSaved hanya true bila benar ada di Credential Manager
// atau di memori sesi ini.

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type session struct {
	conn Connection
	db   *sql.DB
}

type App struct {
	ctx context.Context

	mu          sync.Mutex
	configDir   string
	connections []Connection
	history     []HistoryItem
	theme       string
	sessions    map[string]*session
	memPassword map[string]string
	eksporMu    sync.Mutex // satu ekspor streaming dalam satu waktu
}

func dirDataApp() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		// Pola sama dengan POS Kaskuy: jangan pernah menghasilkan
		// path kosong/relatif tak terduga.
		home, herr := os.UserHomeDir()
		if herr == nil && home != "" {
			base = filepath.Join(home, ".config")
		} else {
			base = "."
		}
	}
	return filepath.Join(base, "DBKuy")
}

func NewApp() *App { return newAppDi(dirDataApp()) }

func newAppDi(dir string) *App {
	a := &App{
		configDir:   dir,
		connections: []Connection{},
		history:     []HistoryItem{},
		theme:       "dark",
		sessions:    map[string]*session{},
		memPassword: map[string]string{},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("peringatan: folder data %s tidak bisa dibuat: %v", dir, err)
	}
	a.muat()
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	log.Printf("DBKuy %s jalan; folder data %s", versiApp, a.configDir)
}

func bacaJSON(path string, v any) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if err := json.Unmarshal(b, v); err != nil {
		log.Printf("peringatan: %s rusak (%v) — diabaikan, file tidak ditimpa sampai ada perubahan", path, err)
	}
}

func tulisJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (a *App) muat() {
	bacaJSON(filepath.Join(a.configDir, "connections.json"), &a.connections)
	bacaJSON(filepath.Join(a.configDir, "history.json"), &a.history)
	var s struct {
		Theme string `json:"theme"`
	}
	bacaJSON(filepath.Join(a.configDir, "settings.json"), &s)
	if s.Theme != "" {
		a.theme = s.Theme
	}
	if a.connections == nil {
		a.connections = []Connection{}
	}
	if a.history == nil {
		a.history = []HistoryItem{}
	}
}

func idBaru() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// passwordUntuk: memori sesi dulu, lalu Credential Manager.
func (a *App) passwordUntuk(id string) (string, bool) {
	if p, ok := a.memPassword[id]; ok {
		return p, true
	}
	return credGet(id)
}

func (a *App) denganStatusPassword(c Connection) Connection {
	_, ok := a.passwordUntuk(c.ID)
	c.PasswordSaved = ok && c.Type == "mysql"
	return c
}

func (a *App) Bootstrap() Bootstrap {
	a.mu.Lock()
	defer a.mu.Unlock()
	conns := make([]Connection, 0, len(a.connections))
	for _, c := range a.connections {
		conns = append(conns, a.denganStatusPassword(c))
	}
	hist := append([]HistoryItem{}, a.history...)
	return Bootstrap{Connections: conns, History: hist, Theme: a.theme,
		Version: versiApp, ConfigDir: a.configDir}
}

func (a *App) simpanKoneksi() error {
	// Tulis tanpa password (memang tidak ada field-nya) dan tanpa
	// passwordSaved sesaat yang bisa basi.
	salin := make([]Connection, len(a.connections))
	for i, c := range a.connections {
		c.PasswordSaved = false
		salin[i] = c
	}
	return tulisJSON(filepath.Join(a.configDir, "connections.json"), salin)
}

func normalkanKoneksi(c Connection) (Connection, error) {
	c.Name = strings.TrimSpace(c.Name)
	c.Type = strings.ToLower(strings.TrimSpace(c.Type))
	c.Host = strings.TrimSpace(c.Host)
	c.User = strings.TrimSpace(c.User)
	c.Database = strings.TrimSpace(c.Database)
	c.File = strings.TrimSpace(c.File)
	if c.Name == "" {
		return c, errors.New("nama koneksi belum diisi")
	}
	switch c.Type {
	case "mysql":
		if c.Host == "" {
			c.Host = "127.0.0.1"
		}
		if c.Port == 0 {
			c.Port = 3306
		}
		if c.Port < 1 || c.Port > 65535 {
			return c, fmt.Errorf("port %d tidak valid", c.Port)
		}
		if c.User == "" {
			return c, errors.New("user MySQL belum diisi")
		}
	case "sqlite":
		if c.File == "" {
			return c, errors.New("file SQLite belum dipilih")
		}
	default:
		return c, fmt.Errorf("jenis koneksi %q belum didukung (mysql atau sqlite)", c.Type)
	}
	return c, nil
}

func (a *App) SaveConnection(in ConnectionInput) (Connection, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := normalkanKoneksi(in.connection())
	if err != nil {
		return Connection{}, err
	}
	idx := -1
	for i, lama := range a.connections {
		if lama.ID == c.ID && c.ID != "" {
			idx = i
			break
		}
	}
	if idx < 0 {
		c.ID = idBaru()
		a.connections = append(a.connections, c)
		idx = len(a.connections) - 1
	} else {
		a.connections[idx] = c
	}
	if in.Password != "" && c.Type == "mysql" {
		a.memPassword[c.ID] = in.Password
		if credDidukung {
			if err := credSave(c.ID, c.User, in.Password); err != nil {
				// Jangan jatuh ke teks biasa: password tetap hanya di
				// memori sesi ini, dan kegagalannya dicatat.
				log.Printf("peringatan: password koneksi %s gagal masuk Credential Manager: %v", c.Name, err)
			}
		}
	}
	// Password kosong saat edit = pertahankan yang tersimpan.
	if err := a.simpanKoneksi(); err != nil {
		return Connection{}, fmt.Errorf("gagal menyimpan koneksi: %w", err)
	}
	return a.denganStatusPassword(a.connections[idx]), nil
}

func (a *App) DeleteConnection(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	baru := a.connections[:0:0]
	ketemu := false
	for _, c := range a.connections {
		if c.ID == id {
			ketemu = true
			continue
		}
		baru = append(baru, c)
	}
	if !ketemu {
		return errors.New("koneksi tidak ditemukan")
	}
	a.connections = baru
	if s, ok := a.sessions[id]; ok {
		_ = s.db.Close()
		delete(a.sessions, id)
	}
	delete(a.memPassword, id)
	credDelete(id)
	return a.simpanKoneksi()
}

func (a *App) cariKoneksi(id string) (Connection, bool) {
	for _, c := range a.connections {
		if c.ID == id {
			return c, true
		}
	}
	return Connection{}, false
}

func (a *App) ListHistory() []HistoryItem {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]HistoryItem{}, a.history...)
}

func (a *App) ClearHistory() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.history = []HistoryItem{}
	return tulisJSON(filepath.Join(a.configDir, "history.json"), a.history)
}

func (a *App) SaveTheme(theme string) error {
	theme = strings.TrimSpace(theme)
	if theme == "" {
		return errors.New("tema kosong")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.theme = theme
	return tulisJSON(filepath.Join(a.configDir, "settings.json"),
		map[string]string{"theme": theme})
}

// catatRiwayat: terbaru di depan, maks 500.
func (a *App) catatRiwayat(item HistoryItem) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.history = append([]HistoryItem{item}, a.history...)
	if len(a.history) > 500 {
		a.history = a.history[:500]
	}
	if err := tulisJSON(filepath.Join(a.configDir, "history.json"), a.history); err != nil {
		log.Printf("peringatan: riwayat gagal disimpan: %v", err)
	}
}
