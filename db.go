package main

// db.go — koneksi, skema asli, data, struktur, eksekusi SQL, edit sel.
//
// Keamanan: nama database/tabel/kolom dari UI selalu divalidasi
// terhadap skema asli (atau daftar database server) lalu dikutip
// dengan escape yang benar; nilai selalu parameter. SQL yang diketik
// pengguna dijalankan apa adanya sesudah validasi berbahaya/read-only
// (sqlparse.go) — memang itu gunanya alat ini.
//
// SSL MySQL: ssl=true -> tls=preferred go-sql-driver (pakai TLS bila
// server mendukung, verifikasi sertifikat bawaan sistem). DSN tidak
// mengunci satu database supaya pohon bisa berpindah database;
// ExecuteSQL memakai satu koneksi khusus + USE database terpilih,
// jadi transaksi/tabel sementara dalam satu batch tetap nyambung.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

const (
	maksBarisHasil = 5000
	timeoutQuery   = 60 * time.Second
)

func kutipMySQL(nama string) string {
	return "`" + strings.ReplaceAll(nama, "`", "``") + "`"
}

func kutipSQLite(nama string) string {
	return `"` + strings.ReplaceAll(nama, `"`, `""`) + `"`
}

func (s *session) kutip(nama string) string {
	if s.conn.Type == "mysql" {
		return kutipMySQL(nama)
	}
	return kutipSQLite(nama)
}

// namaPenuh: MySQL `db`.`tabel`, SQLite "tabel".
func (s *session) namaPenuh(database, tabel string) string {
	if s.conn.Type == "mysql" && database != "" {
		return kutipMySQL(database) + "." + kutipMySQL(tabel)
	}
	return s.kutip(tabel)
}

func bukaDB(c Connection, password string) (*sql.DB, error) {
	return bukaDBMode(c, password, false)
}

