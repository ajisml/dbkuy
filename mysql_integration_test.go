package main

// Uji integrasi MySQL/MariaDB ASLI. Dilewati kecuali DBKUY_TEST_DB_PORT
// diisi (MariaDB uji lokal terisolasi di 127.0.0.1, root tanpa password). HANYA menyentuh database sekali pakai dbkuy_test_* yang
// dibuat dan di-DROP test ini sendiri; database lain tidak disentuh.
//
//	DBKUY_TEST_DB_PORT=3307 go test -run TestIntegrasiMySQL -v

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestIntegrasiMySQL(t *testing.T) {
	portStr := os.Getenv("DBKUY_TEST_DB_PORT")
	if portStr == "" {
		t.Skip("DBKUY_TEST_DB_PORT tidak diisi — uji MySQL asli dilewati")
	}
	port, _ := strconv.Atoi(portStr)
	namaDB := fmt.Sprintf("dbkuy_test_%d_%d", os.Getpid(), time.Now().Unix()%1000000)
	a := newAppDi(filepath.Join(t.TempDir(), "config"))

	c, err := a.SaveConnection(ConnectionInput{Name: "MariaDB Uji", Type: "mysql",
		Host: "127.0.0.1", Port: port, User: "root"})
	if err != nil {
		t.Fatal(err)
	}
	if pesan, err := a.TestConnection(ConnectionInput{ID: c.ID, Name: "MariaDB Uji",
		Type: "mysql", Host: "127.0.0.1", Port: port, User: "root"}); err != nil {
		t.Fatalf("TestConnection: %q %v", pesan, err)
	} else {
		t.Logf("TestConnection: %s", pesan)
	}
	res, err := a.Connect(c.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("server: %s; database awal: %s", res.ServerVersion, res.Database)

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
			kategori_id INT, harga DECIMAL(12,2), stok INT DEFAULT 0,
			dibuat DATETIME, catatan VARCHAR(80) NULL,
			KEY idx_produk_nama (nama),
			CONSTRAINT fk_produk_kategori FOREIGN KEY (kategori_id) REFERENCES kategori(id)
		) ENGINE=InnoDB;
		CREATE VIEW produk_mahal AS SELECT id, nama, harga FROM produk WHERE harga > 10000;
		INSERT INTO kategori VALUES (1,'Minuman'),(2,'Makanan');
		INSERT INTO produk (id,nama,kategori_id,harga,stok,dibuat,catatan) VALUES
			(1,'Kopi; Tubruk',1,15000.50,7,'2026-12-12 08:30:00',NULL),
			(2,'Teh',1,5000.00,20,'2026-12-12 09:00:00','laris'),
			(3,'Roti',2,12000.00,3,NULL,NULL);`)

	dbs, err := a.ListDatabases(c.ID)
	if err != nil || !mengandung(dbs, namaDB) {
		t.Fatalf("ListDatabases: %v %v", dbs, err)
	}
	skema, err := a.GetSchema(c.ID, namaDB)
	if err != nil {
		t.Fatal(err)
	}
	produk, err := cariTabel(skema, "produk")
	if err != nil || len(produk.Columns) != 7 || !produk.Columns[0].PK ||
		produk.Columns[0].PKPos != 1 || produk.Columns[1].Nullable ||
		!strings.Contains(produk.Columns[3].Type, "decimal") ||
		!strings.Contains(produk.Columns[0].Extra, "auto_increment") {
		t.Fatalf("skema produk: %+v %v", produk, err)
	}
	if v, _ := cariTabel(skema, "produk_mahal"); v.Kind != "view" {
		t.Fatalf("view: %+v", v)
	}
	t.Logf("rowEstimate produk (information_schema): %d", produk.RowEstimate)

	data, err := a.GetTableData(TableDataRequest{ConnID: c.ID, Database: namaDB,
		Table: "produk", Page: 1, PageSize: 2, SortColumn: "harga", SortDir: "desc"})
	if err != nil {
		t.Fatal(err)
	}
	if data.Total != 3 || len(data.Rows) != 2 || *data.Rows[0][1] != "Kopi; Tubruk" ||
		*data.Rows[0][3] != "15000.50" || data.Rows[0][6] != nil ||
		!strings.Contains(*data.Rows[0][5], "2026-12-12 08:30:00") {
		t.Fatalf("data: total=%d baris0=%v", data.Total, deref(data.Rows[0]))
	}

	st, err := a.GetStructure(c.ID, namaDB, "produk")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(st.DDL, "CREATE TABLE") || len(st.ForeignKeys) != 1 ||
		st.ForeignKeys[0].RefTable != "kategori" || len(st.Indexes) < 2 {
		t.Fatalf("struktur: %+v", st)
	}

	baru := "Kopi Tubruk Premium"
	n, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Database: namaDB, Table: "produk",
		Changes: []EditChange{{PK: map[string]string{"id": "1"}, Column: "nama", Value: &baru}}})
	if err != nil || n != 1 {
		t.Fatalf("SaveEdits n=%d err=%v", n, err)
	}

	// Validator backend di server asli, termasuk komentar kondisional
	// yang benar-benar dieksekusi MySQL.
	for _, q := range []string{
		"INSERT INTO kategori VALUES (9,'Hantu'); DELETE FROM produk;",
		"/*! DELETE FROM produk */;",
		"/*!40101 UPDATE produk SET stok=0 */;",
		"DELETE FROM produk WHERE 1=1;",
		"UPDATE produk SET stok=0 LIMIT 10;",
	} {
		r, err := a.ExecuteSQL(ExecuteRequest{ConnID: c.ID, Database: namaDB, SQL: q})
		if err != nil || !r.NeedsConfirmation || len(r.Results) != 0 {
			t.Errorf("harus minta konfirmasi %q: %+v %v", q, r, err)
		}
	}
	r := harusJalan(t, a, c.ID, namaDB,
		"SELECT (SELECT COUNT(*) FROM produk), (SELECT COUNT(*) FROM kategori), (SELECT stok FROM produk WHERE id=1)")
	if *r.Results[0].Rows[0][0] != "3" || *r.Results[0].Rows[0][1] != "2" || *r.Results[0].Rows[0][2] != "7" {
		t.Fatalf("data harus utuh: %v", deref(r.Results[0].Rows[0]))
	}

	// Error asli server.
	r, err = a.ExecuteSQL(ExecuteRequest{ConnID: c.ID, Database: namaDB,
		SQL: "SELECT * FROM tabel_tidak_ada_xyz;"})
	if err != nil || len(r.Results) != 1 || r.Results[0].Error == "" {
		t.Fatalf("error asli: %+v %v", r, err)
	}
	t.Logf("error asli server: %s", r.Results[0].Error)

	// Read-only menolak tulis termasuk komentar kondisional.
	ro, err := a.SaveConnection(ConnectionInput{Name: "RO MySQL", Type: "mysql",
		Host: "127.0.0.1", Port: port, User: "root", Database: namaDB, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Connect(ro.ID, ""); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"DELETE FROM produk WHERE id=1", "/*! DELETE FROM produk */",
		"INSERT INTO kategori VALUES (3,'X')"} {
		if _, err := a.ExecuteSQL(ExecuteRequest{ConnID: ro.ID, Database: namaDB,
			SQL: q, ConfirmedDanger: true}); err == nil {
			t.Errorf("read-only harus menolak %q", q)
		}
	}
	harusJalan(t, a, ro.ID, namaDB, "SHOW TABLES")
	_ = a.Disconnect(ro.ID)
}

func mengandung(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func deref(row []*string) []string {
	out := make([]string, len(row))
	for i, v := range row {
		if v == nil {
			out[i] = "<null>"
		} else {
			out[i] = *v
		}
	}
	return out
}
