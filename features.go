package main

// features.go — backend v0.2.0 sisi database: filter data tabel,
// ekspor SQL/tabel penuh, statistik kolom, ERD, pencarian lintas tabel,
// dan objek skema (trigger/procedure/function, read-only).
//
// Keamanan sama seperti db.go: nama tabel/kolom/objek dari UI selalu
// divalidasi terhadap skema asli lalu dikutip; nilai selalu parameter.
// Satu-satunya tempat nilai ditulis sebagai literal adalah file ekspor
// SQL (memang itu isinya), dengan escaping per dialek di bawah.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maksBarisEkspor   = 50000
	maksTabelCari     = 200
	timeoutCari       = 60 * time.Second
	maksContohCari    = 3
	maksRuneContoh    = 500
	maksByteCSV       = 20 << 20 // 20 MB
	maksBarisCSV      = 100000
	maksByteFileSQL   = 5 << 20 // buka .sql / script tersimpan
	timeoutImporCSV   = 10 * time.Minute
	timeoutEkspor     = 60 * time.Second
	peringatanBlobSQL = "-- PERINGATAN: %d nilai BLOB tidak bisa dipulihkan dari tampilan DBKuy dan ditulis sebagai NULL.\n"
)

// cariKolom memvalidasi kolom terhadap skema tabel (persis, lalu tak
// peka huruf) dan mengembalikan ColumnInfo kanoniknya.
func cariKolom(tabel TableInfo, nama string) (ColumnInfo, bool) {
	for _, c := range tabel.Columns {
		if c.Name == nama {
			return c, true
		}
	}
	for _, c := range tabel.Columns {
		if strings.EqualFold(c.Name, nama) {
			return c, true
		}
	}
	return ColumnInfo{}, false
}

// escapeLike menetralkan % _ \ supaya kata kunci dicari apa adanya.
// Klausa ESCAPE-nya beda tulisan per dialek: di MySQL literal string
// '\\' adalah SATU backslash, di SQLite '\' sudah satu backslash
// (SQLite tidak mengenal escape backslash). Keduanya mengasumsikan
// sql_mode MySQL bawaan (tanpa NO_BACKSLASH_ESCAPES).
func escapeLike(v string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v)
}

func klausaEscapeLike(dialek string) string {
	if dialek == "mysql" {
		return ` ESCAPE '\\'`
	}
	return ` ESCAPE '\'`
}

var operatorFilter = map[string]string{
	"eq": "=", "ne": "<>", "lt": "<", "gt": ">", "lte": "<=", "gte": ">=",
}

// buatWhere menyusun klausa WHERE dari filter UI. Kolom wajib ada di
// skema asli, operator wajib dari daftar kontrak, nilai SELALU
// parameter. Banyak filter digabung AND. Tanpa filter: ("", nil, nil).
func buatWhere(s *session, tabel TableInfo, filters []TableFilter) (string, []any, error) {
	syarat := []string{}
	args := []any{}
	for _, f := range filters {
		kolom, ok := cariKolom(tabel, f.Column)
		if !ok {
			return "", nil, fmt.Errorf("kolom filter %q tidak ada di tabel %s", f.Column, tabel.Name)
		}
		op := strings.ToLower(strings.TrimSpace(f.Operator))
		nama := s.kutip(kolom.Name)
		switch {
		case operatorFilter[op] != "":
			syarat = append(syarat, nama+" "+operatorFilter[op]+" ?")
			args = append(args, f.Value)
		case op == "contains":
			syarat = append(syarat, nama+" LIKE ?"+klausaEscapeLike(s.conn.Type))
			args = append(args, "%"+escapeLike(f.Value)+"%")
		case op == "isnull":
			syarat = append(syarat, nama+" IS NULL")
		case op == "notnull":
			syarat = append(syarat, nama+" IS NOT NULL")
		default:
			return "", nil, fmt.Errorf("operator filter %q tidak dikenal (eq/ne/lt/gt/lte/gte/contains/isnull/notnull)", f.Operator)
		}
	}
	if len(syarat) == 0 {
		return "", nil, nil
	}
	return " WHERE " + strings.Join(syarat, " AND "), args, nil
}

