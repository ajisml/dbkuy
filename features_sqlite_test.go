package main

// Uji v0.2.0 melawan SQLite file asli: filter jahat, insert/delete/
// edit satu transaksi, impor CSV, statistik, pencarian, ekspor SQL,
// ERD, trigger, script, read-only. Dialog GUI asli tidak diuji di sini
// (logika baca/impornya dipisah dan diuji langsung).

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func sp(v string) *string { return &v }

func satuNilai(t *testing.T, a *App, connID, database, q string) *string {
	t.Helper()
	r := harusJalan(t, a, connID, database, q)
	if len(r.Results[0].Rows) != 1 {
		t.Fatalf("%q: %d baris", q, len(r.Results[0].Rows))
	}
	return r.Results[0].Rows[0][0]
}

func nilaiSama(t *testing.T, got *string, mau, konteks string) {
	t.Helper()
	if got == nil || *got != mau {
		t.Fatalf("%s: dapat %v, mau %q", konteks, got, mau)
	}
}

func angkaSama(t *testing.T, got *string, mau float64, konteks string) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: null, mau %v", konteks, mau)
	}
	f, err := strconv.ParseFloat(*got, 64)
	if err != nil || f != mau {
		t.Fatalf("%s: %q (%v), mau %v", konteks, *got, err, mau)
	}
}

