package main

// export.go — ekspor streaming SEMUA baris (v0.2.3).
//
// Tampilan hasil query tetap dibatasi 5.000 baris supaya aplikasi
// ringan, tapi ekspor tidak ikut terpotong:
//   - Ekspor tabel (csv/json/sql): backend membaca ulang tabel/view
//     dengan filter/sort aktif dan men-stream baris langsung ke file.
//     Tidak ada batas 50.000 lagi dan tidak ada file utuh di memori.
//   - Ekspor hasil query (csv/json): statement BACA dijalankan ulang
//     persis di koneksi ekspor khusus + database efektif yang sama,
//     lalu di-stream semua barisnya (LIMIT dari pengguna tetap
//     dihormati — "semua" berarti semua hasil query itu). Statement
//     yang tidak aman diulang (tulis/DDL/RETURNING, SELECT INTO,
//     FOR UPDATE, variabel sesi) TIDAK dieksekusi ulang: yang
//     diekspor hanya baris termuat, dengan peringatan jelas.
//   - Dialog simpan dibuka sebelum query ekspor panjang berjalan.
//     Data ditulis ke file sementara di folder tujuan lalu di-rename
//     saat sukses; gagal di tengah (disk penuh, server putus, timeout
//     30 menit) menghapus file sementara dan file tujuan lama utuh.
//   - Koneksi ekspor MySQL khusus: ReadTimeout mati supaya stream
//     panjang tidak dibunuh batas 90 detik koneksi biasa; yang
//     membatasi konteks ekspor 30 menit (dan timeout server sendiri).
//
// Batas jujur: ekspor query membaca data TERBARU saat ekspor (query
// dijalankan ulang), bukan potret saat hasil tampil. Tabel sementara,
// transaksi terbuka, dan variabel sesi dari batch lama tidak ikut ke
// koneksi ekspor — query yang bergantung padanya gagal dengan pesan
// jelas, bukan hasil diam-diam berbeda.

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// penulisEkspor menulis baris satu per satu ke file (csv/json/sql).
type penulisEkspor struct {
	format  string
	dialek  string
	columns []string
	types   []string
	w       io.Writer
	csv     *csv.Writer
	awalSQL string
	rows    int64
	blob    int
}

func buatPenulisEkspor(w io.Writer, format, dialek, tabel string, columns, types []string) (*penulisEkspor, error) {
	p := &penulisEkspor{format: format, dialek: dialek, columns: columns, types: types, w: w}
	switch format {
	case "csv":
		if _, err := io.WriteString(w, "\xef\xbb\xbf"); err != nil { // BOM: Excel membaca UTF-8 benar
			return nil, err
		}
		p.csv = csv.NewWriter(w)
		if err := p.csv.Write(columns); err != nil {
			return nil, err
		}
	case "json":
		if _, err := io.WriteString(w, "[\n"); err != nil {
			return nil, err
		}
	case "sql":
		awal, err := kepalaInsertSQL(dialek, tabel, columns)
		if err != nil {
			return nil, err
		}
		p.awalSQL = awal
	default:
		return nil, fmt.Errorf("format ekspor %q belum didukung (csv, json, atau sql)", format)
	}
	return p, nil
}

func (p *penulisEkspor) tulis(baris []*string) error {
	switch p.format {
	case "csv":
		sel := make([]string, len(p.columns))
		for i := range sel {
			if i < len(baris) && baris[i] != nil {
				sel[i] = *baris[i]
			}
		}
		if err := p.csv.Write(sel); err != nil {
			return err
		}
	case "json":
		var b strings.Builder
		if p.rows > 0 {
			b.WriteString(",\n")
		}
		b.WriteString("  {")
		for i, kolom := range p.columns {
			if i > 0 {
				b.WriteString(", ")
			}
			k, _ := json.Marshal(kolom)
			b.Write(k)
			b.WriteString(": ")
			if i < len(baris) && baris[i] != nil {
				v, _ := json.Marshal(*baris[i])
				b.Write(v)
			} else {
				b.WriteString("null")
			}
		}
		b.WriteString("}")
		if _, err := io.WriteString(p.w, b.String()); err != nil {
			return err
		}
	case "sql":
		teks, blob := barisInsertSQL(p.dialek, p.awalSQL, p.columns, p.types, baris)
		p.blob += blob
		if _, err := io.WriteString(p.w, teks); err != nil {
			return err
		}
	}
	p.rows++
	return nil
}