// urutanSQL menyusun ORDER BY tervalidasi ("" bila tak ada sort).
func urutanSQL(s *session, tabel TableInfo, sortColumn, sortDir string) (string, error) {
	if sortColumn == "" {
		return "", nil
	}
	kolom, ok := cariKolom(tabel, sortColumn)
	if !ok {
		return "", fmt.Errorf("kolom urut %q tidak ada di tabel %s", sortColumn, tabel.Name)
	}
	arah := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		arah = "DESC"
	}
	return " ORDER BY " + s.kutip(kolom.Name) + " " + arah, nil
}

// kataTipe memecah tipe kolom jadi kata-kata huruf besar tanpa isi
// kurung: "decimal(12,2)" -> [DECIMAL], "int unsigned" -> [INT UNSIGNED],
// "enum('a','b')" -> [ENUM], "UNSIGNED BIG INT" -> [UNSIGNED BIG INT].
// Pencocokan per kata (bukan substring) supaya POINT tidak terbaca INT
// dan VARBINARY tidak terbaca CHAR.
func kataTipe(tipe string) []string {
	var bersih strings.Builder
	dalam := 0
	for _, r := range strings.ToUpper(tipe) {
		switch {
		case r == '(':
			dalam++
		case r == ')':
			if dalam > 0 {
				dalam--
			}
		case dalam == 0:
			bersih.WriteRune(r)
		}
	}
	return strings.FieldsFunc(bersih.String(), func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	})
}

func tipePunyaKata(tipe string, kata map[string]bool) bool {
	for _, k := range kataTipe(tipe) {
		if kata[k] {
			return true
		}
	}
	return false
}

var kataNumerik = map[string]bool{
	"INT": true, "INTEGER": true, "INT24": true, "TINYINT": true,
	"SMALLINT": true, "MEDIUMINT": true, "BIGINT": true, "SERIAL": true,
	"DECIMAL": true, "DEC": true, "NUMERIC": true, "FIXED": true,
	"FLOAT": true, "REAL": true, "DOUBLE": true, "BOOL": true,
	"BOOLEAN": true, "YEAR": true,
}

// tipeNumerik dari tipe kolom skema (MySQL int/decimal/float/dll,
// SQLite INTEGER/REAL/NUMERIC/DECIMAL/dll). Tipe kosong BUKAN numerik.
func tipeNumerik(tipe string) bool {
	return strings.TrimSpace(tipe) != "" && tipePunyaKata(tipe, kataNumerik)
}

var kataTeks = map[string]bool{
	"TEXT": true, "TINYTEXT": true, "MEDIUMTEXT": true, "LONGTEXT": true,
	"CHAR": true, "VARCHAR": true, "NCHAR": true, "NVARCHAR": true,
	"CHARACTER": true, "CLOB": true, "ENUM": true, "SET": true,
	"JSON": true, "UUID": true,
}

// kolomTeks untuk SearchData. Keputusan tipe kosong: di SQLite IKUT
// dicari — kolom tanpa tipe deklarasi dan kolom ekspresi view sering
// berisi teks, dan LIKE-nya tetap parameter ber-escape sehingga aman;
// nilai biner yang kebetulan cocok tampil sebagai placeholder BLOB.
// Di MySQL tipe kosong tidak terjadi dari information_schema, jadi
// tidak dicari. Biner (BLOB/VARBINARY/dll) dan tanggal tidak dicari.
func kolomTeks(dialek, tipe string) bool {
	if strings.TrimSpace(tipe) == "" {
		return dialek == "sqlite"
	}
	return tipePunyaKata(tipe, kataTeks)
}

// dialekUntuk menentukan dialek dari connId: sesi terhubung dulu, lalu
// daftar koneksi tersimpan (pratinjau SQL tidak wajib sedang terhubung).
// Kosong = sqlite/standar sesuai kontrak.
func (a *App) dialekUntuk(connID string) (string, error) {
	if strings.TrimSpace(connID) == "" {
		return "sqlite", nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if s, ok := a.sessions[connID]; ok {
		return s.conn.Type, nil
	}
	if c, ok := a.cariKoneksi(connID); ok {
		return c.Type, nil
	}
	return "", errors.New("koneksi tidak ditemukan")
}

func kutipDialek(dialek, nama string) string {
	if dialek == "mysql" {
		return kutipMySQL(nama)
	}
	return kutipSQLite(nama)
}

// literalSQLite: kutip tunggal digandakan; karakter kontrol (termasuk
// newline, tab, NUL) ditulis char(n) yang disambung || supaya tiap
// INSERT satu baris dan NUL tidak memotong string. Backslash di SQLite
// bukan escape, jadi apa adanya.
func literalSQLite(v string) string {
	bagian := []string{}
	var buf strings.Builder
	siram := func() {
		if buf.Len() > 0 {
			bagian = append(bagian, "'"+strings.ReplaceAll(buf.String(), "'", "''")+"'")
			buf.Reset()
		}
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			siram()
			bagian = append(bagian, fmt.Sprintf("char(%d)", r))
		} else {
			buf.WriteRune(r)
		}
	}
	siram()
	if len(bagian) == 0 {
		return "''"
	}
	return strings.Join(bagian, " || ")
}