func TestFiturSQLiteV02(t *testing.T) {
	dir := t.TempDir()
	a := newAppDi(filepath.Join(dir, "config"))
	file := filepath.Join(dir, "toko.db")
	c, err := a.SaveConnection(ConnectionInput{Name: "Toko", Type: "sqlite", File: file})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Connect(c.ID, ""); err != nil {
		t.Fatal(err)
	}
	harusJalan(t, a, c.ID, "main", `
		CREATE TABLE kategori (id INTEGER PRIMARY KEY, nama TEXT NOT NULL);
		CREATE TABLE produk (
			id INTEGER PRIMARY KEY, nama TEXT NOT NULL,
			kategori_id INTEGER REFERENCES kategori,
			harga NUMERIC, stok INTEGER DEFAULT 7, catatan TEXT);
		CREATE TABLE log_bebas (pesan, n INTEGER);
		CREATE VIEW produk_mahal AS SELECT id, nama, harga FROM produk WHERE harga > 10000;
		INSERT INTO kategori VALUES (1,'Minuman'),(2,'Makanan');
		INSERT INTO produk (id,nama,kategori_id,harga,stok,catatan) VALUES
			(1,'Kopi Tubruk',1,15000.50,7,NULL),
			(2,'100% Asli',1,5000,20,'laris kopi'),
			(3,'a_b',2,12000,3,NULL),
			(4,'aXb',2,9000,11,'kopi sachet'),
			(5,'O''Brien',1,3500,50,NULL),
			(6,'x'' OR 1=1 --',2,12345,1,'biasa'),
			(7,'C:\kopi',1,8000,2,NULL);
		INSERT INTO log_bebas VALUES ('kopi di log',1),('lain',2);`)
	// Trigger ditanam lewat koneksi langsung: splitter ExecuteSQL belum
	// mendukung BEGIN ...; END (batas jujur v0.1), tapi pembacaan
	// trigger/DDL-nya yang diuji di sini.
	if _, err := a.sessions[c.ID].db.Exec(`CREATE TRIGGER trg_produk_log
		AFTER INSERT ON produk BEGIN
		INSERT INTO log_bebas(pesan,n) VALUES ('produk baru', NEW.id); END`); err != nil {
		t.Fatal(err)
	}

	dataFilter := func(filters ...TableFilter) TableData {
		t.Helper()
		d, err := a.GetTableData(TableDataRequest{ConnID: c.ID, Database: "main",
			Table: "produk", SortColumn: "id", Filters: filters})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	// Nilai jahat: % _ \ kutip dan OR 1=1 semuanya dicari apa adanya.
	if d := dataFilter(TableFilter{"nama", "contains", "%"}); d.Total != 1 || *d.Rows[0][0] != "2" {
		t.Fatalf("contains %%: total=%d", d.Total)
	}
	if d := dataFilter(TableFilter{"nama", "contains", "a_b"}); d.Total != 1 || *d.Rows[0][1] != "a_b" {
		t.Fatalf("contains a_b tidak boleh kena aXb: total=%d", d.Total)
	}
	if d := dataFilter(TableFilter{"nama", "contains", `\`}); d.Total != 1 || *d.Rows[0][0] != "7" {
		t.Fatalf("contains backslash: total=%d", d.Total)
	}
	if d := dataFilter(TableFilter{"nama", "eq", "O'Brien"}); d.Total != 1 {
		t.Fatalf("eq kutip: total=%d", d.Total)
	}
	if d := dataFilter(TableFilter{"nama", "eq", "' OR 1=1 --"}); d.Total != 0 {
		t.Fatalf("OR 1=1 harus parameter biasa: total=%d", d.Total)
	}
	if d := dataFilter(TableFilter{"nama", "contains", "OR 1=1"}); d.Total != 1 {
		t.Fatalf("contains OR 1=1: total=%d", d.Total)
	}
	if d := dataFilter(TableFilter{"harga", "gt", "8000"}, TableFilter{"catatan", "isnull", ""}); d.Total != 2 {
		t.Fatalf("AND gt+isnull: total=%d", d.Total)
	}
	if d := dataFilter(TableFilter{"catatan", "notnull", ""}); d.Total != 3 {
		t.Fatalf("notnull: total=%d", d.Total)
	}
	if d := dataFilter(TableFilter{"kategori_id", "ne", "1"}); d.Total != 3 {
		t.Fatalf("ne: total=%d", d.Total)
	}
	if d := dataFilter(TableFilter{"harga", "lte", "5000"}); d.Total != 2 {
		t.Fatalf("lte: total=%d", d.Total)
	}
	if d := dataFilter(TableFilter{"harga", "gte", "12000"}, TableFilter{"harga", "lt", "15000"}); d.Total != 2 {
		t.Fatalf("gte+lt: total=%d", d.Total)
	}
	// Pagination mengikuti filter.
	d, err := a.GetTableData(TableDataRequest{ConnID: c.ID, Table: "produk",
		Page: 2, PageSize: 3, SortColumn: "id",
		Filters: []TableFilter{{"kategori_id", "eq", "1"}}})
	if err != nil || d.Total != 4 || len(d.Rows) != 1 || *d.Rows[0][0] != "7" {
		t.Fatalf("halaman terfilter: %+v %v", d, err)
	}
	if _, err := a.GetTableData(TableDataRequest{ConnID: c.ID, Table: "produk",
		Filters: []TableFilter{{"nama; DROP TABLE produk", "eq", "x"}}}); err == nil {
		t.Fatal("kolom filter palsu harus ditolak")
	}
	if _, err := a.GetTableData(TableDataRequest{ConnID: c.ID, Table: "produk",
		Filters: []TableFilter{{"nama", "regex", "x"}}}); err == nil {
		t.Fatal("operator asing harus ditolak")
	}

	// Statistik di server dengan filter aktif.
	st, err := a.GetColumnStats(ColumnStatsRequest{ConnID: c.ID, Database: "main",
		Table: "produk", Column: "harga",
		Filters: []TableFilter{{"kategori_id", "eq", "1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !st.Numeric || st.Total != 4 || st.Empty != 0 || st.Unique != 4 {
		t.Fatalf("statistik harga: %+v", st)
	}
	angkaSama(t, st.Min, 3500, "min harga")
	angkaSama(t, st.Max, 15000.5, "max harga")
	angkaSama(t, st.Sum, 31500.5, "sum harga")
	angkaSama(t, st.Avg, 7875.125, "avg harga")
	st, err = a.GetColumnStats(ColumnStatsRequest{ConnID: c.ID, Table: "produk", Column: "catatan"})
	if err != nil || st.Numeric || st.Total != 7 || st.Empty != 4 || st.Unique != 3 ||
		st.Avg != nil || st.Sum != nil {
		t.Fatalf("statistik teks: %+v %v", st, err)
	}
	nilaiSama(t, st.Min, "biasa", "min catatan")
	nilaiSama(t, st.Max, "laris kopi", "max catatan")
	if _, err := a.GetColumnStats(ColumnStatsRequest{ConnID: c.ID, Table: "produk", Column: "palsu"}); err == nil {
		t.Fatal("statistik kolom palsu harus ditolak")
	}

	// Pencarian lintas tabel: hanya kolom teks (+ tipe kosong SQLite).
	hasil, err := a.SearchData(SearchDataRequest{ConnID: c.ID, Database: "main", Keyword: "kopi"})
	if err != nil {
		t.Fatal(err)
	}
	kena := map[string]int64{}
	for _, h := range hasil.Hits {
		kena[h.Table+"."+h.Column] = h.Count
		if len(h.Examples) == 0 || len(h.Examples) > 3 {
			t.Fatalf("contoh %s.%s: %v", h.Table, h.Column, h.Examples)
		}
	}
	if kena["produk.nama"] != 2 || kena["produk.catatan"] != 2 ||
		kena["log_bebas.pesan"] != 1 || kena["produk_mahal.nama"] != 1 ||
		hasil.TablesSearched != 4 || hasil.TablesSkipped != 0 || hasil.Truncated {
		t.Fatalf("pencarian kopi: %v %+v", kena, hasil)
	}
	hasil, err = a.SearchData(SearchDataRequest{ConnID: c.ID, Keyword: "%"})
	if err != nil || len(hasil.Hits) != 1 || hasil.Hits[0].Count != 1 {
		t.Fatalf("pencarian %% harus literal: %+v %v", hasil, err)
	}
	hasil, err = a.SearchData(SearchDataRequest{ConnID: c.ID, Keyword: "12345"})
	if err != nil || len(hasil.Hits) != 0 {
		t.Fatalf("kolom numerik tidak boleh dicari: %+v %v", hasil, err)
	}
	if _, err := a.SearchData(SearchDataRequest{ConnID: c.ID, Keyword: "  "}); err == nil {
		t.Fatal("kata kunci kosong harus error")
	}

	// ERD + objek skema + DDL trigger.
	erd, err := a.GetERD(c.ID, "main")
	if err != nil {
		t.Fatal(err)
	}
	var produkERD, viewERD *ERDTable
	for i := range erd.Tables {
		if erd.Tables[i].Name == "produk" {
			produkERD = &erd.Tables[i]
		}
		if erd.Tables[i].Name == "produk_mahal" {
			viewERD = &erd.Tables[i]
		}
	}
	if produkERD == nil || len(produkERD.ForeignKeys) != 1 ||
		produkERD.ForeignKeys[0].RefTable != "kategori" ||
		produkERD.ForeignKeys[0].RefColumn != "id" || // FK tanpa kolom -> PK tujuan
		viewERD == nil || len(viewERD.ForeignKeys) != 0 || len(viewERD.Columns) != 3 {
		t.Fatalf("ERD: %+v", erd.Tables)
	}
	skema, err := a.GetSchema(c.ID, "main")
	if err != nil || len(skema.Objects) != 1 || skema.Objects[0].Kind != "trigger" ||
		skema.Objects[0].Name != "trg_produk_log" || skema.Objects[0].Table != "produk" {
		t.Fatalf("objek skema: %+v %v", skema.Objects, err)
	}
	ddl, err := a.GetObjectDDL(c.ID, "main", "trigger", "trg_produk_log")
	if err != nil || !strings.Contains(ddl, "CREATE TRIGGER trg_produk_log") {
		t.Fatalf("DDL trigger: %q %v", ddl, err)
	}
	if _, err := a.GetObjectDDL(c.ID, "main", "trigger", `trg"; DROP TABLE produk`); err == nil {
		t.Fatal("nama objek liar harus ditolak")
	}

	// Ekspor tabel penuh dengan filter, streaming ke file (tanpa dialog).
	pathSQL := filepath.Join(dir, "produk.sql")
	ekspor, err := a.eksporTabelKeFile(ExportTableRequest{ConnID: c.ID, Database: "main",
		Table: "produk", Format: "sql", SortColumn: "id",
		Filters: []TableFilter{{"kategori_id", "eq", "2"}}}, pathSQL)
	if err != nil || ekspor.Rows != 3 {
		t.Fatalf("ekspor terfilter: %+v %v", ekspor, err)
	}
	isiB, _ := os.ReadFile(pathSQL)
	isi := string(isiB)
	if !strings.Contains(isi, `INSERT INTO "produk"`) ||
		!strings.Contains(isi, `(3, 'a_b', 2, 12000, 3, NULL)`) {
		t.Fatalf("isi ekspor SQL:\n%s", isi)
	}
	pathCSV := filepath.Join(dir, "produk.csv")
	if ekspor, err = a.eksporTabelKeFile(ExportTableRequest{ConnID: c.ID, Database: "main",
		Table: "produk", Format: "csv",
		Filters: []TableFilter{{"kategori_id", "eq", "2"}}}, pathCSV); err != nil || ekspor.Rows != 3 {
		t.Fatalf("ekspor CSV terfilter: %+v %v", ekspor, err)
	}
	if isiB, _ = os.ReadFile(pathCSV); !strings.Contains(string(isiB), "a_b") {
		t.Fatalf("isi ekspor CSV: %s", isiB)
	}
	pathJSON := filepath.Join(dir, "produk.json")
	if _, err = a.eksporTabelKeFile(ExportTableRequest{ConnID: c.ID, Database: "main",
		Table: "produk", Format: "json",
		Filters: []TableFilter{{"kategori_id", "eq", "2"}}}, pathJSON); err != nil {
		t.Fatal(err)
	}
	if isiB, _ = os.ReadFile(pathJSON); !strings.Contains(string(isiB), `"nama": "a_b"`) {
		t.Fatalf("isi ekspor JSON: %s", isiB)
	}
	// Di atas batas lama 50.000 baris: sekarang semua ikut (streaming).
	harusJalan(t, a, c.ID, "main", `CREATE TABLE besar (id INTEGER PRIMARY KEY, t TEXT);
		WITH RECURSIVE x(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM x WHERE n < 50001)
		INSERT INTO besar SELECT n, 'x' FROM x;`)
	if ekspor, err = a.eksporTabelKeFile(ExportTableRequest{ConnID: c.ID, Table: "besar",
		Format: "csv"}, filepath.Join(dir, "besar.csv")); err != nil || ekspor.Rows != 50001 {
		t.Fatalf("ekspor 50001 baris: %+v %v", ekspor, err)
	}
	if ekspor, err = a.eksporTabelKeFile(ExportTableRequest{ConnID: c.ID, Table: "besar",
		Format: "csv", Filters: []TableFilter{{"id", "lte", "3"}}},
		filepath.Join(dir, "besar3.csv")); err != nil || ekspor.Rows != 3 {
		t.Fatalf("ekspor dipersempit filter: %+v %v", ekspor, err)
	}

	// BuildInsertSQL SQLite: escaping dibuktikan dengan menjalankan
	// hasilnya ke tabel salinan dan membaca balik nilainya.
	harusJalan(t, a, c.ID, "main",
		"CREATE TABLE salinan (id INTEGER, nama TEXT, harga NUMERIC, kode TEXT, dibuat TEXT, foto BLOB)")
	namaJahat := "O'Brien \\ jalur\nbaris\tkedua"
	namaKontrol := "nol\x00satu\x01"
	sqlText, err := a.BuildInsertSQL(ExportRequest{ConnID: c.ID, Table: "salinan",
		Columns:     []string{"id", "nama", "harga", "kode", "dibuat", "foto"},
		ColumnTypes: []string{"INTEGER", "TEXT", "NUMERIC", "TEXT", "TEXT", "BLOB"},
		Rows: [][]*string{
			{sp("1"), sp(namaJahat), sp("15000.50"), sp("00123"), sp("2026-12-12 08:30:00"), sp("<BLOB 3 byte>")},
			{sp("2"), sp(namaKontrol), sp("bukan-angka"), sp("5"), nil, nil},
		}})
	if err != nil {
		t.Fatal(err)
	}
	for _, mau := range []string{"PERINGATAN: 1 nilai BLOB", "15000.50", "'00123'",
		"'bukan-angka'", "char(10)", "char(0)", "NULL", "'2026-12-12 08:30:00'"} {
		if !strings.Contains(sqlText, mau) {
			t.Fatalf("SQL ekspor tidak mengandung %q:\n%s", mau, sqlText)
		}
	}
	harusJalan(t, a, c.ID, "main", sqlText)
	nilaiSama(t, satuNilai(t, a, c.ID, "main", "SELECT nama FROM salinan WHERE id=1"), namaJahat, "roundtrip nama")
	nilaiSama(t, satuNilai(t, a, c.ID, "main", "SELECT kode FROM salinan WHERE id=1"), "00123", "kode teks tetap teks")
	if v := satuNilai(t, a, c.ID, "main", "SELECT foto FROM salinan WHERE id=1"); v != nil {
		t.Fatalf("BLOB harus NULL: %v", *v)
	}
	nilaiSama(t, satuNilai(t, a, c.ID, "main", "SELECT hex(nama) FROM salinan WHERE id=2"),
		strings.ToUpper(hex.EncodeToString([]byte(namaKontrol))), "roundtrip kontrol/NUL")
	if s2, _ := a.BuildInsertSQL(ExportRequest{Table: `aneh "x"; DROP TABLE produk`,
		Columns: []string{"a"}, Rows: [][]*string{{sp("1")}}}); !strings.Contains(s2, `"aneh ""x""; DROP TABLE produk"`) {
		t.Fatalf("nama tabel tujuan harus dikutip aman: %s", s2)
	}
	if _, err := a.BuildInsertSQL(ExportRequest{Table: "x", Columns: []string{"a", "A"}}); err == nil {
		t.Fatal("kolom ganda harus ditolak")
	}
	if _, err := a.BuildInsertSQL(ExportRequest{ConnID: "tidak-ada", Table: "x", Columns: []string{"a"}}); err == nil {
		t.Fatal("connId asing harus ditolak")
	}

	// Insert+delete+edit satu transaksi; PK yang dihapus dipakai lagi.
	n, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Database: "main", Table: "produk",
		Deletes: []map[string]string{{"id": "6"}},
		Changes: []EditChange{{PK: map[string]string{"id": "5"}, Column: "stok", Value: sp("99")}},
		Inserts: []map[string]*string{
			{"id": sp("6"), "nama": sp("Pengganti"), "kategori_id": sp("2"), "harga": sp("1000"), "catatan": nil},
			{"nama": sp("Tanpa ID"), "kategori_id": sp("1")},
		}})
	if err != nil || n != 4 {
		t.Fatalf("SaveEdits gabungan n=%d err=%v", n, err)
	}
	nilaiSama(t, satuNilai(t, a, c.ID, "main", "SELECT nama || '/' || stok FROM produk WHERE id=6"),
		"Pengganti/7", "insert pengganti + default stok")
	if v := satuNilai(t, a, c.ID, "main", "SELECT catatan FROM produk WHERE id=6"); v != nil {
		t.Fatal("null eksplisit harus NULL")
	}
	// Rollback: update sah + insert PK ganda = tidak ada yang berubah.
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "produk",
		Changes: []EditChange{{PK: map[string]string{"id": "5"}, Column: "stok", Value: sp("1")}},
		Inserts: []map[string]*string{{"id": sp("6"), "nama": sp("Ganda")}}}); err == nil {
		t.Fatal("PK ganda harus gagal")
	}
	nilaiSama(t, satuNilai(t, a, c.ID, "main", "SELECT stok FROM produk WHERE id=5"), "99", "rollback update")
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "produk",
		Inserts: []map[string]*string{{"palsu": sp("x")}}}); err == nil {
		t.Fatal("kolom insert palsu harus ditolak")
	}
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "produk",
		Deletes: []map[string]string{{}}}); err == nil {
		t.Fatal("delete tanpa PK lengkap harus ditolak")
	}
	// Tanpa PK: insert boleh, edit/hapus ditolak. View ditolak semua.
	if n, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "log_bebas",
		Inserts: []map[string]*string{{"pesan": sp("baru"), "n": sp("9")}}}); err != nil || n != 1 {
		t.Fatalf("insert tanpa PK: n=%d %v", n, err)
	}
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "log_bebas",
		Deletes: []map[string]string{{"n": "9"}}}); err == nil {
		t.Fatal("delete tanpa PK harus ditolak")
	}
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "log_bebas",
		Changes: []EditChange{{PK: map[string]string{"n": "9"}, Column: "pesan", Value: sp("x")}}}); err == nil {
		t.Fatal("edit tanpa PK harus ditolak")
	}
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "produk_mahal",
		Inserts: []map[string]*string{{"id": sp("1")}}}); err == nil {
		t.Fatal("view harus ditolak")
	}

	// PK komposit wajib lengkap; baris baru kosong = semua default.
	harusJalan(t, a, c.ID, "main", `CREATE TABLE pesanan (
		a INTEGER, b INTEGER, v TEXT, PRIMARY KEY (a, b));
		INSERT INTO pesanan VALUES (1,1,'x'),(1,2,'y');`)
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "pesanan",
		Deletes: []map[string]string{{"a": "1"}}}); err == nil {
		t.Fatal("PK komposit tak lengkap harus ditolak")
	}
	if n, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "pesanan",
		Deletes: []map[string]string{{"a": "1", "b": "2"}},
		Changes: []EditChange{{PK: map[string]string{"a": "1", "b": "1"},
			Column: "v", Value: sp("z")}}}); err != nil || n != 2 {
		t.Fatalf("PK komposit: n=%d %v", n, err)
	}
	if n, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "log_bebas",
		Inserts: []map[string]*string{{}}}); err != nil || n != 1 {
		t.Fatalf("insert semua default: n=%d %v", n, err)
	}

	// Impor CSV: BOM, kutip, baris pendek, sel kosong, mapping lewati.
	harusJalan(t, a, c.ID, "main",
		"CREATE TABLE impor (id INTEGER PRIMARY KEY, nama TEXT NOT NULL, catatan TEXT)")
	csvPath := filepath.Join(dir, "impor.csv")
	if err := os.WriteFile(csvPath, []byte("\xef\xbb\xbfid,nama,abaikan,catatan\r\n"+
		"1,\"Kopi, Tubruk\",x,laris\n2,Teh,x,\n3,Roti,x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, pratinjau, err := bacaFileCSV(csvPath)
	if err != nil || pratinjau.TotalRows != 4 || pratinjau.ColumnCount != 4 ||
		pratinjau.Rows[0][0] != "id" || pratinjau.FileName != "impor.csv" {
		t.Fatalf("pratinjau CSV: %+v %v", pratinjau, err)
	}
	n, err = a.ImportCSV(ImportCSVRequest{ConnID: c.ID, Database: "main", Table: "impor",
		Path: csvPath, HasHeader: true, Mapping: []string{"id", "nama", "", "catatan"}})
	if err != nil || n != 3 {
		t.Fatalf("impor CSV n=%d %v", n, err)
	}
	nilaiSama(t, satuNilai(t, a, c.ID, "main", "SELECT nama FROM impor WHERE id=1"), "Kopi, Tubruk", "CSV berkutip")
	if v := satuNilai(t, a, c.ID, "main", "SELECT catatan FROM impor WHERE id=3"); v != nil {
		t.Fatal("sel hilang di baris pendek harus NULL")
	}
	gagal := filepath.Join(dir, "gagal.csv")
	_ = os.WriteFile(gagal, []byte("id,nama,abaikan,catatan\n4,Baru,,ok\n1,Ganda,,x\n"), 0o644)
	if _, err := a.ImportCSV(ImportCSVRequest{ConnID: c.ID, Table: "impor", Path: gagal,
		HasHeader: true, Mapping: []string{"id", "nama", "", "catatan"}}); err == nil {
		t.Fatal("impor PK ganda harus gagal")
	}
	nilaiSama(t, satuNilai(t, a, c.ID, "main", "SELECT COUNT(*) FROM impor WHERE id=4"), "0", "rollback impor")
	for _, mapping := range [][]string{
		{"id", "nama", "nama", "catatan"}, // tujuan ganda
		{"id", "palsu", "", "catatan"},    // kolom palsu
		{"id", "nama"},                    // tidak sejajar
		{"", "", "", ""},                  // tak ada yang dipetakan
	} {
		if _, err := a.ImportCSV(ImportCSVRequest{ConnID: c.ID, Table: "impor",
			Path: csvPath, HasHeader: true, Mapping: mapping}); err == nil {
			t.Errorf("mapping %v harus ditolak", mapping)
		}
	}
	if _, err := a.ImportCSV(ImportCSVRequest{ConnID: c.ID, Table: "produk_mahal",
		Path: csvPath, HasHeader: true, Mapping: []string{"id", "nama", "", ""}}); err == nil {
		t.Fatal("impor ke view harus ditolak")
	}

	// Read-only menolak impor/insert/delete.
	ro, err := a.SaveConnection(ConnectionInput{Name: "RO", Type: "sqlite", File: file, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Connect(ro.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: ro.ID, Table: "produk",
		Inserts: []map[string]*string{{"nama": sp("x")}}}); err == nil {
		t.Fatal("read-only insert harus ditolak")
	}
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: ro.ID, Table: "produk",
		Deletes: []map[string]string{{"id": "1"}}}); err == nil {
		t.Fatal("read-only delete harus ditolak")
	}
	if _, err := a.ImportCSV(ImportCSVRequest{ConnID: ro.ID, Table: "impor", Path: csvPath,
		HasHeader: true, Mapping: []string{"id", "nama", "", "catatan"}}); err == nil {
		t.Fatal("read-only impor harus ditolak")
	}
}

