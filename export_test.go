package main

// Uji v0.2.3: ekspor streaming SEMUA baris. SQLite file asli, tabel
// 60.001 baris (di atas batas lama 50.000) dan query 12.345 baris
// (di atas batas tampilan 5.000). Statement tulis RETURNING tidak
// boleh dieksekusi ulang oleh ekspor.

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hitungBarisFile(t *testing.T, path string) (int64, string, string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var n int64
	var pertama, terakhir string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		if n == 0 {
			pertama = sc.Text()
		}
		terakhir = sc.Text()
		n++
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return n, pertama, terakhir
}

func TestKlasifikasiEksporUlang(t *testing.T) {
	aman := []string{
		"SELECT * FROM produk",
		"WITH x AS (SELECT 1) SELECT * FROM x",
		"SHOW TABLES",
		"DESCRIBE produk",
		"EXPLAIN SELECT * FROM produk",
		"PRAGMA table_info(produk)",
		"SELECT * FROM produk WHERE nama = 'delete'",
		"SELECT update_count, created_at FROM produk",
		"VALUES (1), (2)",
	}
	for _, q := range aman {
		st := splitStatements(q, "mysql")
		if len(st) != 1 || !statementEksporUlangAman(st[0]) {
			t.Errorf("harus aman diulang: %q", q)
		}
	}
	berbahaya := []string{
		"INSERT INTO produk (nama) VALUES ('x') RETURNING id",
		"UPDATE produk SET stok = 1 WHERE id = 1 RETURNING id",
		"DELETE FROM produk WHERE id = 1 RETURNING id",
		"WITH x AS (SELECT 1) DELETE FROM produk WHERE id = 1",
		"SELECT * INTO OUTFILE '/tmp/x.csv' FROM produk",
		"SELECT @x := 1",
		"SELECT @x",
		"SELECT * FROM produk FOR UPDATE",
		"SELECT * FROM produk LOCK IN SHARE MODE",
		"EXPLAIN ANALYZE SELECT * FROM produk",
		"PRAGMA journal_mode = WAL",
		"PRAGMA journal_mode(WAL)",
		"SELECT GET_LOCK('x', 1)",
		"CREATE TABLE x (id INTEGER)",
		"USE pos_contoh",
	}
	for _, q := range berbahaya {
		st := splitStatements(q, "mysql")
		if len(st) != 1 || statementEksporUlangAman(st[0]) {
			t.Errorf("TIDAK boleh diulang: %q", q)
		}
	}
}