// literalMySQL: kutip tunggal digandakan, backslash diescape, kontrol
// umum jadi escape MySQL (\0 \b \t \n \r \Z), kontrol langka lain jadi
// CHAR(n USING utf8mb4) lewat CONCAT. Mengasumsikan sql_mode bawaan
// (tanpa NO_BACKSLASH_ESCAPES) — sama seperti mysqldump bawaan.
func literalMySQL(v string) string {
	escape := map[rune]string{
		0: `\0`, '\b': `\b`, '\t': `\t`, '\n': `\n`, '\r': `\r`,
		0x1a: `\Z`, '\\': `\\`, '\'': `''`,
	}
	bagian := []string{}
	var buf strings.Builder
	siram := func() {
		if buf.Len() > 0 {
			bagian = append(bagian, "'"+buf.String()+"'")
			buf.Reset()
		}
	}
	for _, r := range v {
		if e, ok := escape[r]; ok {
			buf.WriteString(e)
		} else if r < 0x20 || r == 0x7f {
			siram()
			bagian = append(bagian, fmt.Sprintf("CHAR(%d USING utf8mb4)", r))
		} else {
			buf.WriteRune(r)
		}
	}
	siram()
	if len(bagian) == 0 {
		return "''"
	}
	if len(bagian) == 1 {
		return bagian[0]
	}
	return "CONCAT(" + strings.Join(bagian, ", ") + ")"
}

func literalSQL(dialek, v string) string {
	if dialek == "mysql" {
		return literalMySQL(v)
	}
	return literalSQLite(v)
}

var (
	// Angka sah: desimal/eksponen biasa. NaN/Inf/hex/koma TIDAK, jadi
	// ditulis string dan biar server yang menilai saat diimpor ulang.
	reAngkaSQL = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)
	reBlobSQL  = regexp.MustCompile(`^<BLOB \d+ byte>$`)
)

// BuildInsertSQL menyusun INSERT per baris untuk pratinjau/salin/ekspor.
// Angka hanya ditulis telanjang bila tipe kolom numerik DAN nilainya
// benar-benar angka sah; selain itu string ter-escape (teks, tanggal,
// angka di kolom teks). NULL = NULL. Placeholder "<BLOB n byte>" tidak
// bisa dipulihkan: NULL + peringatan di kepala. Identifier (termasuk
// nama tabel tujuan dari UI) selalu dikutip per dialek.
func (a *App) BuildInsertSQL(req ExportRequest) (string, error) {
	dialek, err := a.dialekUntuk(req.ConnID)
	if err != nil {
		return "", err
	}
	tabel := strings.TrimSpace(req.Table)
	if tabel == "" {
		return "", errors.New("nama tabel tujuan ekspor SQL belum diisi")
	}
	if len(req.Columns) == 0 {
		return "", errors.New("tidak ada kolom untuk ekspor SQL")
	}
	terlihat := map[string]bool{}
	kolom := make([]string, len(req.Columns))
	for i, c := range req.Columns {
		if c == "" {
			return "", errors.New("nama kolom ekspor SQL ada yang kosong")
		}
		if terlihat[strings.ToLower(c)] {
			return "", fmt.Errorf("kolom %q muncul dua kali di ekspor SQL", c)
		}
		terlihat[strings.ToLower(c)] = true
		kolom[i] = kutipDialek(dialek, c)
	}
	awal := "INSERT INTO " + kutipDialek(dialek, tabel) +
		" (" + strings.Join(kolom, ", ") + ") VALUES ("
	var badan strings.Builder
	blob := 0
	for _, baris := range req.Rows {
		nilai := make([]string, len(req.Columns))
		for i := range req.Columns {
			var sel *string
			if i < len(baris) {
				sel = baris[i]
			}
			tipe := ""
			if i < len(req.ColumnTypes) {
				tipe = req.ColumnTypes[i]
			}
			switch {
			case sel == nil:
				nilai[i] = "NULL"
			case reBlobSQL.MatchString(*sel):
				blob++
				nilai[i] = "NULL"
			case tipeNumerik(tipe) && reAngkaSQL.MatchString(strings.TrimSpace(*sel)):
				nilai[i] = strings.TrimSpace(*sel)
			default:
				nilai[i] = literalSQL(dialek, *sel)
			}
		}
		badan.WriteString(awal + strings.Join(nilai, ", ") + ");\n")
	}
	if blob > 0 {
		return fmt.Sprintf(peringatanBlobSQL, blob) + badan.String(), nil
	}
	return badan.String(), nil
}