// bukaDBMode: ekspor=true membuka koneksi KHUSUS ekspor streaming.
// MySQL ReadTimeout dimatikan (0) supaya stream panjang tidak dibunuh
// batas baca 90 detik koneksi biasa — yang membatasi hanya konteks
// ekspor 30 menit. Pool satu koneksi, tanpa batas umur.
func bukaDBMode(c Connection, password string, ekspor bool) (*sql.DB, error) {
	if c.Type == "mysql" {
		cfg := mysql.NewConfig()
		cfg.User = c.User
		cfg.Passwd = password
		cfg.Net = "tcp"
		cfg.Addr = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
		cfg.Timeout = 10 * time.Second
		cfg.ReadTimeout = 90 * time.Second
		if ekspor {
			cfg.ReadTimeout = 0
		}
		cfg.WriteTimeout = 30 * time.Second
		cfg.ParseTime = false // tanggal/desimal apa adanya dari server
		cfg.AllowNativePasswords = true
		cfg.Params = map[string]string{"charset": "utf8mb4"}
		if c.SSL {
			cfg.TLSConfig = "preferred"
		}
		db, err := sql.Open("mysql", cfg.FormatDSN())
		if err != nil {
			return nil, err
		}
		if ekspor {
			db.SetMaxOpenConns(1)
		} else {
			db.SetMaxOpenConns(4)
			db.SetConnMaxLifetime(5 * time.Minute)
		}
		return db, nil
	}
	// SQLite
	ada := false
	if _, err := os.Stat(c.File); err == nil {
		ada = true
	}
	if !ada {
		if c.ReadOnly {
			return nil, fmt.Errorf("file SQLite %s tidak ada, dan koneksi read-only tidak boleh membuat file baru", c.File)
		}
		if dir := filepath.Dir(c.File); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("gagal membuat folder file SQLite: %w", err)
			}
		}
	}
	j := strings.ReplaceAll(c.File, `\`, "/")
	j = strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(j)
	dsn := "file:" + j + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	if c.ReadOnly {
		dsn += "&mode=ro"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // satu penulis, hindari "database is locked" sendiri
	return db, nil
}

func pingDB(db *sql.DB) error {
	ctx, batal := context.WithTimeout(context.Background(), 12*time.Second)
	defer batal()
	return db.PingContext(ctx)
}

func versiServer(c Connection, db *sql.DB) string {
	var v string
	ctx, batal := context.WithTimeout(context.Background(), 10*time.Second)
	defer batal()
	if c.Type == "mysql" {
		_ = db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&v)
	} else {
		_ = db.QueryRowContext(ctx, "SELECT sqlite_version()").Scan(&v)
		if v != "" {
			v = "SQLite " + v
		}
	}
	return v
}

func (a *App) TestConnection(in ConnectionInput) (string, error) {
	c, err := normalkanKoneksi(in.connection())
	if err != nil {
		return "", err
	}
	password := in.Password
	if password == "" && c.ID != "" {
		a.mu.Lock()
		password, _ = a.passwordUntuk(c.ID)
		a.mu.Unlock()
	}
	db, err := bukaDB(c, password)
	if err != nil {
		return "", err
	}
	defer db.Close()
	if err := pingDB(db); err != nil {
		return "", fmt.Errorf("koneksi gagal: %w", err)
	}
	if c.Type == "mysql" && c.Database != "" {
		var n int
		err := db.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = ?", c.Database).Scan(&n)
		if err == nil && n == 0 {
			return "", fmt.Errorf("server terhubung, tapi database %q tidak ada atau tidak bisa diakses user ini", c.Database)
		}
	}
	v := versiServer(c, db)
	if v != "" {
		return "Terhubung — " + v, nil
	}
	return "Terhubung", nil
}

func (a *App) Connect(id, password string) (ConnectResult, error) {
	a.mu.Lock()
	c, ok := a.cariKoneksi(id)
	if ok && password == "" {
		password, _ = a.passwordUntuk(id)
	} else if ok && password != "" {
		a.memPassword[id] = password // sesi ini saja, tidak ditulis
	}
	a.mu.Unlock()
	if !ok {
		return ConnectResult{}, errors.New("koneksi tidak ditemukan")
	}
	db, err := bukaDB(c, password)
	if err != nil {
		return ConnectResult{}, err
	}
	if err := pingDB(db); err != nil {
		_ = db.Close()
		return ConnectResult{}, fmt.Errorf("gagal terhubung ke %s: %w", c.Name, err)
	}
	s := &session{conn: c, db: db}
	a.mu.Lock()
	if lama, ok := a.sessions[id]; ok {
		_ = lama.db.Close()
	}
	a.sessions[id] = s
	c = a.denganStatusPassword(c)
	a.mu.Unlock()

	dbs, err := listDatabases(s)
	if err != nil {
		return ConnectResult{}, err
	}
	awal := ""
	if c.Type == "sqlite" {
		awal = "main"
	} else {
		for _, d := range dbs {
			if d == c.Database {
				awal = d
			}
		}
		if awal == "" {
			sistem := map[string]bool{"information_schema": true, "mysql": true,
				"performance_schema": true, "sys": true}
			for _, d := range dbs {
				if !sistem[strings.ToLower(d)] {
					awal = d
					break
				}
			}
		}
		if awal == "" && len(dbs) > 0 {
			awal = dbs[0]
		}
	}
	return ConnectResult{Connection: c, Databases: dbs, Database: awal,
		ServerVersion: versiServer(c, db)}, nil
}

func (a *App) Disconnect(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s, ok := a.sessions[id]; ok {
		delete(a.sessions, id)
		return s.db.Close()
	}
	return nil
}

func (a *App) sesi(id string) (*session, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[id]
	if !ok {
		return nil, errors.New("koneksi belum terhubung — hubungkan dulu")
	}
	return s, nil
}

func listDatabases(s *session) ([]string, error) {
	if s.conn.Type == "sqlite" {
		return []string{"main"}, nil
	}
	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	rows, err := s.db.QueryContext(ctx, "SHOW DATABASES")
	if err != nil {
		return nil, fmt.Errorf("gagal membaca daftar database: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (a *App) ListDatabases(connID string) ([]string, error) {
	s, err := a.sesi(connID)
	if err != nil {
		return nil, err
	}
	return listDatabases(s)
}

// databaseSah memvalidasi nama database MySQL terhadap server.
func databaseSah(s *session, database string) (string, error) {
	if s.conn.Type == "sqlite" {
		return "main", nil
	}
	if database == "" {
		database = s.conn.Database
	}
	if database == "" {
		return "", errors.New("database belum dipilih")
	}
	dbs, err := listDatabases(s)
	if err != nil {
		return "", err
	}
	for _, d := range dbs {
		if d == database {
			return d, nil
		}
	}
	return "", fmt.Errorf("database %q tidak ada di server ini", database)
}

func strPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func (a *App) GetSchema(connID, database string) (Schema, error) {
	s, err := a.sesi(connID)
	if err != nil {
		return Schema{}, err
	}
	return ambilSkema(s, database)
}

func ambilSkema(s *session, database string) (Schema, error) {
	db, err := databaseSah(s, database)
	if err != nil {
		return Schema{}, err
	}
	var skema Schema
	if s.conn.Type == "mysql" {
		skema, err = skemaMySQL(s, db)
	} else {
		skema, err = skemaSQLite(s)
	}
	if err != nil {
		return skema, err
	}
	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	skema.Objects, err = ambilObjekSkema(ctx, s, skema.Database)
	if err != nil {
		return skema, err
	}
	if skema.Objects == nil {
		skema.Objects = []SchemaObject{}
	}
	return skema, nil
}

func skemaMySQL(s *session, database string) (Schema, error) {
	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	skema := Schema{Database: database, Tables: []TableInfo{}}
	indeks := map[string]int{}
	rows, err := s.db.QueryContext(ctx, `
		SELECT TABLE_NAME, TABLE_TYPE, TABLE_ROWS
		FROM information_schema.TABLES WHERE TABLE_SCHEMA = ?
		ORDER BY TABLE_NAME`, database)
	if err != nil {
		return skema, fmt.Errorf("gagal membaca skema: %w", err)
	}
	for rows.Next() {
		var nama, jenis string
		var baris sql.NullInt64
		if err := rows.Scan(&nama, &jenis, &baris); err != nil {
			rows.Close()
			return skema, err
		}
		t := TableInfo{Name: nama, Kind: "table", RowEstimate: -1, Columns: []ColumnInfo{}}
		if strings.Contains(strings.ToUpper(jenis), "VIEW") {
			t.Kind = "view"
		} else if baris.Valid {
			t.RowEstimate = baris.Int64
		}
		indeks[nama] = len(skema.Tables)
		skema.Tables = append(skema.Tables, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return skema, err
	}

	// Urutan PK asli dari STATISTICS (PRIMARY).
	posPK := map[string]int{}
	rp, err := s.db.QueryContext(ctx, `
		SELECT TABLE_NAME, COLUMN_NAME, SEQ_IN_INDEX
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = ? AND INDEX_NAME = 'PRIMARY'`, database)
	if err == nil {
		for rp.Next() {
			var t, c string
			var seq int
			if rp.Scan(&t, &c, &seq) == nil {
				posPK[t+"\x00"+c] = seq
			}
		}
		rp.Close()
	}

	rc, err := s.db.QueryContext(ctx, `
		SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE,
		       COLUMN_KEY, COLUMN_DEFAULT, EXTRA
		FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ?
		ORDER BY TABLE_NAME, ORDINAL_POSITION`, database)
	if err != nil {
		return skema, fmt.Errorf("gagal membaca kolom: %w", err)
	}
	defer rc.Close()
	for rc.Next() {
		var tabel, nama, tipe, nullable, kunci, extra string
		var def sql.NullString
		if err := rc.Scan(&tabel, &nama, &tipe, &nullable, &kunci, &def, &extra); err != nil {
			return skema, err
		}
		i, ok := indeks[tabel]
		if !ok {
			continue
		}
		col := ColumnInfo{Name: nama, Type: tipe, Nullable: nullable == "YES",
			Default: strPtr(def), Extra: extra}
		if pos, ada := posPK[tabel+"\x00"+nama]; ada {
			col.PK = true
			col.PKPos = pos
		} else if kunci == "PRI" {
			col.PK = true
			col.PKPos = 1
		}
		skema.Tables[i].Columns = append(skema.Tables[i].Columns, col)
	}
	return skema, rc.Err()
}

func skemaSQLite(s *session) (Schema, error) {
	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	skema := Schema{Database: "main", Tables: []TableInfo{}}
	rows, err := s.db.QueryContext(ctx, `
		SELECT name, type FROM sqlite_master
		WHERE type IN ('table','view') AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
		ORDER BY name`)
	if err != nil {
		return skema, fmt.Errorf("gagal membaca skema SQLite: %w", err)
	}
	type entri struct{ nama, jenis string }
	var daftar []entri
	for rows.Next() {
		var e entri
		if err := rows.Scan(&e.nama, &e.jenis); err != nil {
			rows.Close()
			return skema, err
		}
		daftar = append(daftar, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return skema, err
	}
	for _, e := range daftar {
		t := TableInfo{Name: e.nama, Kind: e.jenis, RowEstimate: -1, Columns: []ColumnInfo{}}
		cols, err := kolomSQLite(ctx, s, e.nama)
		if err != nil {
			return skema, err
		}
		t.Columns = cols
		if e.jenis == "table" {
			var n int64
			// COUNT asli (file lokal, murah); gagal = -1 tak diketahui.
			if s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+kutipSQLite(e.nama)).Scan(&n) == nil {
				t.RowEstimate = n
			}
		}
		skema.Tables = append(skema.Tables, t)
	}
	return skema, nil
}

func kolomSQLite(ctx context.Context, s *session, tabel string) ([]ColumnInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT name, type, "notnull", dflt_value, pk FROM pragma_table_info(?) ORDER BY cid`, tabel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ColumnInfo{}
	for rows.Next() {
		var nama, tipe string
		var notnull, pk int
		var def sql.NullString
		if err := rows.Scan(&nama, &tipe, &notnull, &def, &pk); err != nil {
			return nil, err
		}
		out = append(out, ColumnInfo{Name: nama, Type: tipe, Nullable: notnull == 0 && pk == 0,
			PK: pk > 0, PKPos: pk, Default: strPtr(def)})
	}
	return out, rows.Err()
}

