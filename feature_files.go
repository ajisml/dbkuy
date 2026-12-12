package main

// feature_files.go — backend v0.2.0 sisi file: impor CSV, buka file
// SQL, ekspor teks (sql/svg/text), dan script tersimpan di
// <configDir>/scripts. Logika baca/impor dipisah dari dialog asli
// supaya bisa diuji tanpa GUI; dialog hanya memilih path.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// bacaFileCSV membaca seluruh file CSV dengan batas kontrak (20 MB,
// 100.000 baris termasuk header bila ada). BOM UTF-8 dibuang. Baris
// tak rata diterima apa adanya: ColumnCount = kolom terbanyak, sel
// yang hilang di baris pendek diperlakukan kosong saat impor.
func bacaFileCSV(path string) ([][]string, CSVPreview, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, CSVPreview{}, fmt.Errorf("file CSV tidak bisa dibaca: %w", err)
	}
	if info.IsDir() {
		return nil, CSVPreview{}, fmt.Errorf("%s adalah folder, bukan file CSV", path)
	}
	if info.Size() > maksByteCSV {
		return nil, CSVPreview{}, fmt.Errorf("file CSV %.1f MB, melebihi batas impor 20 MB", float64(info.Size())/(1<<20))
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, CSVPreview{}, fmt.Errorf("file CSV tidak bisa dibuka: %w", err)
	}
	defer f.Close()
	br := bufio.NewReader(f)
	if bom, _ := br.Peek(3); bytes.Equal(bom, []byte("\xef\xbb\xbf")) {
		_, _ = br.Discard(3)
	}
	r := csv.NewReader(br)
	r.FieldsPerRecord = -1 // baris tak rata ditangani sendiri, jelas
	baris := [][]string{}
	kolomMaks := 0
	for {
		sel, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, CSVPreview{}, fmt.Errorf("file CSV rusak: %w", err)
		}
		baris = append(baris, sel)
		if len(baris) > maksBarisCSV {
			return nil, CSVPreview{}, errors.New("file CSV lebih dari 100.000 baris, melebihi batas impor")
		}
		if len(sel) > kolomMaks {
			kolomMaks = len(sel)
		}
	}
	if len(baris) == 0 || kolomMaks == 0 {
		return nil, CSVPreview{}, errors.New("file CSV kosong")
	}
	pratinjau := baris
	if len(pratinjau) > 20 {
		pratinjau = pratinjau[:20]
	}
	return baris, CSVPreview{Path: path, FileName: filepath.Base(path),
		SizeBytes: info.Size(), TotalRows: len(baris),
		ColumnCount: kolomMaks, Rows: pratinjau}, nil
}