// bacaEksporTabel membaca ulang tabel/view dari DB dengan filter/sort
// aktif (bukan halaman di layar). Dipisah dari dialog supaya bisa diuji
// tanpa GUI. Lebih dari 50.000 baris = error, bukan potong diam-diam.
func (a *App) bacaEksporTabel(req ExportTableRequest) (ExportRequest, error) {
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "csv" && format != "json" && format != "sql" {
		return ExportRequest{}, fmt.Errorf("format ekspor %q belum didukung (csv, json, atau sql)", req.Format)
	}
	s, err := a.sesi(req.ConnID)
	if err != nil {
		return ExportRequest{}, err
	}
	skema, err := ambilSkema(s, req.Database)
	if err != nil {
		return ExportRequest{}, err
	}
	tabel, err := cariTabel(skema, req.Table)
	if err != nil {
		return ExportRequest{}, err
	}
	if len(tabel.Columns) == 0 {
		return ExportRequest{}, fmt.Errorf("tabel %s tidak punya kolom yang terbaca", tabel.Name)
	}
	where, args, err := buatWhere(s, tabel, req.Filters)
	if err != nil {
		return ExportRequest{}, err
	}
	urut, err := urutanSQL(s, tabel, req.SortColumn, req.SortDir)
	if err != nil {
		return ExportRequest{}, err
	}
	ctx, batal := context.WithTimeout(context.Background(), timeoutEkspor)
	defer batal()
	penuh := s.namaPenuh(skema.Database, tabel.Name)
	terlaluBanyak := func(n int64) error {
		return fmt.Errorf("tabel %s punya %d baris yang cocok, melebihi batas ekspor 50.000 baris — persempit filter dulu", tabel.Name, n)
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+penuh+where, args...).Scan(&total); err != nil {
		return ExportRequest{}, fmt.Errorf("gagal menghitung baris %s: %w", tabel.Name, err)
	}
	if total > maksBarisEkspor {
		return ExportRequest{}, terlaluBanyak(total)
	}
	namaKolom := make([]string, len(tabel.Columns))
	tipeKolom := make([]string, len(tabel.Columns))
	terkutip := make([]string, len(tabel.Columns))
	for i, c := range tabel.Columns {
		namaKolom[i], tipeKolom[i], terkutip[i] = c.Name, c.Type, s.kutip(c.Name)
	}
	// LIMIT maks+1: data yang tumbuh sesudah COUNT tetap ketahuan,
	// tidak terpotong diam-diam di 50.000.
	rows, err := s.db.QueryContext(ctx, "SELECT "+strings.Join(terkutip, ", ")+
		" FROM "+penuh+where+urut+" LIMIT ?", append(args, maksBarisEkspor+1)...)
	if err != nil {
		return ExportRequest{}, fmt.Errorf("gagal membaca data %s: %w", tabel.Name, err)
	}
	data, _, err := bacaBaris(rows, maksBarisEkspor+1)
	rows.Close()
	if err != nil {
		return ExportRequest{}, err
	}
	if len(data) > maksBarisEkspor {
		return ExportRequest{}, terlaluBanyak(int64(len(data)))
	}
	return ExportRequest{Format: format, SuggestedName: tabel.Name,
		Columns: namaKolom, Rows: data, ConnID: req.ConnID,
		Table: tabel.Name, ColumnTypes: tipeKolom}, nil
}

// ExportTable mengekspor tabel penuh (dengan filter) lewat dialog
// simpan asli; "" berarti dibatalkan pengguna.
func (a *App) ExportTable(req ExportTableRequest) (string, error) {
	if a.ctx == nil {
		return "", errors.New("jendela aplikasi belum siap")
	}
	ekspor, err := a.bacaEksporTabel(req)
	if err != nil {
		return "", err
	}
	isi, err := a.isiEkspor(ekspor)
	if err != nil {
		return "", err
	}
	return a.simpanLewatDialog("Ekspor tabel "+ekspor.Table,
		namaFileSaran(ekspor.SuggestedName, "dbkuy-ekspor", ekspor.Format, true),
		filterUntukFormat(ekspor.Format), isi)
}

