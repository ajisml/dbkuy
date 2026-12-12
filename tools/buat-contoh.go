//go:build ignore

// buat-contoh.go — membuat ulang contoh-dbkuy.db (toko fiktif).
// Jalankan dari folder app/:  go run tools/buat-contoh.go
// Isi deterministik: 5 kategori, 18 produk (FK kategori), 24 transaksi,
// 48 detail_transaksi (FK transaksi+produk), view penjualan_produk.

package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "modernc.org/sqlite"
)

func main() {
	path := "contoh-dbkuy.db"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	_ = os.Remove(path)
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	skema := []string{
		`CREATE TABLE kategori (
			id INTEGER PRIMARY KEY,
			nama TEXT NOT NULL UNIQUE)`,
		`CREATE TABLE produk (
			id INTEGER PRIMARY KEY,
			kode TEXT NOT NULL UNIQUE,
			nama TEXT NOT NULL,
			kategori_id INTEGER NOT NULL REFERENCES kategori(id),
			harga_beli INTEGER NOT NULL,
			harga_jual INTEGER NOT NULL,
			stok INTEGER NOT NULL DEFAULT 0,
			catatan TEXT)`,
		`CREATE INDEX idx_produk_nama ON produk(nama)`,
		`CREATE TABLE transaksi (
			id INTEGER PRIMARY KEY,
			nomor TEXT NOT NULL UNIQUE,
			tanggal TEXT NOT NULL,
			kasir TEXT NOT NULL,
			total INTEGER NOT NULL,
			bayar TEXT NOT NULL DEFAULT 'tunai')`,
		`CREATE TABLE detail_transaksi (
			transaksi_id INTEGER NOT NULL REFERENCES transaksi(id),
			produk_id INTEGER NOT NULL REFERENCES produk(id),
			qty INTEGER NOT NULL,
			harga INTEGER NOT NULL,
			PRIMARY KEY (transaksi_id, produk_id))`,
		`CREATE VIEW penjualan_produk AS
			SELECT p.kode, p.nama, k.nama AS kategori,
			       SUM(d.qty) AS terjual, SUM(d.qty * d.harga) AS omzet
			FROM detail_transaksi d
			JOIN produk p ON p.id = d.produk_id
			JOIN kategori k ON k.id = p.kategori_id
			GROUP BY p.id`,
	}
	for _, q := range skema {
		if _, err := db.Exec(q); err != nil {
			log.Fatal(err)
		}
	}
	kategori := []string{"Minuman", "Makanan", "Sembako", "Kebersihan", "Alat Tulis"}
	for i, n := range kategori {
		if _, err := db.Exec("INSERT INTO kategori VALUES (?,?)", i+1, n); err != nil {
			log.Fatal(err)
		}
	}
	type prod struct {
		nama string
		kat  int
		beli int
		jual int
		stok int
	}
	produk := []prod{
		{"Kopi Tubruk 200g", 1, 18000, 24000, 32}, {"Teh Melati 100g", 1, 6500, 9000, 58},
		{"Susu UHT 1L", 1, 15500, 19500, 24}, {"Air Mineral 600ml", 1, 2500, 4000, 144},
		{"Roti Tawar", 2, 11000, 15000, 12}, {"Mie Instan Goreng", 2, 2600, 3500, 210},
		{"Biskuit Kelapa", 2, 7000, 10000, 45}, {"Keripik Singkong", 2, 8000, 12000, 37},
		{"Beras 5kg", 3, 62000, 69000, 18}, {"Minyak Goreng 2L", 3, 34000, 39000, 26},
		{"Gula Pasir 1kg", 3, 14500, 17000, 40}, {"Telur Ayam 1kg", 3, 26000, 29500, 15},
		{"Sabun Cuci Piring", 4, 9000, 12500, 33}, {"Deterjen 800g", 4, 17000, 22000, 21},
		{"Sampo 170ml", 4, 19000, 25000, 17}, {"Buku Tulis 58 Lembar", 5, 4500, 6500, 96},
		{"Pulpen Biru", 5, 2000, 3500, 180}, {"Pensil 2B", 5, 1500, 2500, 150},
	}
	for i, p := range produk {
		var catatan any
		if i%5 == 0 {
			catatan = "stok dicek tiap Senin"
		}
		if _, err := db.Exec(
			"INSERT INTO produk VALUES (?,?,?,?,?,?,?,?)",
			i+1, fmt.Sprintf("BRG%05d", i+1), p.nama, p.kat, p.beli, p.jual, p.stok, catatan); err != nil {
			log.Fatal(err)
		}
	}
	kasir := []string{"Sari", "Budi", "Rina"}
	bayar := []string{"tunai", "qris", "tunai", "debit"}
	for trx := 1; trx <= 24; trx++ {
		// Dua item per transaksi, pilihan deterministik.
		p1 := (trx*3)%18 + 1
		p2 := (trx*7+5)%18 + 1
		if p2 == p1 {
			p2 = p2%18 + 1
		}
		q1, q2 := trx%3+1, trx%2+1
		total := q1*produk[p1-1].jual + q2*produk[p2-1].jual
		tanggal := fmt.Sprintf("2026-12-%02d %02d:%02d:00", trx%12+1, 8+trx%10, (trx*7)%60)
		if _, err := db.Exec("INSERT INTO transaksi VALUES (?,?,?,?,?,?)",
			trx, fmt.Sprintf("TRX-202612%02d-%03d", trx%12+1, trx), tanggal,
			kasir[trx%3], total, bayar[trx%4]); err != nil {
			log.Fatal(err)
		}
		for _, d := range [][3]int{{p1, q1, produk[p1-1].jual}, {p2, q2, produk[p2-1].jual}} {
			if _, err := db.Exec("INSERT INTO detail_transaksi VALUES (?,?,?,?)",
				trx, d[0], d[1], d[2]); err != nil {
				log.Fatal(err)
			}
		}
	}
	for _, t := range []string{"kategori", "produk", "transaksi", "detail_transaksi", "penjualan_produk"} {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + t).Scan(&n); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s: %d baris\n", t, n)
	}
	fmt.Println("selesai:", path)
}
