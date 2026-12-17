package main

// Uji v0.2.0 melawan MySQL/MariaDB ASLI, pola sama dengan
// mysql_integration_test.go: dilewati kecuali DBKUY_TEST_DB_PORT diisi,
// hanya menyentuh database sekali pakai dbkuy_test_* milik test ini.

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

func TestFiturMySQLV02(t *testing.T) {
	portStr := os.Getenv("DBKUY_TEST_DB_PORT")
	if portStr == "" {
		t.Skip("DBKUY_TEST_DB_PORT tidak diisi — uji MySQL asli dilewati")
	}
	port, _ := strconv.Atoi(portStr)
	namaDB := fmt.Sprintf("dbkuy_test_%d_%d", os.Getpid(), time.Now().Unix()%1000000)
	dir := t.TempDir()
	a := newAppDi(filepath.Join(dir, "config"))
	c, err := a.SaveConnection(ConnectionInput{Name: "MariaDB Uji", Type: "mysql",
		Host: "127.0.0.1", Port: port, User: "root"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Connect(c.ID, ""); err != nil {
		t.Fatal(err)
	}
	harusJalan(t, a, c.ID, "", "CREATE DATABASE `"+namaDB+"`")
	t.Cleanup(func() {
		r, err := a.ExecuteSQL(ExecuteRequest{ConnID: c.ID,
			SQL: "DROP DATABASE `" + namaDB + "`", ConfirmedDanger: true})
		if err != nil || (len(r.Results) > 0 && r.Results[0].Error != "") {
			t.Logf("peringatan: DROP %s gagal: %v %+v", namaDB, err, r)
		}
		_ = a.Disconnect(c.ID)
	})
	harusJalan(t, a, c.ID, namaDB, `
		CREATE TABLE kategori (id INT PRIMARY KEY, nama VARCHAR(60) NOT NULL) ENGINE=InnoDB;
		CREATE TABLE produk (
			id INT PRIMARY KEY AUTO_INCREMENT, nama VARCHAR(80) NOT NULL,
			kategori_id INT, harga DECIMAL(12,2), stok INT DEFAULT 7,
			dibuat DATETIME, catatan VARCHAR(80) NULL,
			CONSTRAINT fk_produk_kategori FOREIGN KEY (kategori_id) REFERENCES kategori(id)
		) ENGINE=InnoDB;
		CREATE TABLE log_tanpa_pk (pesan VARCHAR(80), n INT) ENGINE=InnoDB;
		CREATE VIEW produk_mahal AS SELECT id, nama, harga FROM produk WHERE harga > 10000;
		INSERT INTO kategori VALUES (1,'Minuman'),(2,'Makanan');
		INSERT INTO produk (id,nama,kategori_id,harga,stok,dibuat,catatan) VALUES
			(1,'Kopi Tubruk',1,15000.50,7,'2026-12-12 08:30:00',NULL),
			(2,'100% Asli',1,5000.00,20,NULL,'laris kopi'),
			(3,'a_b',2,12000.00,3,NULL,NULL),
			(4,'aXb',2,9000.00,11,NULL,'kopi sachet'),
			(5,'O''Brien',1,3500.00,50,NULL,NULL),
			(6,'x'' OR 1=1 --',2,12345.00,1,NULL,'biasa'),
			(7,'C:\\kopi',1,8000.00,2,NULL,NULL);
		INSERT INTO log_tanpa_pk VALUES ('kopi di log',1),('lain',2);`)
	// Badan satu statement (splitter belum mendukung DELIMITER).
	harusJalan(t, a, c.ID, namaDB,
		"CREATE TRIGGER trg_produk BEFORE INSERT ON produk FOR EACH ROW SET NEW.stok = COALESCE(NEW.stok, 7)")
	harusJalan(t, a, c.ID, namaDB,
		"CREATE PROCEDURE hitung_produk() SELECT COUNT(*) FROM produk")
	harusJalan(t, a, c.ID, namaDB,
		"CREATE FUNCTION ganda(x INT) RETURNS INT DETERMINISTIC RETURN x * 2")

	dataFilter := func(filters ...TableFilter) TableData {
		t.Helper()
		d, err := a.GetTableData(TableDataRequest{ConnID: c.ID, Database: namaDB,
			Table: "produk", SortColumn: "id", Filters: filters})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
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
	if d := dataFilter(TableFilter{"harga", "gt", "8000"}, TableFilter{"catatan", "isnull", ""}); d.Total != 2 {
		t.Fatalf("AND gt+isnull: total=%d", d.Total)
	}
	d, err := a.GetTableData(TableDataRequest{ConnID: c.ID, Database: namaDB, Table: "produk",
		Page: 2, PageSize: 3, SortColumn: "id",
		Filters: []TableFilter{{"kategori_id", "eq", "1"}}})
	if err != nil || d.Total != 4 || len(d.Rows) != 1 || *d.Rows[0][0] != "7" {
		t.Fatalf("halaman terfilter: total=%d %v", d.Total, err)
	}
	if _, err := a.GetTableData(TableDataRequest{ConnID: c.ID, Database: namaDB, Table: "produk",
		Filters: []TableFilter{{"nama` = `x", "eq", "x"}}}); err == nil {
		t.Fatal("kolom filter palsu harus ditolak")
	}

	st, err := a.GetColumnStats(ColumnStatsRequest{ConnID: c.ID, Database: namaDB,
		Table: "produk", Column: "harga",
		Filters: []TableFilter{{"kategori_id", "eq", "1"}}})
	if err != nil || !st.Numeric || st.Total != 4 || st.Empty != 0 || st.Unique != 4 {
		t.Fatalf("statistik harga: %+v %v", st, err)
	}
	angkaSama(t, st.Min, 3500, "min harga")
	angkaSama(t, st.Max, 15000.5, "max harga")
	angkaSama(t, st.Sum, 31500.5, "sum harga")
	angkaSama(t, st.Avg, 7875.125, "avg harga")
	st, err = a.GetColumnStats(ColumnStatsRequest{ConnID: c.ID, Database: namaDB,
		Table: "produk", Column: "catatan"})
	if err != nil || st.Numeric || st.Total != 7 || st.Empty != 4 || st.Unique != 3 ||
		st.Avg != nil || st.Sum != nil {
		t.Fatalf("statistik teks: %+v %v", st, err)
	}

	hasil, err := a.SearchData(SearchDataRequest{ConnID: c.ID, Database: namaDB, Keyword: "kopi"})
	if err != nil {
		t.Fatal(err)
	}
	kena := map[string]int64{}
	for _, h := range hasil.Hits {
		kena[h.Table+"."+h.Column] = h.Count
	}
	if kena["produk.nama"] != 2 || kena["produk.catatan"] != 2 ||
		kena["log_tanpa_pk.pesan"] != 1 || kena["produk_mahal.nama"] != 1 ||
		hasil.TablesSearched != 4 || hasil.TablesSkipped != 0 || hasil.Truncated {
		t.Fatalf("pencarian kopi: %v %+v", kena, hasil)
	}
	if hasil, err = a.SearchData(SearchDataRequest{ConnID: c.ID, Database: namaDB, Keyword: "%"}); err != nil ||
		len(hasil.Hits) != 1 || hasil.Hits[0].Count != 1 {
		t.Fatalf("pencarian %% harus literal: %+v %v", hasil, err)
	}

	erd, err := a.GetERD(c.ID, namaDB)
	if err != nil {
		t.Fatal(err)
	}
	var produkERD *ERDTable
	for i := range erd.Tables {
		if erd.Tables[i].Name == "produk" {
			produkERD = &erd.Tables[i]
		}
	}
	if produkERD == nil || len(produkERD.ForeignKeys) != 1 ||
		produkERD.ForeignKeys[0].Name != "fk_produk_kategori" ||
		produkERD.ForeignKeys[0].RefTable != "kategori" ||
		produkERD.ForeignKeys[0].RefColumn != "id" {
		t.Fatalf("ERD: %+v", erd.Tables)
	}
	skema, err := a.GetSchema(c.ID, namaDB)
	if err != nil {
		t.Fatal(err)
	}
	objek := map[string]SchemaObject{}
	for _, o := range skema.Objects {
		objek[o.Kind+"/"+o.Name] = o
	}
	if objek["trigger/trg_produk"].Table != "produk" ||
		objek["procedure/hitung_produk"].Name == "" ||
		objek["function/ganda"].Name == "" {
		t.Fatalf("objek skema: %+v", skema.Objects)
	}
	for kind, nama := range map[string]string{
		"trigger": "trg_produk", "procedure": "hitung_produk", "function": "ganda"} {
		ddl, err := a.GetObjectDDL(c.ID, namaDB, kind, nama)
		if err != nil || !strings.Contains(ddl, nama) ||
			!strings.Contains(strings.ToUpper(ddl), "CREATE") {
			t.Fatalf("DDL %s %s: %q %v", kind, nama, ddl, err)
		}
		t.Logf("DDL %s: %.120s", kind, ddl)
	}
	if _, err := a.GetObjectDDL(c.ID, namaDB, "procedure", "hitung_produk`; DROP TABLE produk"); err == nil {
		t.Fatal("nama objek liar harus ditolak")
	}

	// Ekspor tabel terfilter streaming + roundtrip escaping MySQL asli.
	pathEkspor := filepath.Join(t.TempDir(), "produk.sql")
	ekspor, err := a.eksporTabelKeFile(ExportTableRequest{ConnID: c.ID, Database: namaDB,
		Table: "produk", Format: "sql", SortColumn: "id",
		Filters: []TableFilter{{"kategori_id", "eq", "2"}}}, pathEkspor)
	if err != nil || ekspor.Rows != 3 {
		t.Fatalf("ekspor terfilter: %+v %v", ekspor, err)
	}
	isiB, _ := os.ReadFile(pathEkspor)
	if !strings.Contains(string(isiB), "INSERT INTO `produk`") ||
		!strings.Contains(string(isiB), "12000.00") {
		t.Fatalf("isi ekspor SQL:\n%s", isiB)
	}
	harusJalan(t, a, c.ID, namaDB, `CREATE TABLE salinan (
		id INT, nama VARCHAR(200), harga DECIMAL(12,2), kode VARCHAR(20),
		dibuat DATETIME, catatan VARCHAR(200)) ENGINE=InnoDB`)
	namaJahat := "O'Brien \\ jalur\nbaris\tkedua"
	namaKontrol := "nol\x00satu\x01"
	sqlText, err := a.BuildInsertSQL(ExportRequest{ConnID: c.ID, Table: "salinan",
		Columns:     []string{"id", "nama", "harga", "kode", "dibuat", "catatan"},
		ColumnTypes: []string{"int", "varchar(200)", "decimal(12,2)", "varchar(20)", "datetime", "varchar(200)"},
		Rows: [][]*string{
			{sp("1"), sp(namaJahat), sp("15000.50"), sp("00123"), sp("2026-12-12 08:30:00"), sp("<BLOB 3 byte>")},
			{sp("2"), sp(namaKontrol), sp("2.50"), sp("5"), nil, sp("x")},
		}})
	if err != nil {
		t.Fatal(err)
	}
	harusJalan(t, a, c.ID, namaDB, sqlText)
	nilaiSama(t, satuNilai(t, a, c.ID, namaDB, "SELECT nama FROM salinan WHERE id=1"), namaJahat, "roundtrip nama")
	nilaiSama(t, satuNilai(t, a, c.ID, namaDB, "SELECT kode FROM salinan WHERE id=1"), "00123", "kode teks")
	if v := satuNilai(t, a, c.ID, namaDB, "SELECT catatan FROM salinan WHERE id=1"); v != nil {
		t.Fatal("BLOB harus NULL")
	}
	nilaiSama(t, satuNilai(t, a, c.ID, namaDB, "SELECT HEX(nama) FROM salinan WHERE id=2"),
		strings.ToUpper(hex.EncodeToString([]byte(namaKontrol))), "roundtrip kontrol/NUL")

	// Satu transaksi: hapus + edit + insert PK sama + auto-increment.
	n, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Database: namaDB, Table: "produk",
		Deletes: []map[string]string{{"id": "6"}},
		Changes: []EditChange{{PK: map[string]string{"id": "5"}, Column: "stok", Value: sp("99")}},
		Inserts: []map[string]*string{
			{"id": sp("6"), "nama": sp("Pengganti"), "kategori_id": sp("2"), "harga": sp("1000"), "catatan": nil},
			{"nama": sp("Tanpa ID"), "kategori_id": sp("1")},
		}})
	if err != nil || n != 4 {
		t.Fatalf("SaveEdits gabungan n=%d err=%v", n, err)
	}
	nilaiSama(t, satuNilai(t, a, c.ID, namaDB,
		"SELECT CONCAT(nama,'/',stok) FROM produk WHERE id=6"), "Pengganti/7", "insert+default")
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Database: namaDB, Table: "produk",
		Changes: []EditChange{{PK: map[string]string{"id": "5"}, Column: "stok", Value: sp("1")}},
		Inserts: []map[string]*string{{"id": sp("6"), "nama": sp("Ganda")}}}); err == nil {
		t.Fatal("PK ganda harus gagal")
	}
	nilaiSama(t, satuNilai(t, a, c.ID, namaDB, "SELECT stok FROM produk WHERE id=5"), "99", "rollback update")
	if n, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Database: namaDB, Table: "log_tanpa_pk",
		Inserts: []map[string]*string{{"pesan": sp("baru"), "n": sp("9")}}}); err != nil || n != 1 {
		t.Fatalf("insert tanpa PK: n=%d %v", n, err)
	}
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Database: namaDB, Table: "log_tanpa_pk",
		Deletes: []map[string]string{{"n": "9"}}}); err == nil {
		t.Fatal("delete tanpa PK harus ditolak")
	}
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Database: namaDB, Table: "produk_mahal",
		Inserts: []map[string]*string{{"id": sp("1")}}}); err == nil {
		t.Fatal("view harus ditolak")
	}

	if n, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Database: namaDB, Table: "log_tanpa_pk",
		Inserts: []map[string]*string{{}}}); err != nil || n != 1 {
		t.Fatalf("insert semua default MySQL: n=%d %v", n, err)
	}

	// Impor CSV sukses + gagal rollback + mapping ganda.
	harusJalan(t, a, c.ID, namaDB, `CREATE TABLE impor (
		id INT PRIMARY KEY, nama VARCHAR(80) NOT NULL, catatan VARCHAR(80)) ENGINE=InnoDB`)
	csvPath := filepath.Join(dir, "impor.csv")
	_ = os.WriteFile(csvPath, []byte("\xef\xbb\xbfid,nama,abaikan,catatan\n"+
		"1,\"Kopi, Tubruk\",x,laris\n2,Teh,x,\n3,Roti,x\n"), 0o644)
	n, err = a.ImportCSV(ImportCSVRequest{ConnID: c.ID, Database: namaDB, Table: "impor",
		Path: csvPath, HasHeader: true, Mapping: []string{"id", "nama", "", "catatan"}})
	if err != nil || n != 3 {
		t.Fatalf("impor CSV n=%d %v", n, err)
	}
	nilaiSama(t, satuNilai(t, a, c.ID, namaDB, "SELECT nama FROM impor WHERE id=1"), "Kopi, Tubruk", "CSV berkutip")
	if v := satuNilai(t, a, c.ID, namaDB, "SELECT catatan FROM impor WHERE id=3"); v != nil {
		t.Fatal("sel hilang harus NULL")
	}
	gagal := filepath.Join(dir, "gagal.csv")
	_ = os.WriteFile(gagal, []byte("id,nama,abaikan,catatan\n4,Baru,,ok\n1,Ganda,,x\n"), 0o644)
	if _, err := a.ImportCSV(ImportCSVRequest{ConnID: c.ID, Database: namaDB, Table: "impor",
		Path: gagal, HasHeader: true, Mapping: []string{"id", "nama", "", "catatan"}}); err == nil {
		t.Fatal("impor PK ganda harus gagal")
	}
	nilaiSama(t, satuNilai(t, a, c.ID, namaDB, "SELECT COUNT(*) FROM impor WHERE id=4"), "0", "rollback impor")
	if _, err := a.ImportCSV(ImportCSVRequest{ConnID: c.ID, Database: namaDB, Table: "impor",
		Path: csvPath, HasHeader: true, Mapping: []string{"id", "nama", "nama", "catatan"}}); err == nil {
		t.Fatal("mapping ganda harus ditolak")
	}

	ro, err := a.SaveConnection(ConnectionInput{Name: "RO MySQL", Type: "mysql",
		Host: "127.0.0.1", Port: port, User: "root", Database: namaDB, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Connect(ro.ID, ""); err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect(ro.ID)
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: ro.ID, Database: namaDB, Table: "produk",
		Inserts: []map[string]*string{{"nama": sp("x")}}}); err == nil {
		t.Fatal("read-only insert harus ditolak")
	}
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: ro.ID, Database: namaDB, Table: "produk",
		Deletes: []map[string]string{{"id": "1"}}}); err == nil {
		t.Fatal("read-only delete harus ditolak")
	}
	if _, err := a.ImportCSV(ImportCSVRequest{ConnID: ro.ID, Database: namaDB, Table: "impor",
		Path: csvPath, HasHeader: true, Mapping: []string{"id", "nama", "", "catatan"}}); err == nil {
		t.Fatal("read-only impor harus ditolak")
	}
}