// cariTabel memvalidasi tabel terhadap skema (persis, lalu tak peka huruf).
func cariTabel(skema Schema, nama string) (TableInfo, error) {
	for _, t := range skema.Tables {
		if t.Name == nama {
			return t, nil
		}
	}
	for _, t := range skema.Tables {
		if strings.EqualFold(t.Name, nama) {
			return t, nil
		}
	}
	return TableInfo{}, fmt.Errorf("tabel %q tidak ada di database %s", nama, skema.Database)
}

// nilaiSel: NULL=nil; teks apa adanya; biner bukan UTF-8 valid (atau
// mengandung NUL) diringkas <BLOB n byte>; waktu format wajar.
func nilaiSel(v any) *string {
	if v == nil {
		return nil
	}
	var s string
	switch x := v.(type) {
	case []byte:
		if !utf8.Valid(x) || strings.IndexByte(string(x), 0) >= 0 {
			s = fmt.Sprintf("<BLOB %d byte>", len(x))
		} else {
			s = string(x)
		}
	case string:
		s = x
	case time.Time:
		if x.Hour() == 0 && x.Minute() == 0 && x.Second() == 0 && x.Nanosecond() == 0 {
			s = x.Format("2006-01-02")
		} else {
			s = x.Format("2006-01-02 15:04:05")
		}
	case bool:
		s = strconv.FormatBool(x)
	case int64:
		s = strconv.FormatInt(x, 10)
	case uint64:
		s = strconv.FormatUint(x, 10)
	case float64:
		s = strconv.FormatFloat(x, 'g', -1, 64)
	case float32:
		s = strconv.FormatFloat(float64(x), 'g', -1, 32)
	default:
		s = fmt.Sprint(x)
	}
	return &s
}