// selesai menutup formatnya. Peringatan BLOB ekspor SQL streaming ada
// di AKHIR file (jumlahnya baru ketahuan sesudah baris terakhir);
// pratinjau BuildInsertSQL tetap menaruhnya di kepala.
func (p *penulisEkspor) selesai() error {
	switch p.format {
	case "csv":
		p.csv.Flush()
		return p.csv.Error()
	case "json":
		penutup := "]\n"
		if p.rows > 0 {
			penutup = "\n]\n"
		}
		_, err := io.WriteString(p.w, penutup)
		return err
	case "sql":
		if p.blob > 0 {
			_, err := fmt.Fprintf(p.w, peringatanBlobSQL, p.blob)
			return err
		}
	}
	return nil
}

// streamBaris menyalin rows ke penulis satu baris demi satu baris;
// memori tetap sebatas satu baris berapa pun totalnya.
func streamBaris(rows *sql.Rows, p *penulisEkspor, lapor func(int64)) error {
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	mentah := make([]any, len(cols))
	tunjuk := make([]any, len(cols))
	for i := range mentah {
		tunjuk[i] = &mentah[i]
	}
	for rows.Next() {
		if err := rows.Scan(tunjuk...); err != nil {
			return err
		}
		baris := make([]*string, len(cols))
		for i, v := range mentah {
			baris[i] = nilaiSel(v)
		}
		if err := p.tulis(baris); err != nil {
			return err
		}
		if lapor != nil && p.rows%5000 == 0 {
			lapor(p.rows)
		}
	}
	return rows.Err()
}

func (a *App) laporProgressEkspor(rows int64) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "dbkuy:export-progress", map[string]any{"rows": rows})
	}
}

// tulisFileAtomik: tulis ke file sementara di folder tujuan, rename
// sesudah sukses penuh. Gagal = file sementara dihapus, file tujuan
// lama (kalau ada) tidak disentuh.
func tulisFileAtomik(path string, tulis func(w io.Writer) (int64, string, error)) (ExportResult, error) {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return ExportResult{}, fmt.Errorf("%s adalah folder, bukan file tujuan", path)
	}
	// Symlink tujuan diikuti seperti penulisan biasa: yang diganti
	// file aslinya, bukan tautannya.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".dbkuy-*.tmp")
	if err != nil {
		return ExportResult{}, fmt.Errorf("gagal membuat file sementara di %s: %w", dir, err)
	}
	tmpPath := tmp.Name()
	_ = tmp.Chmod(0o644)
	bw := bufio.NewWriterSize(tmp, 64<<10)
	rows, warning, err := tulis(bw)
	if err == nil {
		err = bw.Flush()
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmpPath)
		return ExportResult{}, err
	}
	if err := gantiFile(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return ExportResult{}, fmt.Errorf("gagal menaruh hasil ekspor ke %s: %w", path, err)
	}
	return ExportResult{Path: path, Rows: rows, Warning: warning}, nil
}

// gantiFile memindahkan tmp ke tujuan, menimpa file lama bila ada.
// os.Rename di Windows tidak bisa menimpa, jadi file lama diparkir
// dulu dan dikembalikan bila pemindahan gagal.
func gantiFile(tmpPath, path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return os.Rename(tmpPath, path)
	}
	cadangan, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".dbkuy-lama-*.tmp")
	if err != nil {
		return err
	}
	cadanganPath := cadangan.Name()
	_ = cadangan.Close()
	_ = os.Remove(cadanganPath)
	if err := os.Rename(path, cadanganPath); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Rename(cadanganPath, path) // kembalikan file lama
		return err
	}
	return os.Remove(cadanganPath)
}

// koneksiEkspor membuka koneksi khusus ekspor untuk sesi ini.
func (a *App) koneksiEkspor(s *session) (*sql.DB, error) {
	a.mu.Lock()
	password, _ := a.passwordUntuk(s.conn.ID)
	a.mu.Unlock()
	db, err := bukaDBMode(s.conn, password, true)
	if err != nil {
		return nil, err
	}
	return db, nil
}

