# DBKuy

**DBKuy** adalah database manager desktop ringan untuk **MySQL/MariaDB dan
SQLite**, dibuat dengan **Go + Wails** dan antarmuka berbahasa Indonesia.

Fokusnya sederhana: alat harian untuk melihat skema, mengolah data, dan
menjalankan SQL tanpa membawa runtime Java atau browser sendiri. Di Windows,
DBKuy memakai Microsoft Edge WebView2 yang umumnya sudah tersedia. Build
Windows v0.2.0 menghasilkan `dbkuy.exe` sebesar **13.863.936 byte**.

## Unduh untuk Windows

**[Unduh DBKuy.exe](https://github.com/ajisml/dbkuy/releases/latest/download/dbkuy.exe)**
— Windows 64-bit, tanpa proses instalasi. Simpan file-nya lalu klik dua kali
untuk menjalankan. DBKuy membutuhkan Microsoft Edge WebView2, yang umumnya
sudah tersedia di Windows 10 dan 11.

File ini belum ditandatangani dengan sertifikat code signing, jadi Windows
SmartScreen mungkin menampilkan peringatan saat pertama kali dibuka. Checksum
SHA-256 tersedia di halaman release untuk memeriksa file yang diunduh.

![Data tabel dan filter DBKuy](docs/screenshots/filter-data.png)

## Keunggulan

- **Ringan** — satu aplikasi Go, frontend statis tanpa framework besar, dan
  WebView2 bawaan Windows; jauh lebih ringan dari database manager berbasis
  Java pada umumnya.
- **Berbahasa Indonesia** — label, pesan keamanan, dan penjelasan error
  aplikasi ditulis untuk pengguna Indonesia.
- **Lebih aman dari typo** — `DELETE` atau `UPDATE` tanpa `WHERE` tingkat
  atas, `WHERE` yang selalu benar, `DROP`, dan `TRUNCATE` memunculkan
  konfirmasi Ya/Tidak sebelum dijalankan. Pemeriksaan dilakukan di frontend
  dan backend, termasuk komentar kondisional MySQL `/*! ... */`.
- **Perubahan data tidak langsung ditulis** — edit sel, tambah baris, dan
  hapus baris ditampung, SQL-nya dipratinjau, lalu disimpan dalam satu
  transaksi.
- **Password tidak disimpan sebagai teks biasa** — di Windows password MySQL
  disimpan melalui Windows Credential Manager; file daftar koneksi hanya
  menyimpan pengaturan tanpa password. Di OS non-Windows password hanya ada
  di memori selama sesi.
- **Autocomplete dari skema asli** — tabel, kolom, alias, tipe data, dan
  saran relasi foreign key dibaca dari database yang sedang terhubung.

## Fitur v0.2.0

### Koneksi dan penjelajahan skema

- Koneksi MySQL/MariaDB dengan host, port, pengguna, database, dan SSL.
- Buka file SQLite yang sudah ada atau buat file baru.
- Tes koneksi, koneksi tersimpan, mode read-only, dan penanda Produksi.
- Pohon database, tabel, view, trigger, serta procedure/function MySQL.
- Pencarian objek; klik tabel sekali untuk memilih, klik dua kali atau Enter
  untuk membuka.
- Struktur tabel: kolom, tipe, primary key, index, foreign key, dan DDL.
- DDL trigger/procedure/function dapat dibaca dan disalin.
- Tema gelap dan terang.

### Data

- Data tabel per halaman, 500 baris per halaman, urutan per kolom, dan nilai
  `NULL` yang tampil jelas.
- Filter beberapa kolom dengan operator `=`, `!=`, `<`, `>`, `<=`, `>=`,
  mengandung, kosong/`NULL`, dan tidak kosong. Filter digabung dengan `AND`
  dan dapat dibuat dari nilai sel.
- Edit sel, tambah baris, dan tandai baris untuk dihapus dengan pratinjau SQL
  sebelum disimpan.
- Statistik kolom yang dihitung di server dengan filter aktif: total, nilai
  kosong, nilai unik, minimum/maksimum, serta rata-rata dan jumlah untuk
  kolom numerik.
- Pencarian data lintas tabel dan view pada kolom teks, dengan hasil yang
  dapat dibuka langsung dalam keadaan terfilter.
- Impor CSV dengan pratinjau, header opsional, dan pemetaan kolom. Impor
  berjalan dalam satu transaksi: satu kegagalan membatalkan seluruhnya.
- Ekspor CSV, JSON, dan SQL `INSERT`, termasuk data tabel yang sedang
  terfilter dan baris terpilih.

### SQL editor

- Highlight sintaks MySQL/SQLite, banyak tab, banyak statement, hasil per
  statement, dan `Ctrl+Enter` untuk menjalankan.
- Autocomplete sadar konteks `FROM`/`JOIN`, kolom setelah `tabel.` atau
  `alias.`, kata kunci dan fungsi dialek, saran `ON` dari foreign key, serta
  `Ctrl+Space`.
- Riwayat query dan perapi SQL.
- Buka dan simpan file `.sql`, serta script tersimpan di folder data DBKuy.
  File yang dibuka tidak langsung dijalankan.
- Klik kanan tab untuk Close Tab, Close Left Tabs, Close Right Tabs, dan
  Close All Tabs; perubahan yang belum disimpan selalu ditanyakan dulu.
- Timeout query 60 detik dan hasil query dibatasi 5.000 baris.

### Diagram ERD

Diagram relasi dibuat dari skema dan foreign key asli. Kotak tabel dapat
digeser, tampilan dapat di-zoom, satu tabel dapat difokuskan bersama
relasinya, dan diagram dapat diekspor sebagai SVG.

![Diagram ERD DBKuy](docs/screenshots/diagram-erd.png)

## Coba dengan database contoh

Repo ini menyertakan `contoh-dbkuy.db`, database SQLite toko yang seluruhnya
fiktif: 5 kategori, 18 produk, 24 transaksi, 48 detail transaksi, dan satu
view. Salin file tersebut ke folder kerja Anda, lalu di DBKuy pilih
**Koneksi Baru → SQLite**, pilih salinannya, dan hubungkan.

Untuk melihat perlindungan typo, buka Query Baru, ketik query berikut, lalu
tekan `Ctrl+Enter` dan pilih **Tidak** pada konfirmasi:

```sql
DELETE FROM produk;
```

## Cara pakai singkat

1. Buat koneksi MySQL/MariaDB atau SQLite, lalu gunakan **Tes Koneksi**.
2. Hubungkan dan jelajahi database dari pohon di sebelah kiri.
3. Klik dua kali tabel untuk melihat data dan strukturnya.
4. Gunakan filter sebelum mengedit atau mengekspor data dalam jumlah besar.
5. Periksa pratinjau SQL sebelum menekan **Simpan** untuk perubahan grid.
6. Tandai koneksi penting sebagai Produksi, atau aktifkan read-only bila
   koneksi hanya untuk melihat data.

Data aplikasi Windows—daftar koneksi tanpa password, riwayat, tema, log, dan
script tersimpan—berada di `%AppData%\DBKuy\`.

## Build dari source

Versi yang dipakai untuk v0.2.0:

- Go **1.22.12** (`go.mod` menyatakan Go 1.22.0 dan toolchain 1.22.12).
- Wails **v2.10.2**.
- Microsoft Edge WebView2 Runtime untuk menjalankan aplikasi di Windows.
- NSIS hanya bila ingin membuat installer Windows.

Frontend adalah file statis di `frontend/dist/`; konfigurasi Wails repo ini
tidak menjalankan langkah install/build frontend terpisah.

Pasang Wails CLI versi yang sama:

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2
```

Build aplikasi Windows 64-bit:

```sh
wails build -platform windows/amd64
```

Build sekaligus installer NSIS:

```sh
wails build -platform windows/amd64 -nsis
```

Hasil build berada di `build/bin/`. Untuk Linux dengan WebKitGTK 4.1, build
yang diuji memakai:

```sh
wails build -tags webkit2_41
```

Dependensi sistem Linux mengikuti kebutuhan Wails v2 dan WebKitGTK pada
distribusi yang digunakan.

### Test

```sh
go test ./...
```

Test SQLite dan parser berjalan lokal. Test integrasi MySQL/MariaDB dilewati
kecuali `DBKUY_TEST_DB_PORT` diisi. Test tersebut mengharapkan server lokal
terisolasi di `127.0.0.1` dengan root tanpa password, lalu membuat dan
menghapus database sekali pakai `dbkuy_test_*`. Jangan arahkan test itu ke
server produksi atau server bersama.

## Batas saat ini

DBKuy masih tahap awal dan belum teruji luas.

- Windows adalah target utama. Build dan GUI v0.2.0 diverifikasi di Linux
  dengan WebKitGTK serta test backend terhadap SQLite dan MariaDB 11.4.5;
  `.exe` v0.2.0 **belum dijalankan di Windows/WebView2 asli**, dan runtime
  Windows Credential Manager belum teruji di mesin Windows asli.
- Belum ada PostgreSQL, SSH tunnel, NoSQL, Visual Query Builder,
  compare/sync database, mock-data generator, tugas transfer terjadwal, atau
  ekspor/impor XLSX/HTML/XML.
- Autocomplete untuk subquery dan CTE yang sangat bertumpuk dapat memberi
  saran yang kurang tepat.
- Tabel tanpa primary key hanya dapat ditambah barisnya dari grid; baris lama
  tidak diedit/dihapus dari grid. View dan koneksi read-only tidak dapat
  diubah.
- Impor CSV dibatasi 20 MB dan 100.000 baris termasuk header. Ekspor tabel
  dibatasi 50.000 baris dan menolak jumlah yang lebih besar, bukan memotong
  diam-diam.
- Pencarian lintas tabel dibatasi 200 tabel/view dan 60 detik. ERD
  menampilkan maksimum 14 kolom per kotak; database lebih dari 60 tabel
  meminta fokus/pencarian atau pilihan eksplisit untuk menampilkan semuanya.
- Nilai BLOB yang tampil sebagai placeholder tidak dapat dipulihkan ke ekspor
  SQL; nilai itu ditulis `NULL` dengan komentar peringatan di kepala file.

## Roadmap

- Validasi v0.2.0 di Windows/WebView2 asli, termasuk Credential Manager dan
  dialog file.
- SSH tunnel untuk server MySQL yang tidak dibuka langsung ke internet.
- PostgreSQL sebagai adapter database berikutnya.
- Penyempurnaan berdasarkan hasil pemakaian nyata, tanpa mengorbankan ukuran
  dan keamanan query.

## Struktur source

- File `*.go` di root — backend Go, adapter MySQL/SQLite, parser dan
  validator SQL, fitur data, serta test.
- `frontend/dist/` — tampilan statis satu file.
- `frontend/wailsjs/` — binding Wails yang dihasilkan.
- `build/` — ikon dan aset packaging, tanpa binary hasil build.
- `tools/` — pembuat ulang database contoh fiktif.
- `docs/screenshots/` — screenshot README.

## Lisensi

Hak cipta © 2026 Ajis Maulana.

DBKuy dirilis dengan [lisensi MIT](LICENSE). Kamu bebas memakai, menyalin,
mengubah, dan mendistribusikannya, termasuk untuk keperluan komersial, selama
pemberitahuan hak cipta dan lisensinya tetap disertakan. Perangkat lunak ini
disediakan apa adanya, tanpa jaminan apa pun.