func bacaBaris(rows *sql.Rows, maks int) ([][]*string, bool, error) {
	cols, _ := rows.Columns()
	out := [][]*string{}
	for rows.Next() {
		if len(out) >= maks {
			return out, true, nil
		}
		mentah := make([]any, len(cols))
		tunjuk := make([]any, len(cols))
		for i := range mentah {
			tunjuk[i] = &mentah[i]
		}
		if err := rows.Scan(tunjuk...); err != nil {
			return out, false, err
		}
		baris := make([]*string, len(cols))
		for i, v := range mentah {
			baris[i] = nilaiSel(v)
		}
		out = append(out, baris)
	}
	return out, false, rows.Err()
}

func (a *App) GetTableData(req TableDataRequest) (TableData, error) {
	s, err := a.sesi(req.ConnID)
	if err != nil {
		return TableData{}, err
	}
	skema, err := ambilSkema(s, req.Database)
	if err != nil {
		return TableData{}, err
	}
	tabel, err := cariTabel(skema, req.Table)
	if err != nil {
		return TableData{}, err
	}
	page := req.Page
	if page < 1 {
		page = 1
	}
	size := req.PageSize
	if size <= 0 {
		size = 500
	}
	if size > maksBarisHasil {
		size = maksBarisHasil
	}
	where, args, err := buatWhere(s, tabel, req.Filters)
	if err != nil {
		return TableData{}, err
	}
	urut, err := urutanSQL(s, tabel, req.SortColumn, req.SortDir)
	if err != nil {
		return TableData{}, err
	}
	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	penuh := s.namaPenuh(skema.Database, tabel.Name)
	var total int64
	// Total, halaman, dan urutan semuanya mengikuti filter yang sama.
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+penuh+where, args...).Scan(&total); err != nil {
		return TableData{}, fmt.Errorf("gagal menghitung baris %s: %w", tabel.Name, err)
	}
	rows, err := s.db.QueryContext(ctx, "SELECT * FROM "+penuh+where+urut+" LIMIT ? OFFSET ?",
		append(args, size, (page-1)*size)...)
	if err != nil {
		return TableData{}, fmt.Errorf("gagal membaca data %s: %w", tabel.Name, err)
	}
	defer rows.Close()
	data, _, err := bacaBaris(rows, size)
	if err != nil {
		return TableData{}, err
	}
	return TableData{Columns: tabel.Columns, Rows: data, Total: total,
		Page: page, PageSize: size}, nil
}

