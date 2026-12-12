package main

// files.go — dialog file asli Wails + ekspor CSV/JSON/SQL.

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func isiCSV(req ExportRequest) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\xef\xbb\xbf") // BOM supaya Excel membaca UTF-8 benar
	w := csv.NewWriter(&buf)
	if err := w.Write(req.Columns); err != nil {
		return nil, err
	}
	for _, baris := range req.Rows {
		sel := make([]string, len(req.Columns))
		for i := range sel {
			if i < len(baris) && baris[i] != nil {
				sel[i] = *baris[i]
			}
		}
		if err := w.Write(sel); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func isiJSON(req ExportRequest) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("[\n")
	for r, baris := range req.Rows {
		buf.WriteString("  {")
		for i, kolom := range req.Columns {
			if i > 0 {
				buf.WriteString(", ")
			}
			k, _ := json.Marshal(kolom)
			buf.Write(k)
			buf.WriteString(": ")
			if i < len(baris) && baris[i] != nil {
				v, _ := json.Marshal(*baris[i])
				buf.Write(v)
			} else {
				buf.WriteString("null")
			}
		}
		buf.WriteString("}")
		if r < len(req.Rows)-1 {
			buf.WriteString(",")
		}
		buf.WriteString("\n")
	}
	buf.WriteString("]\n")
	return buf.Bytes(), nil
}

// isiEkspor menyusun isi file ekspor data menurut formatnya.
func (a *App) isiEkspor(req ExportRequest) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(req.Format)) {
	case "csv":
		return isiCSV(req)
	case "json":
		return isiJSON(req)
	case "sql":
		sqlText, err := a.BuildInsertSQL(req)
		return []byte(sqlText), err
	default:
		return nil, fmt.Errorf("format ekspor %q belum didukung (csv, json, atau sql)", req.Format)
	}
}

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

// simpanLewatDialog membuka dialog simpan asli lalu menulis isi.
// "" berarti dibatalkan pengguna.
func (a *App) simpanLewatDialog(judul, nama string, filter runtime.FileFilter, isi []byte) (string, error) {
	if a.ctx == nil {
		return "", errors.New("jendela aplikasi belum siap")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: judul, DefaultFilename: nama,
		Filters: []runtime.FileFilter{filter},
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, isi, 0o644); err != nil {
		return "", fmt.Errorf("gagal menulis %s: %w", path, err)
	}
	return path, nil
}

// ExportData membuka dialog simpan asli; "" berarti dibatalkan pengguna.
func (a *App) ExportData(req ExportRequest) (string, error) {
	if a.ctx == nil {
		return "", errors.New("jendela aplikasi belum siap")
	}
	format := strings.ToLower(strings.TrimSpace(req.Format))
	isi, err := a.isiEkspor(req)
	if err != nil {
		return "", err
	}
	return a.simpanLewatDialog("Ekspor data",
		namaFileSaran(req.SuggestedName, "dbkuy-ekspor", format, true),
		filterUntukFormat(format), isi)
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