// ChooseCSVFile membuka dialog buka asli lalu mempratinjau file-nya.
// Path "" berarti dibatalkan pengguna.
func (a *App) ChooseCSVFile() (CSVPreview, error) {
	if a.ctx == nil {
		return CSVPreview{}, errors.New("jendela aplikasi belum siap")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Pilih file CSV",
		Filters: []runtime.FileFilter{
			{DisplayName: "CSV (*.csv;*.txt)", Pattern: "*.csv;*.txt"},
			{DisplayName: "Semua file (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return CSVPreview{}, err
	}
	if path == "" {
		return CSVPreview{Rows: [][]string{}}, nil
	}
	_, pratinjau, err := bacaFileCSV(path)
	return pratinjau, err
}

// ImportCSV memasukkan file CSV ke satu tabel dalam SATU transaksi:
// mapping divalidasi skema asli (kolom tujuan ganda ditolak), sel
// kosong/hilang = NULL, semua nilai parameter, error satu baris =
// rollback seluruhnya + error asli server. Read-only/view ditolak.
func (a *App) ImportCSV(req ImportCSVRequest) (int, error) {
	s, err := a.sesi(req.ConnID)
	if err != nil {
		return 0, err
	}
	if s.conn.ReadOnly {
		return 0, fmt.Errorf("koneksi %s read-only — impor CSV ditolak", s.conn.Name)
	}
	if strings.TrimSpace(req.Path) == "" {
		return 0, errors.New("file CSV belum dipilih")
	}
	skema, err := ambilSkema(s, req.Database)
	if err != nil {
		return 0, err
	}
	tabel, err := cariTabel(skema, req.Table)
	if err != nil {
		return 0, err
	}
	if tabel.Kind != "table" {
		return 0, fmt.Errorf("%s adalah view dan tidak bisa diimpori CSV", tabel.Name)
	}
	baris, pratinjau, err := bacaFileCSV(req.Path)
	if err != nil {
		return 0, err
	}
	if len(req.Mapping) != pratinjau.ColumnCount {
		return 0, fmt.Errorf("mapping %d kolom tidak sejajar file CSV yang punya %d kolom — pilih ulang file-nya",
			len(req.Mapping), pratinjau.ColumnCount)
	}
	type pasangan struct {
		indeksCSV int
		kolom     string
	}
	var pakai []pasangan
	terpakai := map[string]bool{}
	for i, nama := range req.Mapping {
		if strings.TrimSpace(nama) == "" {
			continue
		}
		kolom, ok := cariKolom(tabel, nama)
		if !ok {
			return 0, fmt.Errorf("kolom tujuan %q tidak ada di tabel %s", nama, tabel.Name)
		}
		if terpakai[kolom.Name] {
			return 0, fmt.Errorf("kolom tujuan %s dipilih dua kali di mapping", kolom.Name)
		}
		terpakai[kolom.Name] = true
		pakai = append(pakai, pasangan{i, kolom.Name})
	}
	if len(pakai) == 0 {
		return 0, errors.New("belum ada kolom CSV yang dipetakan ke kolom tabel")
	}
	mulai := 0
	if req.HasHeader {
		mulai = 1
	}
	if mulai >= len(baris) {
		return 0, nil // hanya header: tidak ada yang masuk, bukan error
	}
	kolom := make([]string, len(pakai))
	tanda := make([]string, len(pakai))
	for i, p := range pakai {
		kolom[i], tanda[i] = s.kutip(p.kolom), "?"
	}
	ctx, batal := context.WithTimeout(context.Background(), timeoutImporCSV)
	defer batal()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO "+s.namaPenuh(skema.Database, tabel.Name)+
		" ("+strings.Join(kolom, ", ")+") VALUES ("+strings.Join(tanda, ", ")+")")
	if err != nil {
		return 0, fmt.Errorf("gagal menyiapkan impor ke %s: %w", tabel.Name, err)
	}
	defer stmt.Close()
	masuk := 0
	for n := mulai; n < len(baris); n++ {
		args := make([]any, len(pakai))
		for i, p := range pakai {
			sel := ""
			if p.indeksCSV < len(baris[n]) {
				sel = baris[n][p.indeksCSV]
			}
			if sel != "" {
				args[i] = sel
			} // kosong/hilang tetap nil = NULL
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return 0, fmt.Errorf("impor CSV gagal di baris %d dan seluruhnya dibatalkan: %w", n+1, err)
		}
		masuk++
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("gagal commit impor CSV: %w", err)
	}
	return masuk, nil
}

// bacaFileSQL membaca file teks SQL dengan batas 5 MB (editor, bukan
// dump database raksasa). BOM UTF-8 dibuang.
func bacaFileSQL(path string) (SQLFile, error) {
	info, err := os.Stat(path)
	if err != nil {
		return SQLFile{}, fmt.Errorf("file tidak bisa dibaca: %w", err)
	}
	if info.IsDir() {
		return SQLFile{}, fmt.Errorf("%s adalah folder, bukan file", path)
	}
	if info.Size() > maksByteFileSQL {
		return SQLFile{}, fmt.Errorf("file %.1f MB, melebihi batas buka 5 MB", float64(info.Size())/(1<<20))
	}
	isi, err := os.ReadFile(path)
	if err != nil {
		return SQLFile{}, fmt.Errorf("file tidak bisa dibaca: %w", err)
	}
	return SQLFile{Path: path, Name: filepath.Base(path),
		Content: strings.TrimPrefix(string(isi), "\xef\xbb\xbf")}, nil
}

// OpenSQLFile membuka dialog buka asli; Path "" = dibatalkan.
func (a *App) OpenSQLFile() (SQLFile, error) {
	if a.ctx == nil {
		return SQLFile{}, errors.New("jendela aplikasi belum siap")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Buka file SQL",
		Filters: []runtime.FileFilter{
			{DisplayName: "SQL (*.sql;*.txt)", Pattern: "*.sql;*.txt"},
			{DisplayName: "Semua file (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil || path == "" {
		return SQLFile{}, err
	}
	return bacaFileSQL(path)
}

// ExportText menyimpan teks (SQL editor, SVG ERD, teks bebas) lewat
// dialog simpan asli; "" berarti dibatalkan.
func (a *App) ExportText(req ExportTextRequest) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	var ext, judul string
	paksa := true
	switch kind {
	case "sql":
		ext, judul = "sql", "Simpan SQL"
	case "svg":
		ext, judul = "svg", "Simpan SVG"
	case "text":
		ext, judul, paksa = "txt", "Simpan teks", false
	default:
		return "", fmt.Errorf("jenis ekspor teks %q tidak dikenal (sql, svg, atau text)", req.Kind)
	}
	return a.simpanLewatDialog(judul,
		namaFileSaran(req.SuggestedName, "dbkuy", ext, paksa),
		filterUntukFormat(kind), []byte(req.Content))
}

func (a *App) dirScripts() string { return filepath.Join(a.configDir, "scripts") }

// namaScriptSah menyaring nama script jadi satu nama file .sql di
// folder scripts. Path traversal DITOLAK (bukan diam-diam dipangkas):
// pemisah folder, drive/ADS Windows, dan .. tidak diterima. Karakter
// ilegal Windows dan nama cadangan Windows juga ditolak jelas.
func namaScriptSah(nama string) (string, error) {
	nama = strings.TrimSpace(nama)
	nama = strings.TrimRight(nama, ". ")
	if nama == "" || nama == "." || nama == ".." {
		return "", errors.New("nama script masih kosong")
	}
	if strings.ContainsAny(nama, `/\`) {
		return "", fmt.Errorf("nama script %q tidak boleh mengandung folder", nama)
	}
	if strings.ContainsAny(nama, `<>:"|?*`) {
		return "", fmt.Errorf("nama script %q mengandung karakter yang tidak boleh di nama file", nama)
	}
	for _, r := range nama {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("nama script mengandung karakter kontrol")
		}
	}
	if !strings.HasSuffix(strings.ToLower(nama), ".sql") {
		nama += ".sql"
	}
	dasar := strings.ToUpper(strings.TrimSuffix(nama, filepath.Ext(nama)))
	cadangan := map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true}
	for i := 1; i <= 9; i++ {
		cadangan[fmt.Sprintf("COM%d", i)] = true
		cadangan[fmt.Sprintf("LPT%d", i)] = true
	}
	if cadangan[dasar] || strings.TrimSuffix(nama, ".sql") == "" {
		return "", fmt.Errorf("nama script %q tidak bisa dipakai", nama)
	}
	if len([]rune(nama)) > 120 {
		return "", errors.New("nama script terlalu panjang (maks 120 karakter)")
	}
	return nama, nil
}