// GetColumnStats menghitung statistik satu kolom di server dengan
// filter aktif yang sama seperti grid.
func (a *App) GetColumnStats(req ColumnStatsRequest) (ColumnStats, error) {
	s, err := a.sesi(req.ConnID)
	if err != nil {
		return ColumnStats{}, err
	}
	skema, err := ambilSkema(s, req.Database)
	if err != nil {
		return ColumnStats{}, err
	}
	tabel, err := cariTabel(skema, req.Table)
	if err != nil {
		return ColumnStats{}, err
	}
	kolom, ok := cariKolom(tabel, req.Column)
	if !ok {
		return ColumnStats{}, fmt.Errorf("kolom %q tidak ada di tabel %s", req.Column, tabel.Name)
	}
	where, args, err := buatWhere(s, tabel, req.Filters)
	if err != nil {
		return ColumnStats{}, err
	}
	numerik := tipeNumerik(kolom.Type)
	k := s.kutip(kolom.Name)
	agregat := ", NULL, NULL"
	if numerik {
		agregat = ", AVG(" + k + "), SUM(" + k + ")"
	}
	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	var total, terisi, unik int64
	var mn, mx, avg, sum any
	q := "SELECT COUNT(*), COUNT(" + k + "), COUNT(DISTINCT " + k + "), MIN(" + k +
		"), MAX(" + k + ")" + agregat + " FROM " + s.namaPenuh(skema.Database, tabel.Name) + where
	if err := s.db.QueryRowContext(ctx, q, args...).Scan(&total, &terisi, &unik, &mn, &mx, &avg, &sum); err != nil {
		return ColumnStats{}, fmt.Errorf("gagal menghitung statistik %s.%s: %w", tabel.Name, kolom.Name, err)
	}
	return ColumnStats{Column: kolom.Name, Type: kolom.Type, Numeric: numerik,
		Total: total, Empty: total - terisi, Unique: unik,
		Min: nilaiSel(mn), Max: nilaiSel(mx), Avg: nilaiSel(avg), Sum: nilaiSel(sum)}, nil
}