// streamQueryKeFile menjalankan satu query baca di koneksi ekspor dan
// men-stream semua barisnya ke path (atomik). columns/types kosong =
// ambil dari hasil query.
func (a *App) streamQueryKeFile(s *session, database, query string, args []any,
	format, tabel string, columns, types []string, path string) (ExportResult, error) {
	db, err := a.koneksiEkspor(s)
	if err != nil {
		return ExportResult{}, err
	}
	defer db.Close()
	ctx, batal := context.WithTimeout(context.Background(), timeoutEkspor)
	defer batal()
	conn, err := db.Conn(ctx)
	if err != nil {
		return ExportResult{}, fmt.Errorf("gagal membuka koneksi ekspor: %w", err)
	}
	defer conn.Close()
	if s.conn.Type == "mysql" && database != "" {
		if _, err := conn.ExecContext(ctx, "USE "+kutipMySQL(database)); err != nil {
			return ExportResult{}, fmt.Errorf("gagal memakai database %s untuk ekspor: %w", database, err)
		}
	}
	return tulisFileAtomik(path, func(w io.Writer) (int64, string, error) {
		rows, err := conn.QueryContext(ctx, query, args...)
		if err != nil {
			return 0, "", err
		}
		defer rows.Close()
		kolom, tipe := columns, types
		if len(kolom) == 0 {
			if ct, err := rows.ColumnTypes(); err == nil {
				for _, t := range ct {
					kolom = append(kolom, t.Name())
					tipe = append(tipe, t.DatabaseTypeName())
				}
			} else if cols, err := rows.Columns(); err == nil {
				kolom = cols
			}
		}
		p, err := buatPenulisEkspor(w, format, s.conn.Type, tabel, kolom, tipe)
		if err != nil {
			return 0, "", err
		}
		if err := streamBaris(rows, p, a.laporProgressEkspor); err != nil {
			return 0, "", err
		}
		if err := p.selesai(); err != nil {
			return 0, "", err
		}
		return p.rows, "", nil
	})
}

// tulisBarisTermuat men-stream baris yang sudah ada di memori ke file
// (ekspor data terpilih / cadangan statement tulis). File-nya sendiri
// tidak pernah dibangun utuh di memori.
func (a *App) tulisBarisTermuat(req ExportRequest, path string) (ExportResult, error) {
	format := strings.ToLower(strings.TrimSpace(req.Format))
	dialek, err := a.dialekUntuk(req.ConnID)
	if err != nil {
		return ExportResult{}, err
	}
	return tulisFileAtomik(path, func(w io.Writer) (int64, string, error) {
		p, err := buatPenulisEkspor(w, format, dialek, req.Table, req.Columns, req.ColumnTypes)
		if err != nil {
			return 0, "", err
		}
		for _, baris := range req.Rows {
			if err := p.tulis(baris); err != nil {
				return 0, "", err
			}
			if p.rows%5000 == 0 {
				a.laporProgressEkspor(p.rows)
			}
		}
		if err := p.selesai(); err != nil {
			return 0, "", err
		}
		return p.rows, "", nil
	})
}

func (a *App) kunciEkspor() (func(), error) {
	if !a.eksporMu.TryLock() {
		return nil, errors.New("ekspor lain masih berjalan — tunggu sampai selesai dulu")
	}
	return a.eksporMu.Unlock, nil
}

// ExportData mengekspor baris termuat (terpilih/pratinjau) lewat dialog
// simpan asli. Path "" di hasil = dibatalkan pengguna.
func (a *App) ExportData(req ExportRequest) (ExportResult, error) {
	if a.ctx == nil {
		return ExportResult{}, errors.New("jendela aplikasi belum siap")
	}
	lepas, err := a.kunciEkspor()
	if err != nil {
		return ExportResult{}, err
	}
	defer lepas()
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "csv" && format != "json" && format != "sql" {
		return ExportResult{}, fmt.Errorf("format ekspor %q belum didukung (csv, json, atau sql)", req.Format)
	}
	if format == "sql" { // validasi sebelum dialog, bukan sesudahnya
		dialek, err := a.dialekUntuk(req.ConnID)
		if err != nil {
			return ExportResult{}, err
		}
		if _, err := kepalaInsertSQL(dialek, req.Table, req.Columns); err != nil {
			return ExportResult{}, err
		}
	}
	path, err := a.pilihPathSimpan("Ekspor data",
		namaFileSaran(req.SuggestedName, "dbkuy-ekspor", format, true),
		filterUntukFormat(format))
	if err != nil || path == "" {
		return ExportResult{}, err
	}
	return a.tulisBarisTermuat(req, path)
}

