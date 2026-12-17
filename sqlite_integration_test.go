package main

// Uji integrasi SQLite file asli lewat method binding App persis.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func harusJalan(t *testing.T, a *App, connID, database, sqlText string) ExecuteResponse {
	t.Helper()
	r, err := a.ExecuteSQL(ExecuteRequest{ConnID: connID, Database: database, SQL: sqlText})
	if err != nil {
		t.Fatalf("ExecuteSQL %q: %v", sqlText, err)
	}
	if r.NeedsConfirmation {
		t.Fatalf("ExecuteSQL %q minta konfirmasi tak terduga: %+v", sqlText, r.Dangers)
	}
	for _, s := range r.Results {
		if s.Error != "" {
			t.Fatalf("statement %q error: %s", s.Statement, s.Error)
		}
	}
	return r
}

func TestIntegrasiSQLite(t *testing.T) {
	dir := t.TempDir()
	a := newAppDi(filepath.Join(dir, "config"))
	file := filepath.Join(dir, "sub", "toko.db") // belum ada -> dibuat

	c, err := a.SaveConnection(ConnectionInput{Name: "Toko Uji", Type: "sqlite", File: file})
	if err != nil {
		t.Fatal(err)
	}
	if pesan, err := a.TestConnection(ConnectionInput{Name: "x", Type: "sqlite", File: file}); err != nil || !strings.Contains(pesan, "SQLite") {
		t.Fatalf("TestConnection: %q %v", pesan, err)
	}
	res, err := a.Connect(c.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Database != "main" || len(res.Databases) != 1 || res.Databases[0] != "main" {
		t.Fatalf("connect: %+v", res)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("file SQLite tidak dibuat: %v", err)
	}

	harusJalan(t, a, c.ID, "main", `
		CREATE TABLE kategori (id INTEGER PRIMARY KEY, nama TEXT NOT NULL);
		CREATE TABLE produk (
			id INTEGER PRIMARY KEY, nama TEXT NOT NULL,
			kategori_id INTEGER REFERENCES kategori(id),
			harga NUMERIC, stok INTEGER DEFAULT 0, foto BLOB, catatan TEXT);
		CREATE INDEX idx_produk_nama ON produk(nama);
		CREATE VIEW produk_mahal AS SELECT id, nama, harga FROM produk WHERE harga > 10000;
		INSERT INTO kategori VALUES (1,'Minuman'),(2,'Makanan');
		INSERT INTO produk (id,nama,kategori_id,harga,stok,catatan) VALUES
			(1,'Kopi; Tubruk',1,15000.50,7,NULL),
			(2,'Teh',1,5000,20,'laris'),
			(3,'Roti',2,12000,3,NULL),
			(4,'Susu',1,9000,11,NULL),
			(5,'Mie',2,3500,50,NULL);
		UPDATE produk SET foto = X'00FF10' WHERE id = 2;`)

	skema, err := a.GetSchema(c.ID, "main")
	if err != nil {
		t.Fatal(err)
	}
	if len(skema.Tables) != 3 {
		t.Fatalf("skema tabel=%d %+v", len(skema.Tables), skema.Tables)
	}
	produk, err := cariTabel(skema, "produk")
	if err != nil || produk.RowEstimate != 5 || len(produk.Columns) != 7 ||
		!produk.Columns[0].PK || produk.Columns[0].PKPos != 1 || produk.Columns[1].Nullable {
		t.Fatalf("produk skema: %+v %v", produk, err)
	}
	if v, _ := cariTabel(skema, "produk_mahal"); v.Kind != "view" {
		t.Fatalf("view: %+v", v)
	}

	data, err := a.GetTableData(TableDataRequest{ConnID: c.ID, Database: "main",
		Table: "produk", Page: 2, PageSize: 2, SortColumn: "harga", SortDir: "desc"})
	if err != nil {
		t.Fatal(err)
	}
	if data.Total != 5 || len(data.Rows) != 2 || *data.Rows[0][1] != "Susu" {
		t.Fatalf("data halaman 2 urut harga desc: total=%d rows=%v", data.Total, data.Rows)
	}
	if _, err := a.GetTableData(TableDataRequest{ConnID: c.ID, Table: "produk",
		SortColumn: "harga; DROP TABLE produk"}); err == nil {
		t.Fatal("sort kolom liar harus ditolak")
	}
	semua, _ := a.GetTableData(TableDataRequest{ConnID: c.ID, Table: "produk", SortColumn: "id"})
	if semua.Rows[0][6] != nil {
		t.Fatalf("NULL harus null, dapat %v", *semua.Rows[0][6])
	}
	if got := *semua.Rows[1][5]; got != "<BLOB 3 byte>" {
		t.Fatalf("BLOB: %q", got)
	}

	st, err := a.GetStructure(c.ID, "main", "produk")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(st.DDL, "CREATE TABLE produk") || len(st.ForeignKeys) != 1 ||
		st.ForeignKeys[0].RefTable != "kategori" || len(st.Indexes) != 1 ||
		st.Indexes[0].Name != "idx_produk_nama" {
		t.Fatalf("struktur: %+v", st)
	}

	r := harusJalan(t, a, c.ID, "main",
		"SELECT nama FROM produk WHERE id=1; SELECT COUNT(*) AS n FROM kategori;")
	if len(r.Results) != 2 || *r.Results[0].Rows[0][0] != "Kopi; Tubruk" ||
		*r.Results[1].Rows[0][0] != "2" || !r.Results[0].IsQuery {
		t.Fatalf("multi query: %+v", r.Results)
	}
	// Error asli per statement, berhenti di error pertama.
	r, err = a.ExecuteSQL(ExecuteRequest{ConnID: c.ID, SQL: "SELECT * FROM tidak_ada; SELECT 1;"})
	if err != nil || len(r.Results) != 1 || !strings.Contains(r.Results[0].Error, "tidak_ada") {
		t.Fatalf("error asli: %+v %v", r, err)
	}

	// Edit sel ber-PK (termasuk jadi NULL).
	baru := "Kopi Tubruk Premium"
	n, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Database: "main", Table: "produk",
		Changes: []EditChange{
			{PK: map[string]string{"id": "1"}, Column: "nama", Value: &baru},
			{PK: map[string]string{"id": "2"}, Column: "catatan", Value: nil},
		}})
	if err != nil || n != 2 {
		t.Fatalf("SaveEdits n=%d err=%v", n, err)
	}
	r = harusJalan(t, a, c.ID, "main", "SELECT nama FROM produk WHERE id=1")
	if *r.Results[0].Rows[0][0] != baru {
		t.Fatalf("edit tidak tersimpan: %+v", r.Results[0].Rows)
	}
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: c.ID, Table: "produk",
		Changes: []EditChange{{PK: map[string]string{"nama": "Teh"}, Column: "stok", Value: &baru}}}); err == nil {
		t.Fatal("PK palsu harus ditolak backend")
	}

	// Berbahaya tanpa konfirmasi: NOL statement jalan, termasuk INSERT
	// aman sebelumnya dalam batch yang sama.
	r, err = a.ExecuteSQL(ExecuteRequest{ConnID: c.ID, SQL: "INSERT INTO kategori VALUES (9,'Hantu'); DELETE FROM produk;"})
	if err != nil || !r.NeedsConfirmation || len(r.Dangers) != 1 || len(r.Results) != 0 {
		t.Fatalf("berbahaya: %+v %v", r, err)
	}
	r = harusJalan(t, a, c.ID, "main",
		"SELECT (SELECT COUNT(*) FROM produk), (SELECT COUNT(*) FROM kategori)")
	if *r.Results[0].Rows[0][0] != "5" || *r.Results[0].Rows[0][1] != "2" {
		t.Fatalf("data harus utuh sesudah penolakan: %v %v",
			*r.Results[0].Rows[0][0], *r.Results[0].Rows[0][1])
	}
	// Dengan konfirmasi jalan.
	r, err = a.ExecuteSQL(ExecuteRequest{ConnID: c.ID, SQL: "DELETE FROM produk WHERE 1=1",
		ConfirmedDanger: true})
	if err != nil || r.NeedsConfirmation || r.Results[0].RowsAffected != 5 {
		t.Fatalf("konfirmasi: %+v %v", r, err)
	}

	if len(a.ListHistory()) == 0 {
		t.Fatal("riwayat kosong")
	}
	if err := a.SaveTheme("light"); err != nil || a.Bootstrap().Theme != "light" {
		t.Fatalf("tema: %v", err)
	}

	// Read-only: koneksi kedua ke file yang sama.
	ro, err := a.SaveConnection(ConnectionInput{Name: "RO", Type: "sqlite", File: file, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Connect(ro.ID, ""); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"INSERT INTO kategori VALUES (3,'X')",
		"DELETE FROM kategori WHERE id=1",
		"WITH x AS (SELECT 1) DELETE FROM kategori WHERE id=1",
		"CREATE TABLE jahat (id INTEGER)",
		"SELECT 1; DROP TABLE kategori",
	} {
		if _, err := a.ExecuteSQL(ExecuteRequest{ConnID: ro.ID, SQL: q, ConfirmedDanger: true}); err == nil {
			t.Errorf("read-only harus menolak %q", q)
		}
	}
	harusJalan(t, a, ro.ID, "main", "SELECT COUNT(*) FROM kategori")
	if _, err := a.SaveEdits(SaveEditsRequest{ConnID: ro.ID, Table: "kategori",
		Changes: []EditChange{{PK: map[string]string{"id": "1"}, Column: "nama", Value: &baru}}}); err == nil {
		t.Fatal("read-only SaveEdits harus ditolak")
	}

	// Password MySQL tidak pernah masuk connections.json. Nilai sentinel
	// dibuat saat runtime, bukan kredensial dan tidak ditulis di source.
	kataSandiUji := t.TempDir()
	if _, err := a.SaveConnection(ConnectionInput{Name: "My", Type: "mysql",
		Host: "127.0.0.1", Port: 3306, User: "root", Password: kataSandiUji}); err != nil {
		t.Fatal(err)
	}
	isi, err := os.ReadFile(filepath.Join(dir, "config", "connections.json"))
	if err != nil || strings.Contains(string(isi), kataSandiUji) ||
		strings.Contains(string(isi), `"password"`) {
		t.Fatalf("password bocor ke connections.json: %s", isi)
	}
	// Ekspor baris termuat: CSV/JSON streaming ke file (dialog asli
	// butuh jendela, tidak diuji di sini).
	satu := "a,b"
	pathCSV := filepath.Join(dir, "ekspor.csv")
	if _, err := a.tulisBarisTermuat(ExportRequest{Format: "csv",
		Columns: []string{"x", "y"}, Rows: [][]*string{{&satu, nil}}}, pathCSV); err != nil {
		t.Fatal(err)
	}
	csvB, _ := os.ReadFile(pathCSV)
	if !strings.Contains(string(csvB), `"a,b",`) {
		t.Fatalf("csv: %q", csvB)
	}
	pathJSON := filepath.Join(dir, "ekspor.json")
	if _, err := a.tulisBarisTermuat(ExportRequest{Format: "json",
		Columns: []string{"x", "y"}, Rows: [][]*string{{&satu, nil}}}, pathJSON); err != nil {
		t.Fatal(err)
	}
	jsonB, _ := os.ReadFile(pathJSON)
	if !strings.Contains(string(jsonB), `"y": null`) {
		t.Fatalf("json: %q", jsonB)
	}
}