// fkSQLite membaca PRAGMA foreign_key_list satu tabel. RefColumn bisa
// "" bila FK menunjuk primary key tanpa menyebut kolomnya.
func fkSQLite(ctx context.Context, s *session, tabel string) ([]ForeignKey, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, "table", "from", "to" FROM pragma_foreign_key_list(?)
		ORDER BY id, seq`, tabel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ForeignKey{}
	for rows.Next() {
		var id int
		var ref, dari string
		var ke sql.NullString
		if err := rows.Scan(&id, &ref, &dari, &ke); err != nil {
			return nil, err
		}
		out = append(out, ForeignKey{Name: fmt.Sprintf("fk_%d", id),
			Column: dari, RefTable: ref, RefColumn: ke.String})
	}
	return out, rows.Err()
}

// GetERD: semua tabel/view + kolom + foreign key. View ikut tanpa FK.
// MySQL satu query information_schema untuk semua FK; SQLite PRAGMA
// per tabel, dan RefColumn kosong (FK ke PK tanpa kolom disebut)
// diisi dari primary key tabel tujuan supaya garis ERD bisa digambar.
func (a *App) GetERD(connID, database string) (ERD, error) {
	s, err := a.sesi(connID)
	if err != nil {
		return ERD{}, err
	}
	skema, err := ambilSkema(s, database)
	if err != nil {
		return ERD{}, err
	}
	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	perTabel := map[string][]ForeignKey{}
	if s.conn.Type == "mysql" {
		rows, err := s.db.QueryContext(ctx, `
			SELECT TABLE_NAME, CONSTRAINT_NAME, COLUMN_NAME,
			       REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
			FROM information_schema.KEY_COLUMN_USAGE
			WHERE TABLE_SCHEMA = ? AND REFERENCED_TABLE_NAME IS NOT NULL
			ORDER BY TABLE_NAME, CONSTRAINT_NAME, ORDINAL_POSITION`, skema.Database)
		if err != nil {
			return ERD{}, fmt.Errorf("gagal membaca foreign key: %w", err)
		}
		for rows.Next() {
			var tabel string
			var fk ForeignKey
			if err := rows.Scan(&tabel, &fk.Name, &fk.Column, &fk.RefTable, &fk.RefColumn); err != nil {
				rows.Close()
				return ERD{}, err
			}
			perTabel[tabel] = append(perTabel[tabel], fk)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return ERD{}, err
		}
	} else {
		for _, t := range skema.Tables {
			if t.Kind != "table" {
				continue
			}
			fks, err := fkSQLite(ctx, s, t.Name)
			if err != nil {
				return ERD{}, fmt.Errorf("gagal membaca foreign key %s: %w", t.Name, err)
			}
			perTabel[t.Name] = fks
		}
		// Isi RefColumn kosong dari PK tujuan, per urutan kolom FK.
		for nama, fks := range perTabel {
			urutan := map[string]int{}
			for i := range fks {
				idx := urutan[fks[i].Name]
				urutan[fks[i].Name]++
				if fks[i].RefColumn != "" {
					continue
				}
				if tujuan, err := cariTabel(skema, fks[i].RefTable); err == nil {
					var pk []ColumnInfo
					for _, c := range tujuan.Columns {
						if c.PK {
							pk = append(pk, c)
						}
					}
					sort.Slice(pk, func(x, y int) bool { return pk[x].PKPos < pk[y].PKPos })
					if idx < len(pk) {
						fks[i].RefColumn = pk[idx].Name
					}
				}
			}
			perTabel[nama] = fks
		}
	}
	out := ERD{Database: skema.Database, Tables: []ERDTable{}}
	for _, t := range skema.Tables {
		fks := perTabel[t.Name]
		if fks == nil {
			fks = []ForeignKey{}
		}
		out.Tables = append(out.Tables, ERDTable{Name: t.Name, Kind: t.Kind,
			Columns: t.Columns, ForeignKeys: fks})
	}
	return out, nil
}

func potongRune(v string, maks int) string {
	r := []rune(v)
	if len(r) <= maks {
		return v
	}
	return string(r[:maks]) + "…"
}

// angkaDariSel membaca hasil SUM/COUNT kedua driver (int64 SQLite,
// []byte desimal MySQL) jadi int64.
func angkaDariSel(v any) int64 {
	p := nilaiSel(v)
	if p == nil {
		return 0
	}
	if n, err := strconv.ParseInt(strings.TrimSpace(*p), 10, 64); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(*p), 64); err == nil {
		return int64(f)
	}
	return 0
}

// SearchData mencari kata kunci di kolom teks semua tabel/view.
// Satu query hitung per tabel (SUM CASE per kolom teks), contoh maks 3
// nilai berbeda hanya untuk kolom yang kena. Maks 200 tabel/view dan
// timeout keseluruhan 60 detik; tablesSkipped menghitung tabel tanpa
// kolom teks, tabel yang gagal dibaca (mis. view rusak), dan tabel di
// luar batas/timeout. Truncated true bila batas tabel tercapai atau
// timeout habis di tengah — hasil sebagian tetap dikembalikan jujur.
func (a *App) SearchData(req SearchDataRequest) (SearchDataResult, error) {
	kata := strings.TrimSpace(req.Keyword)
	if kata == "" {
		return SearchDataResult{}, errors.New("kata kunci pencarian masih kosong")
	}
	s, err := a.sesi(req.ConnID)
	if err != nil {
		return SearchDataResult{}, err
	}
	mulai := time.Now() // timeout 60 detik termasuk baca skema
	skema, err := ambilSkema(s, req.Database)
	if err != nil {
		return SearchDataResult{}, err
	}
	ctx, batal := context.WithDeadline(context.Background(), mulai.Add(timeoutCari))
	defer batal()
	pola := "%" + escapeLike(kata) + "%"
	escape := klausaEscapeLike(s.conn.Type)
	out := SearchDataResult{Hits: []SearchHit{}}
	tabel := skema.Tables
	if len(tabel) > maksTabelCari {
		out.Truncated = true
		out.TablesSkipped += len(tabel) - maksTabelCari
		tabel = tabel[:maksTabelCari]
	}
	for i, t := range tabel {
		if ctx.Err() != nil {
			out.Truncated = true
			out.TablesSkipped += len(tabel) - i
			break
		}
		var kolom []ColumnInfo
		for _, c := range t.Columns {
			if kolomTeks(s.conn.Type, c.Type) {
				kolom = append(kolom, c)
			}
		}
		if len(kolom) == 0 {
			out.TablesSkipped++
			continue
		}
		hitung := make([]string, len(kolom))
		args := make([]any, len(kolom))
		for j, c := range kolom {
			hitung[j] = "COALESCE(SUM(CASE WHEN " + s.kutip(c.Name) + " LIKE ?" + escape + " THEN 1 ELSE 0 END), 0)"
			args[j] = pola
		}
		mentah := make([]any, len(kolom))
		tunjuk := make([]any, len(kolom))
		for j := range mentah {
			tunjuk[j] = &mentah[j]
		}
		penuh := s.namaPenuh(skema.Database, t.Name)
		if err := s.db.QueryRowContext(ctx, "SELECT "+strings.Join(hitung, ", ")+
			" FROM "+penuh, args...).Scan(tunjuk...); err != nil {
			if ctx.Err() != nil {
				out.Truncated = true
				out.TablesSkipped += len(tabel) - i
				break
			}
			out.TablesSkipped++ // view rusak / tanpa izin: lewati, terhitung
			continue
		}
		out.TablesSearched++
		for j, c := range kolom {
			n := angkaDariSel(mentah[j])
			if n == 0 {
				continue
			}
			hit := SearchHit{Table: t.Name, Kind: t.Kind, Column: c.Name,
				Count: n, Examples: []string{}}
			rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT "+s.kutip(c.Name)+
				" FROM "+penuh+" WHERE "+s.kutip(c.Name)+" LIKE ?"+escape+" LIMIT ?",
				pola, maksContohCari)
			if err == nil {
				for rows.Next() {
					var v any
					if rows.Scan(&v) == nil {
						if p := nilaiSel(v); p != nil {
							hit.Examples = append(hit.Examples, potongRune(*p, maksRuneContoh))
						}
					}
				}
				rows.Close()
			}
			out.Hits = append(out.Hits, hit)
		}
	}
	return out, nil
}

// ambilObjekSkema: trigger SQLite dari sqlite_master; MySQL trigger
// dari information_schema.TRIGGERS dan procedure/function dari
// information_schema.ROUTINES. Read-only, tanpa DDL (DDL per objek
// lewat GetObjectDDL).
func ambilObjekSkema(ctx context.Context, s *session, database string) ([]SchemaObject, error) {
	out := []SchemaObject{}
	if s.conn.Type == "sqlite" {
		rows, err := s.db.QueryContext(ctx, `
			SELECT name, tbl_name FROM sqlite_master
			WHERE type = 'trigger' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
			ORDER BY name`)
		if err != nil {
			return nil, fmt.Errorf("gagal membaca trigger SQLite: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var o SchemaObject
			o.Kind = "trigger"
			if err := rows.Scan(&o.Name, &o.Table); err != nil {
				return nil, err
			}
			out = append(out, o)
		}
		return out, rows.Err()
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT TRIGGER_NAME, EVENT_OBJECT_TABLE
		FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = ?
		ORDER BY TRIGGER_NAME`, database)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca trigger: %w", err)
	}
	for rows.Next() {
		var o SchemaObject
		o.Kind = "trigger"
		if err := rows.Scan(&o.Name, &o.Table); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rr, err := s.db.QueryContext(ctx, `
		SELECT ROUTINE_NAME, ROUTINE_TYPE
		FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = ?
		ORDER BY ROUTINE_NAME`, database)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca procedure/function: %w", err)
	}
	defer rr.Close()
	for rr.Next() {
		var nama, jenis string
		if err := rr.Scan(&nama, &jenis); err != nil {
			return nil, err
		}
		kind := "procedure"
		if strings.EqualFold(jenis, "FUNCTION") {
			kind = "function"
		}
		out = append(out, SchemaObject{Name: nama, Kind: kind})
	}
	if err := rr.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Kind < out[j].Kind
	})
	return out, nil
}