func (a *App) GetStructure(connID, database, table string) (Structure, error) {
	s, err := a.sesi(connID)
	if err != nil {
		return Structure{}, err
	}
	skema, err := ambilSkema(s, database)
	if err != nil {
		return Structure{}, err
	}
	tabel, err := cariTabel(skema, table)
	if err != nil {
		return Structure{}, err
	}
	out := Structure{Table: tabel.Name, Kind: tabel.Kind, Columns: tabel.Columns,
		Indexes: []IndexInfo{}, ForeignKeys: []ForeignKey{}}
	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	if s.conn.Type == "mysql" {
		err = strukturMySQL(ctx, s, skema.Database, tabel, &out)
	} else {
		err = strukturSQLite(ctx, s, tabel, &out)
	}
	return out, err
}

func strukturMySQL(ctx context.Context, s *session, database string, tabel TableInfo, out *Structure) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT INDEX_NAME, NON_UNIQUE, COLUMN_NAME
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		ORDER BY INDEX_NAME, SEQ_IN_INDEX`, database, tabel.Name)
	if err != nil {
		return err
	}
	urutan := []string{}
	per := map[string]*IndexInfo{}
	for rows.Next() {
		var nama, kolom string
		var nonUnique int
		if err := rows.Scan(&nama, &nonUnique, &kolom); err != nil {
			rows.Close()
			return err
		}
		ix, ok := per[nama]
		if !ok {
			ix = &IndexInfo{Name: nama, Columns: []string{}, Unique: nonUnique == 0}
			per[nama] = ix
			urutan = append(urutan, nama)
		}
		ix.Columns = append(ix.Columns, kolom)
	}
	rows.Close()
	for _, n := range urutan {
		out.Indexes = append(out.Indexes, *per[n])
	}

	rf, err := s.db.QueryContext(ctx, `
		SELECT CONSTRAINT_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
		FROM information_schema.KEY_COLUMN_USAGE
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? AND REFERENCED_TABLE_NAME IS NOT NULL
		ORDER BY CONSTRAINT_NAME, ORDINAL_POSITION`, database, tabel.Name)
	if err != nil {
		return err
	}
	for rf.Next() {
		var fk ForeignKey
		if err := rf.Scan(&fk.Name, &fk.Column, &fk.RefTable, &fk.RefColumn); err != nil {
			rf.Close()
			return err
		}
		out.ForeignKeys = append(out.ForeignKeys, fk)
	}
	rf.Close()

	// DDL asli server.
	perintah := "SHOW CREATE TABLE "
	if tabel.Kind == "view" {
		perintah = "SHOW CREATE VIEW "
	}
	rd, err := s.db.QueryContext(ctx, perintah+s.namaPenuh(database, tabel.Name))
	if err != nil {
		return fmt.Errorf("gagal membaca DDL: %w", err)
	}
	defer rd.Close()
	if rd.Next() {
		cols, _ := rd.Columns()
		mentah := make([]any, len(cols))
		tunjuk := make([]any, len(cols))
		for i := range mentah {
			tunjuk[i] = &mentah[i]
		}
		if err := rd.Scan(tunjuk...); err == nil && len(mentah) > 1 {
			if v := nilaiSel(mentah[1]); v != nil {
				out.DDL = *v
			}
		}
	}
	return rd.Err()
}

func strukturSQLite(ctx context.Context, s *session, tabel TableInfo, out *Structure) error {
	var ddl sql.NullString
	_ = s.db.QueryRowContext(ctx,
		"SELECT sql FROM sqlite_master WHERE name = ?", tabel.Name).Scan(&ddl)
	out.DDL = ddl.String

	rows, err := s.db.QueryContext(ctx,
		`SELECT name, "unique" FROM pragma_index_list(?)`, tabel.Name)
	if err != nil {
		return err
	}
	type ix struct {
		nama string
		unik int
	}
	var daftar []ix
	for rows.Next() {
		var v ix
		if err := rows.Scan(&v.nama, &v.unik); err != nil {
			rows.Close()
			return err
		}
		daftar = append(daftar, v)
	}
	rows.Close()
	for _, v := range daftar {
		info := IndexInfo{Name: v.nama, Columns: []string{}, Unique: v.unik == 1}
		ri, err := s.db.QueryContext(ctx,
			"SELECT name FROM pragma_index_info(?) ORDER BY seqno", v.nama)
		if err == nil {
			for ri.Next() {
				var c sql.NullString
				if ri.Scan(&c) == nil && c.Valid {
					info.Columns = append(info.Columns, c.String)
				}
			}
			ri.Close()
		}
		out.Indexes = append(out.Indexes, info)
	}

	fks, err := fkSQLite(ctx, s, tabel.Name)
	if err != nil {
		return err
	}
	out.ForeignKeys = fks
	return nil
}

// ExecuteSQL: validasi DULU untuk seluruh batch. Berbahaya tanpa
// konfirmasi, atau tulisan di koneksi read-only, berarti NOL statement
// dijalankan — termasuk yang aman sebelumnya dalam batch yang sama.
// Sesudah lolos, statement jalan berurutan di satu koneksi; berhenti
// pada error pertama (error aslinya dikembalikan di hasil statement itu).
func (a *App) ExecuteSQL(req ExecuteRequest) (ExecuteResponse, error) {
	s, err := a.sesi(req.ConnID)
	if err != nil {
		return ExecuteResponse{}, err
	}
	stmts := splitStatements(req.SQL, s.conn.Type)
	if len(stmts) == 0 {
		return ExecuteResponse{}, errors.New("tidak ada SQL untuk dijalankan")
	}
	if s.conn.ReadOnly {
		for _, st := range stmts {
			if statementTulis(st) {
				return ExecuteResponse{}, fmt.Errorf(
					"koneksi %s read-only — statement tulis ditolak dan tidak ada yang dijalankan: %s",
					s.conn.Name, ringkas(st.text))
			}
		}
	}
	dangers := []Danger{}
	for _, st := range stmts {
		if d := nilaiBahaya(st); d != nil {
			dangers = append(dangers, *d)
		}
	}
	if len(dangers) > 0 && !req.ConfirmedDanger {
		return ExecuteResponse{Results: []StatementResult{}, Dangers: dangers,
			NeedsConfirmation: true}, nil
	}

	ctx0, batal0 := context.WithTimeout(context.Background(), 15*time.Second)
	conn, err := s.db.Conn(ctx0)
	batal0()
	if err != nil {
		return ExecuteResponse{}, fmt.Errorf("gagal mengambil koneksi: %w", err)
	}
	defer conn.Close()
	database := req.Database
	if s.conn.Type == "mysql" && database != "" {
		sah, err := databaseSah(s, database)
		if err != nil {
			return ExecuteResponse{}, err
		}
		database = sah
		ctx, batal := context.WithTimeout(context.Background(), 10*time.Second)
		_, err = conn.ExecContext(ctx, "USE "+kutipMySQL(sah))
		batal()
		if err != nil {
			return ExecuteResponse{}, fmt.Errorf("gagal memakai database %s: %w", sah, err)
		}
	}
	if s.conn.Type == "sqlite" {
		database = "main"
	}

	hasil := []StatementResult{}
	galatPertama := ""
	for _, st := range stmts {
		r := jalankanSatu(conn, st, database)
		hasil = append(hasil, r)
		if r.Error != "" {
			galatPertama = r.Error
			break
		}
		// USE di tengah batch mengubah database efektif statement
		// berikutnya (dan ekspor hasil sesudahnya).
		if kata, idx := st.kataUtama(); kata == "USE" && s.conn.Type == "mysql" {
			if nama := st.namaDi(idx + 1); nama != "" {
				database = nama
			}
		}
	}
	a.catatRiwayat(HistoryItem{
		ID: idBaru(), Time: time.Now().Format(time.RFC3339),
		ConnID: s.conn.ID, ConnName: s.conn.Name, Database: database,
		SQL: req.SQL, OK: galatPertama == "", Error: galatPertama,
	})
	return ExecuteResponse{Results: hasil, Dangers: []Danger{}}, nil
}

func ringkas(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}

func jalankanSatu(conn *sql.Conn, st parsedStatement, database string) (r StatementResult) {
	r = StatementResult{Statement: st.text, Columns: []ResultColumn{},
		Rows: [][]*string{}, IsQuery: statementQuery(st), Database: database,
		ExportAll: statementEksporUlangAman(st)}
	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	mulai := time.Now()
	defer func() { r.DurationMs = time.Since(mulai).Milliseconds() }()
	if r.IsQuery {
		rows, err := conn.QueryContext(ctx, st.text)
		if err != nil {
			r.Error = err.Error()
			return r
		}
		defer rows.Close()
		if tipe, err := rows.ColumnTypes(); err == nil {
			for _, t := range tipe {
				r.Columns = append(r.Columns, ResultColumn{Name: t.Name(), Type: t.DatabaseTypeName()})
			}
		} else if cols, err := rows.Columns(); err == nil {
			for _, c := range cols {
				r.Columns = append(r.Columns, ResultColumn{Name: c})
			}
		}
		data, potong, err := bacaBaris(rows, maksBarisHasil)
		r.Rows = data
		r.Truncated = potong
		if err != nil {
			r.Error = err.Error()
		}
		return r
	}
	res, err := conn.ExecContext(ctx, st.text)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	if n, err := res.RowsAffected(); err == nil {
		r.RowsAffected = n
	}
	return r
}

// SaveEdits menyimpan changes+inserts+deletes dalam SATU transaksi
// (gagal satu = batal semua). Semua nama kolom divalidasi skema asli
// SEBELUM transaksi dibuka, semua nilai parameter. Urutan jalan:
// deletes dulu, lalu updates, terakhir inserts — jadi primary key
// yang baru dihapus bisa dipakai lagi oleh update/insert dalam batch
// yang sama. Tabel tanpa PK hanya boleh inserts (edit/hapus per baris
// tidak aman tanpa PK); view dan read-only ditolak semuanya. Jumlah
// yang dikembalikan = total baris terpengaruh ketiga jenis operasi.
func (a *App) SaveEdits(req SaveEditsRequest) (int, error) {
	s, err := a.sesi(req.ConnID)
	if err != nil {
		return 0, err
	}
	if s.conn.ReadOnly {
		return 0, fmt.Errorf("koneksi %s read-only — perubahan tidak disimpan", s.conn.Name)
	}
	if len(req.Changes) == 0 && len(req.Inserts) == 0 && len(req.Deletes) == 0 {
		return 0, nil
	}
	skema, err := ambilSkema(s, req.Database)
	if err != nil {
		return 0, err
	}
	tabel, err := cariTabel(skema, req.Table)
	if err != nil {
		return 0, err
	}
	if tabel.Kind != "table" {
		return 0, fmt.Errorf("%s adalah view dan tidak bisa diubah dari grid", tabel.Name)
	}
	var pk []ColumnInfo
	for _, c := range tabel.Columns {
		if c.PK {
			pk = append(pk, c)
		}
	}
	sort.Slice(pk, func(i, j int) bool { return pk[i].PKPos < pk[j].PKPos })
	if len(pk) == 0 && (len(req.Changes) > 0 || len(req.Deletes) > 0) {
		return 0, fmt.Errorf("tabel %s tidak punya primary key, jadi edit dan hapus baris tidak aman (tambah baris tetap boleh)", tabel.Name)
	}
	penuh := s.namaPenuh(skema.Database, tabel.Name)

	// syaratPK memvalidasi satu peta PK dari UI: tepat kolom PK asli,
	// lengkap, tanpa kolom asing atau ganda beda huruf.
	syaratPK := func(m map[string]string, konteks string) (string, []any, error) {
		if len(m) != len(pk) {
			return "", nil, fmt.Errorf("%s tidak membawa primary key lengkap tabel %s", konteks, tabel.Name)
		}
		nilai := map[string]string{}
		for k, v := range m {
			ketemu := ""
			for _, c := range pk {
				if c.Name == k || strings.EqualFold(c.Name, k) {
					ketemu = c.Name
					break
				}
			}
			if ketemu == "" {
				return "", nil, fmt.Errorf("%s membawa %q yang bukan primary key tabel %s", konteks, k, tabel.Name)
			}
			if _, ganda := nilai[ketemu]; ganda {
				return "", nil, fmt.Errorf("%s membawa primary key %s dua kali", konteks, ketemu)
			}
			nilai[ketemu] = v
		}
		syarat := make([]string, len(pk))
		args := make([]any, len(pk))
		for i, c := range pk {
			v, ok := nilai[c.Name]
			if !ok {
				return "", nil, fmt.Errorf("primary key %s tidak ikut dikirim", c.Name)
			}
			syarat[i] = s.kutip(c.Name) + " = ?"
			args[i] = v
		}
		return strings.Join(syarat, " AND "), args, nil
	}

	type operasi struct {
		q       string
		args    []any
		konteks string
	}
	var ops []operasi
	for i, d := range req.Deletes {
		where, args, err := syaratPK(d, fmt.Sprintf("hapus baris ke-%d", i+1))
		if err != nil {
			return 0, err
		}
		ops = append(ops, operasi{"DELETE FROM " + penuh + " WHERE " + where, args,
			"menghapus baris " + tabel.Name})
	}
	for _, ch := range req.Changes {
		kolom, ok := cariKolom(tabel, ch.Column)
		if !ok {
			return 0, fmt.Errorf("kolom %q tidak ada di tabel %s", ch.Column, tabel.Name)
		}
		where, argsPK, err := syaratPK(ch.PK, "perubahan kolom "+kolom.Name)
		if err != nil {
			return 0, err
		}
		args := []any{nil}
		if ch.Value != nil {
			args[0] = *ch.Value
		}
		ops = append(ops, operasi{"UPDATE " + penuh + " SET " + s.kutip(kolom.Name) +
			" = ? WHERE " + where, append(args, argsPK...),
			"menyimpan edit " + tabel.Name + "." + kolom.Name})
	}
	for n, ins := range req.Inserts {
		// Kanonikkan nama kolom; kolom tak disebut = default DB,
		// null eksplisit tetap NULL. Urutan kolom mengikuti skema.
		nilai := map[string]*string{}
		for k, v := range ins {
			kolom, ok := cariKolom(tabel, k)
			if !ok {
				return 0, fmt.Errorf("kolom %q tidak ada di tabel %s", k, tabel.Name)
			}
			if _, ganda := nilai[kolom.Name]; ganda {
				return 0, fmt.Errorf("baris baru ke-%d membawa kolom %s dua kali", n+1, kolom.Name)
			}
			nilai[kolom.Name] = v
		}
		if len(nilai) == 0 {
			q := "INSERT INTO " + penuh + " DEFAULT VALUES"
			if s.conn.Type == "mysql" {
				q = "INSERT INTO " + penuh + " () VALUES ()"
			}
			ops = append(ops, operasi{q, nil, "menambah baris " + tabel.Name})
			continue
		}
		var kolom, tanda []string
		var args []any
		for _, c := range tabel.Columns {
			v, ada := nilai[c.Name]
			if !ada {
				continue
			}
			kolom = append(kolom, s.kutip(c.Name))
			tanda = append(tanda, "?")
			if v == nil {
				args = append(args, nil)
			} else {
				args = append(args, *v)
			}
		}
		ops = append(ops, operasi{"INSERT INTO " + penuh + " (" + strings.Join(kolom, ", ") +
			") VALUES (" + strings.Join(tanda, ", ") + ")", args,
			"menambah baris " + tabel.Name})
	}

	ctx, batal := context.WithTimeout(context.Background(), timeoutQuery)
	defer batal()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	total := 0
	for _, op := range ops {
		res, err := tx.ExecContext(ctx, op.q, op.args...)
		if err != nil {
			return 0, fmt.Errorf("gagal %s dan seluruh perubahan dibatalkan: %w", op.konteks, err)
		}
		if n, err := res.RowsAffected(); err == nil {
			total += int(n)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("gagal commit perubahan: %w", err)
	}
	return total, nil
}