// --- ekspor tabel: semua baris cocok filter/sort, streaming ---

type rencanaEksporTabel struct {
	s        *session
	format   string
	tabel    string
	database string
	query    string
	args     []any
	columns  []string
	types    []string
}

func (a *App) siapkanEksporTabel(req ExportTableRequest) (*rencanaEksporTabel, error) {
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "csv" && format != "json" && format != "sql" {
		return nil, fmt.Errorf("format ekspor %q belum didukung (csv, json, atau sql)", req.Format)
	}
	s, err := a.sesi(req.ConnID)
	if err != nil {
		return nil, err
	}
	skema, err := ambilSkema(s, req.Database)
	if err != nil {
		return nil, err
	}
	tabel, err := cariTabel(skema, req.Table)
	if err != nil {
		return nil, err
	}
	if len(tabel.Columns) == 0 {
		return nil, fmt.Errorf("tabel %s tidak punya kolom yang terbaca", tabel.Name)
	}
	where, args, err := buatWhere(s, tabel, req.Filters)
	if err != nil {
		return nil, err
	}
	urut, err := urutanSQL(s, tabel, req.SortColumn, req.SortDir)
	if err != nil {
		return nil, err
	}
	columns := make([]string, len(tabel.Columns))
	types := make([]string, len(tabel.Columns))
	terkutip := make([]string, len(tabel.Columns))
	for i, c := range tabel.Columns {
		columns[i], types[i], terkutip[i] = c.Name, c.Type, s.kutip(c.Name)
	}
	if format == "sql" {
		if _, err := kepalaInsertSQL(s.conn.Type, tabel.Name, columns); err != nil {
			return nil, err
		}
	}
	return &rencanaEksporTabel{
		s: s, format: format, tabel: tabel.Name, database: skema.Database,
		query: "SELECT " + strings.Join(terkutip, ", ") + " FROM " +
			s.namaPenuh(skema.Database, tabel.Name) + where + urut,
		args: args, columns: columns, types: types,
	}, nil
}

func (a *App) eksporTabelKeFile(req ExportTableRequest, path string) (ExportResult, error) {
	r, err := a.siapkanEksporTabel(req)
	if err != nil {
		return ExportResult{}, err
	}
	hasil, err := a.streamQueryKeFile(r.s, r.database, r.query, r.args,
		r.format, r.tabel, r.columns, r.types, path)
	if err != nil {
		return ExportResult{}, fmt.Errorf("ekspor tabel %s gagal dan file tujuan tidak diubah: %w", r.tabel, err)
	}
	return hasil, nil
}

// ExportTable: validasi dulu, dialog simpan, baru stream semua baris.
func (a *App) ExportTable(req ExportTableRequest) (ExportResult, error) {
	if a.ctx == nil {
		return ExportResult{}, errors.New("jendela aplikasi belum siap")
	}
	lepas, err := a.kunciEkspor()
	if err != nil {
		return ExportResult{}, err
	}
	defer lepas()
	r, err := a.siapkanEksporTabel(req)
	if err != nil {
		return ExportResult{}, err
	}
	path, err := a.pilihPathSimpan("Ekspor tabel "+r.tabel,
		namaFileSaran(r.tabel, "dbkuy-ekspor", r.format, true),
		filterUntukFormat(r.format))
	if err != nil || path == "" {
		return ExportResult{}, err
	}
	hasil, err := a.streamQueryKeFile(r.s, r.database, r.query, r.args,
		r.format, r.tabel, r.columns, r.types, path)
	if err != nil {
		return ExportResult{}, fmt.Errorf("ekspor tabel %s gagal dan file tujuan tidak diubah: %w", r.tabel, err)
	}
	return hasil, nil
}