// showCreateDDL menjalankan SHOW CREATE ... dan mengambil kolom DDL-nya
// berdasarkan nama kolom (posisi beda-beda antar MySQL/MariaDB dan
// antar jenis objek). "" tanpa error berarti DDL-nya NULL (izin kurang).
func showCreateDDL(ctx context.Context, s *session, perintah string, namaKolom []string) (string, error) {
	rows, err := s.db.QueryContext(ctx, perintah)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	if !rows.Next() {
		return "", rows.Err()
	}
	mentah := make([]any, len(cols))
	tunjuk := make([]any, len(cols))
	for i := range mentah {
		tunjuk[i] = &mentah[i]
	}
	if err := rows.Scan(tunjuk...); err != nil {
		return "", err
	}
	for _, mau := range namaKolom {
		for i, c := range cols {
			if strings.EqualFold(c, mau) {
				if p := nilaiSel(mentah[i]); p != nil {
					return *p, nil
				}
				return "", nil
			}
		}
	}
	return "", fmt.Errorf("kolom DDL tidak dikenal dari server (%s)", strings.Join(cols, ", "))
}

// GetObjectDDL membaca DDL trigger/procedure/function. Nama WAJIB ada
// di daftar objek asli database itu (nama mentah dari UI tidak pernah
// digabung ke SQL); identifier kanoniknya tetap dikutip.
func (a *App) GetObjectDDL(connID, database, kind, name string) (string, error) {
	s, err := a.sesi(connID)
	if err != nil {
		return "", err
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "trigger" && kind != "procedure" && kind != "function" {
		return "", fmt.Errorf("jenis objek %q tidak dikenal (trigger, procedure, atau function)", kind)
	}
	db, err := databaseSah(s, database)
	if err != nil {
		return "", err
	}
	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	objek, err := ambilObjekSkema(ctx, s, db)
	if err != nil {
		return "", err
	}
	var sah *SchemaObject
	for i := range objek {
		if objek[i].Kind == kind && objek[i].Name == name {
			sah = &objek[i]
			break
		}
	}
	if sah == nil {
		for i := range objek {
			if objek[i].Kind == kind && strings.EqualFold(objek[i].Name, name) {
				sah = &objek[i]
				break
			}
		}
	}
	if sah == nil {
		return "", fmt.Errorf("%s %q tidak ada di database %s", kind, name, db)
	}
	if s.conn.Type == "sqlite" {
		var ddl sql.NullString
		err := s.db.QueryRowContext(ctx,
			"SELECT sql FROM sqlite_master WHERE type = 'trigger' AND name = ?",
			sah.Name).Scan(&ddl)
		if err != nil {
			return "", fmt.Errorf("gagal membaca DDL trigger %s: %w", sah.Name, err)
		}
		if !ddl.Valid || ddl.String == "" {
			return "", fmt.Errorf("DDL trigger %s tidak tersedia di sqlite_master", sah.Name)
		}
		return ddl.String, nil
	}
	penuh := kutipMySQL(db) + "." + kutipMySQL(sah.Name)
	var ddl string
	switch kind {
	case "procedure":
		ddl, err = showCreateDDL(ctx, s, "SHOW CREATE PROCEDURE "+penuh,
			[]string{"Create Procedure"})
	case "function":
		ddl, err = showCreateDDL(ctx, s, "SHOW CREATE FUNCTION "+penuh,
			[]string{"Create Function"})
	case "trigger":
		ddl, err = showCreateDDL(ctx, s, "SHOW CREATE TRIGGER "+penuh,
			[]string{"SQL Original Statement", "Create Trigger"})
		if err != nil || ddl == "" {
			// Server lama tanpa SHOW CREATE TRIGGER: susun dari
			// metadata information_schema (parameter, nama kanonik).
			var timing, kejadian, tabel, pernyataan string
			q := `SELECT ACTION_TIMING, EVENT_MANIPULATION, EVENT_OBJECT_TABLE,
			             ACTION_STATEMENT
			      FROM information_schema.TRIGGERS
			      WHERE TRIGGER_SCHEMA = ? AND TRIGGER_NAME = ?`
			if e2 := s.db.QueryRowContext(ctx, q, db, sah.Name).
				Scan(&timing, &kejadian, &tabel, &pernyataan); e2 != nil {
				if err != nil {
					return "", fmt.Errorf("gagal membaca DDL trigger %s: %w", sah.Name, err)
				}
				return "", fmt.Errorf("gagal membaca DDL trigger %s: %w", sah.Name, e2)
			}
			return "CREATE TRIGGER " + kutipMySQL(sah.Name) + " " + timing + " " +
				kejadian + " ON " + kutipMySQL(tabel) + " FOR EACH ROW " + pernyataan, nil
		}
	}
	if err != nil {
		return "", fmt.Errorf("gagal membaca DDL %s %s: %w", kind, sah.Name, err)
	}
	if ddl == "" {
		return "", fmt.Errorf("server tidak memberikan DDL %s %s (izin user ini mungkin kurang)", kind, sah.Name)
	}
	return ddl, nil
}
