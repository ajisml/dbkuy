package main

import (
	"strings"
	"testing"
)

func bahayaDari(t *testing.T, sqlText, dialect string) []Danger {
	t.Helper()
	var out []Danger
	for _, st := range splitStatements(sqlText, dialect) {
		if d := nilaiBahaya(st); d != nil {
			out = append(out, *d)
		}
	}
	return out
}

func TestValidatorBerbahaya(t *testing.T) {
	kena := []struct {
		nama, sql, kind, tabel, pesanAda string
	}{
		{"delete tanpa where", "DELETE FROM produk;", "delete_no_where", "produk", "Semua baris"},
		{"update tanpa where", "UPDATE produk SET harga = 0;", "update_no_where", "produk", "berubah"},
		{"where hanya subquery", "UPDATE produk SET harga = (SELECT total FROM transaksi WHERE transaksi.id = 1);", "update_no_where", "produk", ""},
		{"delete where subquery saja", "DELETE FROM produk USING (SELECT id FROM x WHERE id=1) y;", "delete_no_where", "produk", ""},
		{"where 1=1", "DELETE FROM produk WHERE 1=1;", "where_always_true", "produk", "selalu benar"},
		{"where 1 = 1 spasi", "DELETE FROM produk WHERE 1 = 1;", "where_always_true", "produk", ""},
		{"where (1=1) kurung", "DELETE FROM produk WHERE (1=1);", "where_always_true", "produk", ""},
		{"where 1", "DELETE FROM produk WHERE 1;", "where_always_true", "produk", ""},
		{"where TRUE", "UPDATE produk SET stok=0 WHERE TRUE;", "where_always_true", "produk", ""},
		{"where true kecil", "UPDATE produk SET stok=0 WHERE true;", "where_always_true", "produk", ""},
		{"where 1=1 OR id", "DELETE FROM produk WHERE 1=1 OR id=3;", "where_always_true", "produk", ""},
		{"where komentar baris", "DELETE FROM produk -- WHERE id = 1\n;", "delete_no_where", "produk", ""},
		{"where komentar blok", "DELETE FROM produk /* WHERE id = 1 */;", "delete_no_where", "produk", ""},
		{"where komentar pagar", "DELETE FROM produk # WHERE id=1\n;", "delete_no_where", "produk", ""},
		{"where+titik koma di string", "UPDATE produk SET nama = 'WHERE id = 1; DROP TABLE kategori';", "update_no_where", "produk", ""},
		{"typo WERE", "DELETE FROM produk WERE id = 1;", "delete_no_where", "produk", ""},
		{"backtick limit 10", "DELETE FROM `produk` LIMIT 10;", "delete_no_where", "produk", "Hingga 10 baris"},
		{"update limit", "UPDATE produk SET stok=0 LIMIT 10;", "update_no_where", "produk", "tidak ditentukan"},
		{"alias", "DELETE FROM produk p;", "delete_no_where", "produk", ""},
		{"multi-table", "DELETE p FROM produk p JOIN kategori k ON k.id=p.kategori_id;", "delete_no_where", "produk", ""},
		{"db.tabel", "DELETE FROM toko.produk;", "delete_no_where", "produk", ""},
		{"drop table", "DROP TABLE produk;", "drop", "produk", "permanen"},
		{"drop if exists", "DROP TABLE IF EXISTS produk;", "drop", "produk", ""},
		{"drop database", "DROP DATABASE pos_contoh;", "drop", "pos_contoh", "semua tabel"},
		{"truncate", "TRUNCATE TABLE transaksi;", "truncate", "transaksi", ""},
		{"truncate tanpa TABLE", "TRUNCATE transaksi;", "truncate", "transaksi", ""},
		{"with delete", "WITH lama AS (SELECT id FROM produk WHERE stok=0) DELETE FROM produk;", "delete_no_where", "produk", ""},
		{"with update", "WITH x AS (SELECT 1) UPDATE produk SET stok=0;", "update_no_where", "produk", ""},
		{"kondisional mysql delete", "/*! DELETE FROM produk */;", "delete_no_where", "produk", ""},
		{"kondisional versi update", "/*!40101 UPDATE produk SET stok=0 */;", "update_no_where", "produk", ""},
		{"kondisional drop", "/*!40000 DROP TABLE produk */;", "drop", "produk", ""},
	}
	for _, k := range kena {
		d := bahayaDari(t, k.sql, "mysql")
		if len(d) != 1 {
			t.Errorf("%s: dangers=%d mau 1 (%+v)", k.nama, len(d), d)
			continue
		}
		if d[0].Kind != k.kind || d[0].Table != k.tabel {
			t.Errorf("%s: kind/tabel = %s/%s mau %s/%s", k.nama, d[0].Kind, d[0].Table, k.kind, k.tabel)
		}
		if k.pesanAda != "" && !strings.Contains(d[0].Message, k.pesanAda) {
			t.Errorf("%s: pesan %q tidak memuat %q", k.nama, d[0].Message, k.pesanAda)
		}
	}

	aman := []struct{ nama, sql string }{
		{"delete where", "DELETE FROM produk WHERE id = 3;"},
		{"update where", "UPDATE produk SET stok = 5 WHERE kode = 'BRG1';"},
		{"1=1 AND syarat asli", "DELETE FROM produk WHERE 1=1 AND id = 3;"},
		{"(1=1) AND syarat", "DELETE FROM produk WHERE (1=1) AND id = 3;"},
		{"select", "SELECT * FROM produk WHERE stok < 50;"},
		{"delete di string", "SELECT 'DELETE FROM produk; DROP TABLE x' AS contoh;"},
		{"insert", "INSERT INTO kategori (nama) VALUES ('Baru');"},
		{"with select", "WITH x AS (SELECT 1) SELECT * FROM x;"},
		{"with delete ber-where", "WITH x AS (SELECT 1 AS i) DELETE FROM produk WHERE id IN (SELECT i FROM x);"},
		{"where subquery + syarat atas", "DELETE FROM produk WHERE id IN (SELECT id FROM x WHERE y=1);"},
		{"create", "CREATE TABLE t (id INT PRIMARY KEY);"},
		{"set kondisional", "/*!40101 SET @OLD_SQL_MODE=@@SQL_MODE */;"},
		{"where 0", "DELETE FROM produk WHERE 0;"},
		{"komentar saja", "-- DELETE FROM produk;\n/* DROP TABLE x */"},
	}
	for _, k := range aman {
		if d := bahayaDari(t, k.sql, "mysql"); len(d) != 0 {
			t.Errorf("%s: seharusnya aman, dangers=%+v", k.nama, d)
		}
	}

	// SQLite: komentar kondisional TIDAK dieksekusi, jadi bukan bahaya.
	if d := bahayaDari(t, "/*! DELETE FROM produk */ SELECT 1;", "sqlite"); len(d) != 0 {
		t.Errorf("sqlite kondisional: %+v", d)
	}
	// SQLite identifier kutip ganda + kurung siku.
	if d := bahayaDari(t, `DELETE FROM "produk";`, "sqlite"); len(d) != 1 || d[0].Table != "produk" {
		t.Errorf("sqlite kutip ganda: %+v", d)
	}
	if d := bahayaDari(t, `DELETE FROM [produk saya];`, "sqlite"); len(d) != 1 || d[0].Table != "produk saya" {
		t.Errorf("sqlite kurung siku: %+v", d)
	}
}