func TestPencarianTerpotongSQLite(t *testing.T) {
	dir := t.TempDir()
	a := newAppDi(filepath.Join(dir, "config"))
	c, err := a.SaveConnection(ConnectionInput{Name: "Banyak", Type: "sqlite",
		File: filepath.Join(dir, "banyak.db")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Connect(c.ID, ""); err != nil {
		t.Fatal(err)
	}
	db := a.sessions[c.ID].db
	for i := 0; i < 205; i++ {
		if _, err := db.Exec(fmt.Sprintf("CREATE TABLE t%03d (nama TEXT)", i)); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = db.Exec("INSERT INTO t000 VALUES ('kopi awal')")
	_, _ = db.Exec("INSERT INTO t204 VALUES ('kopi di luar batas')")
	hasil, err := a.SearchData(SearchDataRequest{ConnID: c.ID, Keyword: "kopi"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasil.Truncated || hasil.TablesSearched != 200 || hasil.TablesSkipped != 5 ||
		len(hasil.Hits) != 1 || hasil.Hits[0].Table != "t000" {
		t.Fatalf("batas 200 tabel: %+v", hasil)
	}
}

func TestScriptDanFileV02(t *testing.T) {
	dir := t.TempDir()
	a := newAppDi(filepath.Join(dir, "config"))
	if daftar, err := a.ListScripts(); err != nil || len(daftar) != 0 {
		t.Fatalf("script awal: %v %v", daftar, err)
	}
	if err := a.SaveScript("Laporan Harian", "SELECT 1;", false); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveScript("Laporan Harian", "SELECT 2;", false); err == nil ||
		!strings.HasPrefix(err.Error(), "SUDAH_ADA:") {
		t.Fatalf("SUDAH_ADA: %v", err)
	}
	if err := a.SaveScript("Laporan Harian.sql", "SELECT 2;", true); err != nil {
		t.Fatal(err)
	}
	f, err := a.ReadScript("Laporan Harian")
	if err != nil || f.Content != "SELECT 2;" || f.Name != "Laporan Harian.sql" {
		t.Fatalf("baca script: %+v %v", f, err)
	}
	daftar, err := a.ListScripts()
	if err != nil || len(daftar) != 1 {
		t.Fatalf("daftar script: %v %v", daftar, err)
	}
	if _, err := time.Parse(time.RFC3339, daftar[0].Modified); err != nil {
		t.Fatalf("modified bukan RFC3339: %q", daftar[0].Modified)
	}
	for _, jahat := range []string{"../jahat", "sub/x", `..\jahat`, `C:\jahat`,
		"..", "CON", "a:b", "x?y", ""} {
		if err := a.SaveScript(jahat, "SELECT 1;", true); err == nil {
			t.Errorf("nama script %q harus ditolak", jahat)
		}
		if _, err := a.ReadScript(jahat); err == nil {
			t.Errorf("baca script %q harus ditolak", jahat)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "jahat.sql")); !os.IsNotExist(err) {
		t.Fatal("traversal menulis di luar folder scripts")
	}
	if err := a.DeleteScript("Laporan Harian"); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteScript("Laporan Harian"); err == nil {
		t.Fatal("hapus script hilang harus error")
	}

	// Batas file: SQL 5 MB, CSV 20 MB / 100.000 baris, kosong.
	bom := filepath.Join(dir, "bom.sql")
	_ = os.WriteFile(bom, []byte("\xef\xbb\xbfSELECT 1;"), 0o644)
	if f, err := bacaFileSQL(bom); err != nil || f.Content != "SELECT 1;" {
		t.Fatalf("BOM SQL: %+v %v", f, err)
	}
	raksasa := filepath.Join(dir, "raksasa.sql")
	fh, _ := os.Create(raksasa)
	_ = fh.Truncate(maksByteFileSQL + 1)
	fh.Close()
	if _, err := bacaFileSQL(raksasa); err == nil {
		t.Fatal("file SQL >5MB harus ditolak")
	}
	csvRaksasa := filepath.Join(dir, "raksasa.csv")
	fh, _ = os.Create(csvRaksasa)
	_ = fh.Truncate(maksByteCSV + 1)
	fh.Close()
	if _, _, err := bacaFileCSV(csvRaksasa); err == nil {
		t.Fatal("CSV >20MB harus ditolak")
	}
	csvPanjang := filepath.Join(dir, "panjang.csv")
	_ = os.WriteFile(csvPanjang, []byte(strings.Repeat("x\n", maksBarisCSV+1)), 0o644)
	if _, _, err := bacaFileCSV(csvPanjang); err == nil {
		t.Fatal("CSV >100.000 baris harus ditolak")
	}
	csvKosong := filepath.Join(dir, "kosong.csv")
	_ = os.WriteFile(csvKosong, nil, 0o644)
	if _, _, err := bacaFileCSV(csvKosong); err == nil {
		t.Fatal("CSV kosong harus error")
	}

	// Nama saran dialog + jenis ekspor teks (dialognya sendiri GUI).
	if got := namaFileSaran("erd", "dbkuy", "svg", true); got != "erd.svg" {
		t.Fatalf("saran svg: %q", got)
	}
	if got := namaFileSaran("catatan.md", "dbkuy", "txt", false); got != "catatan.md" {
		t.Fatalf("saran teks: %q", got)
	}
	if got := namaFileSaran("../x", "dbkuy", "sql", true); got != "x.sql" {
		t.Fatalf("saran traversal: %q", got)
	}
	if _, err := a.ExportText(ExportTextRequest{Kind: "pdf", Content: "x"}); err == nil {
		t.Fatal("jenis ekspor teks asing harus ditolak")
	}
	if _, err := a.ExportText(ExportTextRequest{Kind: "svg", Content: "<svg/>"}); err == nil ||
		!strings.Contains(err.Error(), "belum siap") {
		t.Fatalf("dialog tanpa jendela: %v", err)
	}

	// Escaping MySQL dari koneksi tersimpan (tak wajib terhubung).
	my, err := a.SaveConnection(ConnectionInput{Name: "My", Type: "mysql",
		Host: "127.0.0.1", Port: 3306, User: "root"})
	if err != nil {
		t.Fatal(err)
	}
	sqlText, err := a.BuildInsertSQL(ExportRequest{ConnID: my.ID, Table: "pro`duk",
		Columns:     []string{"id", "nama", "harga", "kode"},
		ColumnTypes: []string{"int unsigned", "varchar(80)", "decimal(12,2)", "varchar(10)"},
		Rows: [][]*string{
			{sp("1"), sp("O'Brien \\ a\nb\tc\x00d\x01e"), sp("15000.50"), sp("00123")},
			{sp("2"), sp("x"), sp("NaN"), sp("2026")},
		}})
	if err != nil {
		t.Fatal(err)
	}
	for _, mau := range []string{"INSERT INTO `pro``duk`", "O''Brien \\\\ a\\nb\\tc\\0d",
		"CHAR(1 USING utf8mb4)", "15000.50", "'00123'", "'NaN'", "'2026'"} {
		if !strings.Contains(sqlText, mau) {
			t.Fatalf("SQL MySQL tidak mengandung %q:\n%s", mau, sqlText)
		}
	}
	// Deteksi tipe per kata, bukan substring.
	if tipeNumerik("point") || tipeNumerik("") || !tipeNumerik("UNSIGNED BIG INT") ||
		!tipeNumerik("double precision") || kolomTeks("mysql", "varbinary(80)") ||
		!kolomTeks("sqlite", "") || kolomTeks("mysql", "") || !kolomTeks("mysql", "enum('a','b')") {
		t.Fatal("deteksi tipe numerik/teks salah")
	}
}
