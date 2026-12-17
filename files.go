package main

// files.go — dialog file asli Wails. Penulisan ekspor streaming ada
// di export.go; di sini hanya dialog + simpan teks (ExportText).

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func filterUntukFormat(format string) runtime.FileFilter {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "csv":
		return runtime.FileFilter{DisplayName: "CSV (*.csv)", Pattern: "*.csv"}
	case "json":
		return runtime.FileFilter{DisplayName: "JSON (*.json)", Pattern: "*.json"}
	case "sql":
		return runtime.FileFilter{DisplayName: "SQL (*.sql)", Pattern: "*.sql"}
	case "svg":
		return runtime.FileFilter{DisplayName: "SVG (*.svg)", Pattern: "*.svg"}
	default:
		return runtime.FileFilter{DisplayName: "Teks (*.txt)", Pattern: "*.txt"}
	}
}

// namaFileSaran membersihkan nama saran dialog jadi basename saja.
// paksaExt: ekstensi wajib .ext (csv/json/sql/svg); selain itu .ext
// hanya ditambah bila nama belum punya ekstensi (teks bebas).
func namaFileSaran(saran, bawaan, ext string, paksaExt bool) string {
	nama := filepath.Base(strings.ReplaceAll(strings.TrimSpace(saran), `\`, "/"))
	if nama == "" || nama == "." || nama == string(filepath.Separator) {
		nama = bawaan
	}
	if paksaExt {
		if !strings.HasSuffix(strings.ToLower(nama), "."+ext) {
			nama += "." + ext
		}
	} else if filepath.Ext(nama) == "" {
		nama += "." + ext
	}
	return nama
}

// pilihPathSimpan membuka dialog simpan asli. "" = dibatalkan pengguna.
// Ekspor membuka dialog ini SEBELUM query panjang berjalan.
func (a *App) pilihPathSimpan(judul, nama string, filter runtime.FileFilter) (string, error) {
	if a.ctx == nil {
		return "", errors.New("jendela aplikasi belum siap")
	}
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: judul, DefaultFilename: nama,
		Filters: []runtime.FileFilter{filter},
	})
}

// simpanLewatDialog membuka dialog simpan asli lalu menulis isi secara
// atomik (file sementara + rename). "" berarti dibatalkan pengguna.
func (a *App) simpanLewatDialog(judul, nama string, filter runtime.FileFilter, isi []byte) (string, error) {
	path, err := a.pilihPathSimpan(judul, nama, filter)
	if err != nil || path == "" {
		return "", err
	}
	hasil, err := tulisFileAtomik(path, func(w io.Writer) (int64, string, error) {
		_, err := w.Write(isi)
		return 0, "", err
	})
	if err != nil {
		return "", fmt.Errorf("gagal menulis %s: %w", path, err)
	}
	return hasil.Path, nil
}

// ChooseSQLiteFile: create=true dialog simpan (file baru), selain itu
// dialog buka. "" berarti dibatalkan.
func (a *App) ChooseSQLiteFile(create bool) (string, error) {
	if a.ctx == nil {
		return "", errors.New("jendela aplikasi belum siap")
	}
	filters := []runtime.FileFilter{
		{DisplayName: "SQLite (*.db;*.sqlite;*.sqlite3)", Pattern: "*.db;*.sqlite;*.sqlite3"},
		{DisplayName: "Semua file (*.*)", Pattern: "*.*"},
	}
	if create {
		return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
			Title: "Buat file SQLite baru", DefaultFilename: "database.db", Filters: filters,
		})
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Buka file SQLite", Filters: filters,
	})
}