func (a *App) ListScripts() ([]ScriptInfo, error) {
	out := []ScriptInfo{}
	entri, err := os.ReadDir(a.dirScripts())
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gagal membaca folder script: %w", err)
	}
	for _, e := range entri {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".sql") {
			continue
		}
		diubah := ""
		if info, err := e.Info(); err == nil {
			diubah = info.ModTime().Format(time.RFC3339)
		}
		out = append(out, ScriptInfo{Name: e.Name(), Modified: diubah})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (a *App) ReadScript(name string) (SQLFile, error) {
	nama, err := namaScriptSah(name)
	if err != nil {
		return SQLFile{}, err
	}
	path := filepath.Join(a.dirScripts(), nama)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return SQLFile{}, fmt.Errorf("script %s tidak ditemukan", nama)
	}
	return bacaFileSQL(path)
}

// SaveScript menyimpan script ke <configDir>/scripts. Sudah ada dan
// overwrite=false => error berawalan "SUDAH_ADA:" supaya UI bisa
// menanyakan konfirmasi lalu mengulang dengan overwrite=true.
func (a *App) SaveScript(name, content string, overwrite bool) error {
	nama, err := namaScriptSah(name)
	if err != nil {
		return err
	}
	if len(content) > maksByteFileSQL {
		return errors.New("isi script melebihi batas 5 MB")
	}
	if err := os.MkdirAll(a.dirScripts(), 0o755); err != nil {
		return fmt.Errorf("gagal membuat folder script: %w", err)
	}
	path := filepath.Join(a.dirScripts(), nama)
	if info, err := os.Stat(path); err == nil {
		if info.IsDir() {
			return fmt.Errorf("%s adalah folder, bukan script", nama)
		}
		if !overwrite {
			return fmt.Errorf("SUDAH_ADA: script %s sudah ada", nama)
		}
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("gagal menyimpan script %s: %w", nama, err)
	}
	return nil
}

func (a *App) DeleteScript(name string) error {
	nama, err := namaScriptSah(name)
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(a.dirScripts(), nama))
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("script %s tidak ditemukan", nama)
	}
	if err != nil {
		return fmt.Errorf("gagal menghapus script %s: %w", nama, err)
	}
	return nil
}