func TestSplitter(t *testing.T) {
	stmts := splitStatements("SELECT 'a;b'; SELECT \"c;d\"; -- e;f\nSELECT 3 /* ; */; SELECT 'it''s;ok'", "mysql")
	if len(stmts) != 4 {
		t.Fatalf("statement=%d mau 4: %+v", len(stmts), stmts)
	}
	// Dua berbahaya dikembalikan sekaligus.
	d := bahayaDari(t, "SELECT 1;\nDELETE FROM produk;\nDROP TABLE kategori;", "mysql")
	if len(d) != 2 || d[0].Kind != "delete_no_where" || d[1].Kind != "drop" {
		t.Fatalf("multi berbahaya: %+v", d)
	}
	if n := len(splitStatements("  ; ; -- kosong\n", "mysql")); n != 0 {
		t.Fatalf("kosong=%d", n)
	}
}

func TestReadOnlyKlasifikasi(t *testing.T) {
	tulis := []string{
		"INSERT INTO t VALUES (1)", "UPDATE t SET a=1 WHERE id=1",
		"DELETE FROM t WHERE id=1", "REPLACE INTO t VALUES (1)",
		"CREATE TABLE t (id INT)", "ALTER TABLE t ADD c INT",
		"DROP TABLE t", "TRUNCATE TABLE t", "GRANT SELECT ON t TO u",
		"WITH x AS (SELECT 1) DELETE FROM t WHERE id=1",
		"WITH x AS (SELECT 1) UPDATE t SET a=1 WHERE id=1",
		"WITH x AS (SELECT 1) INSERT INTO t SELECT * FROM x",
		"/*! DELETE FROM produk */", "/*!40101 UPDATE produk SET stok=0 */",
		"PRAGMA journal_mode=WAL", "PRAGMA user_version=3",
		"SELECT * FROM t INTO OUTFILE '/tmp/x'", "VACUUM", "ATTACH 'x.db' AS x",
	}
	for _, q := range tulis {
		stmts := splitStatements(q, "mysql")
		if len(stmts) != 1 || !statementTulis(stmts[0]) {
			t.Errorf("harus tulis: %q -> %+v", q, stmts)
		}
	}
	baca := []string{
		"SELECT * FROM t", "SHOW TABLES", "DESCRIBE t", "DESC t",
		"EXPLAIN SELECT * FROM t", "WITH x AS (SELECT 1) SELECT * FROM x",
		"PRAGMA table_info(produk)", "PRAGMA foreign_key_list(produk)",
		"(SELECT 1)", "USE toko",
	}
	for _, q := range baca {
		stmts := splitStatements(q, "mysql")
		if len(stmts) != 1 || statementTulis(stmts[0]) {
			t.Errorf("harus baca: %q", q)
		}
	}
}