// --- ekspor hasil query: jalankan ulang statement baca, stream semua ---

type rencanaEksporQuery struct {
	req      ExportQueryRequest
	format   string
	aman     bool
	s        *session
	database string
	stmt     parsedStatement
}

func (a *App) siapkanEksporQuery(req ExportQueryRequest) (*rencanaEksporQuery, error) {
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format == "sql" {
		return nil, errors.New("ekspor semua baris hasil query tersedia sebagai CSV/JSON; " +
			"SQL INSERT dari baris yang termuat ada di tombol SQL")
	}
	if format != "csv" && format != "json" {
		return nil, fmt.Errorf("format ekspor %q belum didukung (csv atau json)", req.Format)
	}
	dialek, err := a.dialekUntuk(req.ConnID)
	if err != nil {
		return nil, err
	}
	stmts := splitStatements(req.Statement, dialek)
	if len(stmts) != 1 {
		return nil, errors.New("ekspor hasil query butuh tepat satu statement")
	}
	r := &rencanaEksporQuery{req: req, format: format, stmt: stmts[0],
		aman: statementEksporUlangAman(stmts[0])}
	if !r.aman {
		if len(req.Columns) == 0 {
			return nil, errors.New("tidak ada kolom hasil query untuk diekspor")
		}
		return r, nil
	}
	s, err := a.sesi(req.ConnID)
	if err != nil {
		return nil, fmt.Errorf("hubungkan lagi koneksinya untuk mengekspor semua baris hasil query (%w)", err)
	}
	r.s = s
	if s.conn.Type == "mysql" && req.Database != "" {
		sah, err := databaseSah(s, req.Database)
		if err != nil {
			return nil, err
		}
		r.database = sah
	}
	return r, nil
}

func (a *App) jalankanEksporQuery(r *rencanaEksporQuery, path string) (ExportResult, error) {
	if !r.aman {
		hasil, err := a.tulisBarisTermuat(ExportRequest{
			Format: r.format, Columns: r.req.Columns, Rows: r.req.Rows,
			ConnID: r.req.ConnID,
		}, path)
		if err != nil {
			return ExportResult{}, err
		}
		hasil.Warning = fmt.Sprintf("Statement ini tidak dijalankan ulang demi keamanan "+
			"(bisa mengubah data), jadi yang diekspor hanya %d baris yang termuat di layar.",
			len(r.req.Rows))
		return hasil, nil
	}
	hasil, err := a.streamQueryKeFile(r.s, r.database, r.stmt.text, nil,
		r.format, "", nil, nil, path)
	if err != nil {
		return ExportResult{}, fmt.Errorf("ekspor hasil query gagal dan file tujuan tidak diubah: %w "+
			"(query dijalankan ulang saat ekspor; tabel sementara, transaksi terbuka, dan "+
			"variabel sesi dari batch lama tidak ikut)", err)
	}
	return hasil, nil
}

func (a *App) eksporQueryKeFile(req ExportQueryRequest, path string) (ExportResult, error) {
	r, err := a.siapkanEksporQuery(req)
	if err != nil {
		return ExportResult{}, err
	}
	return a.jalankanEksporQuery(r, path)
}

// ExportQuery: validasi + klasifikasi dulu, dialog simpan, baru
// jalankan ulang statement baca dan stream semua barisnya.
func (a *App) ExportQuery(req ExportQueryRequest) (ExportResult, error) {
	if a.ctx == nil {
		return ExportResult{}, errors.New("jendela aplikasi belum siap")
	}
	lepas, err := a.kunciEkspor()
	if err != nil {
		return ExportResult{}, err
	}
	defer lepas()
	r, err := a.siapkanEksporQuery(req)
	if err != nil {
		return ExportResult{}, err
	}
	path, err := a.pilihPathSimpan("Ekspor hasil query",
		namaFileSaran(req.SuggestedName, "hasil-query", r.format, true),
		filterUntukFormat(r.format))
	if err != nil || path == "" {
		return ExportResult{}, err
	}
	return a.jalankanEksporQuery(r, path)
}