func TestEksporStreamingSQLite(t *testing.T) {
	dir := t.TempDir()
	a := newAppDi(filepath.Join(dir, "config"))
	file := filepath.Join(dir, "besar.db")
	c, err := a.SaveConnection(ConnectionInput{Name: "Besar", Type: "sqlite", File: file})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Connect(c.ID, ""); err != nil {
		t.Fatal(err)
	}
	harusJalan(t, a, c.ID, "main", `
		CREATE TABLE besar (id INTEGER PRIMARY KEY, nama TEXT, grup INTEGER);
		WITH RECURSIVE x(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM x WHERE n < 60001)
		INSERT INTO besar SELECT n, 'baris-' || n, n % 2 FROM x;
		CREATE TABLE log (id INTEGER PRIMARY KEY, pesan TEXT);`)

	// Tampilan query tetap dibatasi 5.000, ekspor CSV semua 12.345.
	r := harusJalan(t, a, c.ID, "main",
		"SELECT id, nama FROM besar WHERE id <= 12345 ORDER BY id")
	hasil := r.Results[0]
	if !hasil.Truncated || len(hasil.Rows) != 5000 || !hasil.ExportAll {
		t.Fatalf("tampilan: truncated=%v rows=%d exportAll=%v",
			hasil.Truncated, len(hasil.Rows), hasil.ExportAll)
	}
	pathQuery := filepath.Join(dir, "hasil-query.csv")
	ekspor, err := a.eksporQueryKeFile(ExportQueryRequest{
		ConnID: c.ID, Database: hasil.Database, Statement: hasil.Statement,
		Format: "csv", Columns: []string{"id", "nama"},
	}, pathQuery)
	if err != nil || ekspor.Rows != 12345 || ekspor.Warning != "" {
		t.Fatalf("ekspor query: %+v %v", ekspor, err)
	}
	n, pertama, terakhir := hitungBarisFile(t, pathQuery)
	if n != 12346 || !strings.HasPrefix(pertama, "\xef\xbb\xbfid,nama") ||
		terakhir != "12345,baris-12345" {
		t.Fatalf("file query: baris=%d pertama=%q terakhir=%q", n, pertama, terakhir)
	}

	// JSON hasil query juga semua baris.
	pathJSON := filepath.Join(dir, "hasil-query.json")
	if ekspor, err = a.eksporQueryKeFile(ExportQueryRequest{
		ConnID: c.ID, Database: "main", Format: "json",
		Statement: "SELECT id FROM besar WHERE id <= 12345 ORDER BY id",
	}, pathJSON); err != nil || ekspor.Rows != 12345 {
		t.Fatalf("ekspor query JSON: %+v %v", ekspor, err)
	}
	if n, _, _ = hitungBarisFile(t, pathJSON); n != 12347 { // [ + baris + ]
		t.Fatalf("file JSON query: %d baris file", n)
	}

	// LIMIT pengguna dihormati: "semua" = semua hasil query itu.
	if ekspor, err = a.eksporQueryKeFile(ExportQueryRequest{
		ConnID: c.ID, Database: "main", Format: "csv",
		Statement: "SELECT id FROM besar ORDER BY id LIMIT 7",
	}, filepath.Join(dir, "limit.csv")); err != nil || ekspor.Rows != 7 {
		t.Fatalf("ekspor LIMIT: %+v %v", ekspor, err)
	}

	// Ekspor tabel CSV: semua 60.001 (batas lama 50.000 sudah tidak ada).
	pathTabel := filepath.Join(dir, "besar.csv")
	if ekspor, err = a.eksporTabelKeFile(ExportTableRequest{
		ConnID: c.ID, Database: "main", Table: "besar", Format: "csv",
		SortColumn: "id",
	}, pathTabel); err != nil || ekspor.Rows != 60001 {
		t.Fatalf("ekspor tabel: %+v %v", ekspor, err)
	}
	if n, _, terakhir = hitungBarisFile(t, pathTabel); n != 60002 ||
		terakhir != "60001,baris-60001,1" {
		t.Fatalf("file tabel: baris=%d terakhir=%q", n, terakhir)
	}

	// Filter aktif dihormati: grup=0 adalah id genap 2..60000.
	if ekspor, err = a.eksporTabelKeFile(ExportTableRequest{
		ConnID: c.ID, Database: "main", Table: "besar", Format: "csv",
		Filters: []TableFilter{{"grup", "eq", "0"}},
	}, filepath.Join(dir, "terfilter.csv")); err != nil || ekspor.Rows != 30000 {
		t.Fatalf("ekspor terfilter: %+v %v", ekspor, err)
	}

	// SQL tabel juga streaming semua baris.
	pathSQL := filepath.Join(dir, "besar.sql")
	if ekspor, err = a.eksporTabelKeFile(ExportTableRequest{
		ConnID: c.ID, Database: "main", Table: "besar", Format: "sql",
		SortColumn: "id",
	}, pathSQL); err != nil || ekspor.Rows != 60001 {
		t.Fatalf("ekspor tabel SQL: %+v %v", ekspor, err)
	}
	if n, pertama, _ = hitungBarisFile(t, pathSQL); n != 60001 ||
		!strings.HasPrefix(pertama, `INSERT INTO "besar"`) {
		t.Fatalf("file SQL: baris=%d pertama=%q", n, pertama)
	}

	// Statement tulis RETURNING: ekspor baris termuat saja, data TIDAK
	// berubah dua kali.
	r = harusJalan(t, a, c.ID, "main",
		"INSERT INTO log (pesan) VALUES ('sekali') RETURNING id, pesan")
	hasil = r.Results[0]
	if !hasil.IsQuery || hasil.ExportAll || len(hasil.Rows) != 1 {
		t.Fatalf("RETURNING: isQuery=%v exportAll=%v rows=%d",
			hasil.IsQuery, hasil.ExportAll, len(hasil.Rows))
	}
	kolom := make([]string, len(hasil.Columns))
	for i, k := range hasil.Columns {
		kolom[i] = k.Name
	}
	pathLog := filepath.Join(dir, "log.csv")
	if ekspor, err = a.eksporQueryKeFile(ExportQueryRequest{
		ConnID: c.ID, Database: "main", Statement: hasil.Statement,
		Format: "csv", Columns: kolom, Rows: hasil.Rows,
	}, pathLog); err != nil || ekspor.Rows != 1 ||
		!strings.Contains(ekspor.Warning, "tidak dijalankan ulang") {
		t.Fatalf("ekspor RETURNING: %+v %v", ekspor, err)
	}
	if v := satuNilai(t, a, c.ID, "main", "SELECT COUNT(*) FROM log"); v == nil || *v != "1" {
		t.Fatalf("INSERT RETURNING tereksekusi ulang! COUNT log=%v", v)
	}
	if n, _, terakhir = hitungBarisFile(t, pathLog); n != 2 || terakhir != "1,sekali" {
		t.Fatalf("file log: baris=%d terakhir=%q", n, terakhir)
	}

	// Gagal di tengah: file tujuan lama utuh, tidak ada sisa sementara.
	pathLama := filepath.Join(dir, "lama.csv")
	if err := os.WriteFile(pathLama, []byte("isi lama\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err = a.eksporQueryKeFile(ExportQueryRequest{
		ConnID: c.ID, Database: "main", Format: "csv",
		Statement: "SELECT * FROM tabel_sementara_yang_tidak_ada",
	}, pathLama); err == nil {
		t.Fatal("ekspor query gagal harus error")
	}
	isi, _ := os.ReadFile(pathLama)
	if string(isi) != "isi lama\n" {
		t.Fatalf("file tujuan berubah saat ekspor gagal: %q", isi)
	}
	sisa, _ := filepath.Glob(filepath.Join(dir, ".*.dbkuy-*.tmp"))
	if len(sisa) != 0 {
		t.Fatalf("file sementara tertinggal: %v", sisa)
	}

	// Menimpa file lama yang sukses tetap jalan (rename pengganti).
	if ekspor, err = a.eksporQueryKeFile(ExportQueryRequest{
		ConnID: c.ID, Database: "main", Format: "csv",
		Statement: "SELECT 1 AS satu",
	}, pathLama); err != nil || ekspor.Rows != 1 {
		t.Fatalf("timpa file lama: %+v %v", ekspor, err)
	}
	if isi, _ = os.ReadFile(pathLama); !strings.Contains(string(isi), "satu") {
		t.Fatalf("isi sesudah timpa: %q", isi)
	}
}
