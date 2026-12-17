package main

// sqlparse.go — pemecah statement + validator berbahaya backend.
//
// Scanner sadar: string '...' dan "...", identifier terkuotasi `...`,
// "...", [...], komentar --, # (MySQL), /* ... */. Komentar dan isi
// string TIDAK pernah dihitung sebagai kode (WHERE di komentar/string
// tidak menyelamatkan DELETE, titik koma di string tidak memecah).
//
// PENTING (beda dari scanner mockup): komentar kondisional MySQL
// /*! ... */ dan /*!40101 ... */ BENAR-BENAR dieksekusi server MySQL,
// jadi untuk dialek mysql isinya diperlakukan sebagai kode SQL hidup:
// /*! DELETE FROM produk */ kena validasi berbahaya dan ditolak
// read-only. Untuk SQLite itu komentar biasa (memang tidak dieksekusi).
//
// Aturan berbahaya:
//   - DELETE/UPDATE tanpa WHERE tingkat atas (kedalaman kurung 0;
//     WHERE di subquery tidak aman). Typo WERE otomatis kena.
//   - DELETE/UPDATE ... LIMIT n tanpa WHERE tetap berbahaya; pesan
//     menyebut hingga n baris dan baris mana yang kena tidak ditentukan.
//   - WHERE yang selalu benar: 1, angka bukan-nol, TRUE, 1=1 (angka
//     sama), NOT FALSE/0, termasuk dalam kurung, gabungan AND yang
//     semuanya selalu benar, dan OR yang salah satunya selalu benar.
//     WHERE 1=1 AND id=3 AMAN (syarat aslinya tetap membatasi).
//   - DROP dan TRUNCATE selalu.
//   - WITH ... DELETE/UPDATE dikenali (statement utama sesudah CTE),
//     DELETE alias dan multi-table DELETE p FROM ... dikenali.
// Pesan Danger TIDAK mengarang jumlah baris: backend tidak COUNT tiap
// validasi (bisa mahal di tabel besar), jadi bunyinya "semua baris"
// tanpa angka; frontend boleh menampilkan rowEstimate cache skema.
//
// Batas jujur: ini scanner token, bukan parser SQL penuh. DELIMITER
// kustom (stored procedure) belum didukung; statement sangat eksotis
// bisa salah dinilai, dan arah salahnya dipilih ke konfirmasi ekstra.

import (
	"fmt"
	"strconv"
	"strings"
)

type tokKind int

const (
	tokWord   tokKind = iota // kata telanjang, disimpan huruf besar
	tokIdent                 // identifier terkuotasi, nilai asli
	tokString                // string (isi tidak dipakai)
	tokNumber
	tokSymbol
)

type token struct {
	kind tokKind
	val  string
}

type parsedStatement struct {
	text   string
	tokens []token
	depth  []int // kedalaman kurung tiap token
}

// splitStatements memecah SQL per statement. dialect: "mysql"|"sqlite".
func splitStatements(sqlText, dialect string) []parsedStatement {
	var out []parsedStatement
	var toks []token
	start := 0 // awal teks statement berjalan
	i, n := 0, len(sqlText)
	condDepth := 0 // di dalam komentar kondisional MySQL /*! ... */

	flush := func(end int) {
		text := strings.TrimSpace(sqlText[start:end])
		if len(toks) > 0 && text != "" {
			out = append(out, buatStatement(text, toks))
		}
		toks = nil
	}
	mysql := dialect == "mysql"

	for i < n {
		c := sqlText[i]
		// Penutup komentar kondisional.
		if condDepth > 0 && c == '*' && i+1 < n && sqlText[i+1] == '/' {
			condDepth--
			i += 2
			continue
		}
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == '\v':
			i++
		case c == '-' && i+1 < n && sqlText[i+1] == '-':
			// Komentar baris. SQLite: -- selalu komentar; MySQL resmi
			// butuh spasi sesudahnya, tapi memperlakukannya selalu
			// komentar adalah arah aman (WHERE sesudah -- tidak dihitung).
			for i < n && sqlText[i] != '\n' {
				i++
			}
		case c == '#' && mysql:
			for i < n && sqlText[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < n && sqlText[i+1] == '*':
			if mysql && i+2 < n && sqlText[i+2] == '!' {
				// Komentar kondisional: kode hidup. Lewati /*! dan
				// angka versi opsional (mis. 40101).
				i += 3
				for i < n && sqlText[i] >= '0' && sqlText[i] <= '9' {
					i++
				}
				condDepth++
			} else {
				i += 2
				for i+1 < n && !(sqlText[i] == '*' && sqlText[i+1] == '/') {
					i++
				}
				if i+1 < n {
					i += 2
				} else {
					i = n
				}
			}
		case c == '\'' || c == '"':
			// String (MySQL) / string-atau-identifier (SQLite). Isi
			// tidak pernah jadi kode. Kutip ganda '' = escape; backslash
			// escape hanya di MySQL (SQLite tidak mengenalnya).
			quote := c
			i++
			mulai := i
			for i < n {
				if mysql && sqlText[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if sqlText[i] == quote {
					if i+1 < n && sqlText[i+1] == quote {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			if quote == '"' {
				// "..." adalah identifier di SQLite (string di MySQL);
				// sebagai tokIdent isinya tetap tidak pernah dihitung
				// kata kunci, tapi nama tabel bisa diekstrak.
				isi := sqlText[mulai:i]
				isi = strings.TrimSuffix(isi, "\"")
				toks = append(toks, token{tokIdent, strings.ReplaceAll(isi, "\"\"", "\"")})
			} else {
				toks = append(toks, token{tokString, ""})
			}
		case c == '`' || c == '[':
			closer := byte('`')
			if c == '[' {
				closer = ']'
			}
			i++
			var sb strings.Builder
			for i < n {
				if sqlText[i] == closer {
					if closer == '`' && i+1 < n && sqlText[i+1] == '`' {
						sb.WriteByte('`')
						i += 2
						continue
					}
					i++
					break
				}
				sb.WriteByte(sqlText[i])
				i++
			}
			toks = append(toks, token{tokIdent, sb.String()})
		case c == ';' && condDepth == 0:
			flush(i)
			i++
			start = i
		case c >= '0' && c <= '9':
			j := i
			for j < n && ((sqlText[j] >= '0' && sqlText[j] <= '9') || sqlText[j] == '.') {
				j++
			}
			toks = append(toks, token{tokNumber, sqlText[i:j]})
			i = j
		case c == '_' || c == '$' || c >= 0x80 || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			j := i
			for j < n {
				d := sqlText[j]
				if d == '_' || d == '$' || d >= 0x80 || (d >= 'a' && d <= 'z') || (d >= 'A' && d <= 'Z') || (d >= '0' && d <= '9') {
					j++
				} else {
					break
				}
			}
			toks = append(toks, token{tokWord, strings.ToUpper(sqlText[i:j])})
			i = j
		default:
			toks = append(toks, token{tokSymbol, string(c)})
			i++
		}
	}
	flush(n)
	return out
}

func buatStatement(text string, toks []token) parsedStatement {
	depth := make([]int, len(toks))
	d := 0
	for i, t := range toks {
		if t.kind == tokSymbol && t.val == ")" && d > 0 {
			d--
		}
		depth[i] = d
		if t.kind == tokSymbol && t.val == "(" {
			d++
		}
	}
	return parsedStatement{text: text, tokens: toks, depth: depth}
}

// kataUtama mengembalikan kata kunci statement utama dan indeksnya.
// WITH ... : statement utama adalah SELECT/INSERT/UPDATE/DELETE/VALUES
// pertama di kedalaman 0 (badan CTE selalu di dalam kurung).
func (s parsedStatement) kataUtama() (string, int) {
	i := 0
	for i < len(s.tokens) && s.tokens[i].kind == tokSymbol && s.tokens[i].val == "(" {
		i++
	}
	if i >= len(s.tokens) || s.tokens[i].kind != tokWord {
		return "", -1
	}
	if s.tokens[i].val != "WITH" {
		return s.tokens[i].val, i
	}
	for j := i + 1; j < len(s.tokens); j++ {
		if s.depth[j] == 0 && s.tokens[j].kind == tokWord {
			switch s.tokens[j].val {
			case "SELECT", "INSERT", "UPDATE", "DELETE", "VALUES", "REPLACE":
				return s.tokens[j].val, j
			}
		}
	}
	return "WITH", i
}

func (s parsedStatement) cariKataAtas(dari int, kata string) int {
	for j := dari; j < len(s.tokens); j++ {
		if s.depth[j] == 0 && s.tokens[j].kind == tokWord && s.tokens[j].val == kata {
			return j
		}
	}
	return -1
}

// namaDi membaca nama (mungkin db.tabel / `db`.`tabel`) mulai indeks i;
// mengembalikan komponen terakhir. "" bila bukan nama.
func (s parsedStatement) namaDi(i int) string {
	nama := ""
	for i < len(s.tokens) {
		t := s.tokens[i]
		if t.kind == tokIdent {
			nama = t.val
		} else if t.kind == tokWord {
			nama = strings.ToLower(t.val)
			// Kata telanjang disimpan huruf besar; nama tabel MySQL
			// bisa peka huruf di Linux, tapi ini hanya untuk pesan
			// konfirmasi — SQL yang dijalankan tetap teks asli.
			if orig := s.namaAsli(t.val); orig != "" {
				nama = orig
			}
		} else {
			break
		}
		i++
		if i+1 < len(s.tokens) && s.tokens[i].kind == tokSymbol && s.tokens[i].val == "." {
			i++
			continue
		}
		break
	}
	return nama
}

// namaAsli mencari ejaan asli sebuah kata di teks statement (untuk pesan).
func (s parsedStatement) namaAsli(upper string) string {
	up := strings.ToUpper(s.text)
	idx := strings.Index(up, upper)
	if idx < 0 || idx+len(upper) > len(s.text) {
		return ""
	}
	return s.text[idx : idx+len(upper)]
}

func (s parsedStatement) tabelDelete(dari int) string {
	if j := s.cariKataAtas(dari, "FROM"); j >= 0 {
		return s.namaDi(j + 1)
	}
	return ""
}

func (s parsedStatement) tabelUpdate(dari int) string {
	i := dari + 1
	for i < len(s.tokens) && s.tokens[i].kind == tokWord &&
		(s.tokens[i].val == "LOW_PRIORITY" || s.tokens[i].val == "IGNORE" || s.tokens[i].val == "ONLY" ||
			s.tokens[i].val == "OR" || s.tokens[i].val == "REPLACE" || s.tokens[i].val == "ABORT" ||
			s.tokens[i].val == "FAIL" || s.tokens[i].val == "ROLLBACK") {
		i++
	}
	return s.namaDi(i)
}

// limitAtas mengembalikan angka LIMIT tingkat atas, -1 bila tidak ada.
func (s parsedStatement) limitAtas(dari int) int64 {
	j := s.cariKataAtas(dari, "LIMIT")
	if j < 0 || j+1 >= len(s.tokens) || s.tokens[j+1].kind != tokNumber {
		return -1
	}
	v, err := strconv.ParseInt(s.tokens[j+1].val, 10, 64)
	if err != nil {
		return -1
	}
	return v
}

// selaluBenar menilai potongan token ekspresi WHERE.
func selaluBenar(toks []token) bool {
	toks = kupasKurung(toks)
	if len(toks) == 0 {
		return false
	}
	if bagian := pisahKata(toks, "OR"); len(bagian) > 1 {
		for _, b := range bagian {
			if selaluBenar(b) {
				return true
			}
		}
		return false
	}
	if bagian := pisahKata(toks, "AND"); len(bagian) > 1 {
		for _, b := range bagian {
			if !selaluBenar(b) {
				return false
			}
		}
		return true
	}
	switch {
	case len(toks) == 1 && toks[0].kind == tokWord && toks[0].val == "TRUE":
		return true
	case len(toks) == 1 && toks[0].kind == tokNumber:
		f, err := strconv.ParseFloat(toks[0].val, 64)
		return err == nil && f != 0
	case len(toks) == 2 && toks[0].kind == tokWord && toks[0].val == "NOT":
		if toks[1].kind == tokWord && toks[1].val == "FALSE" {
			return true
		}
		if toks[1].kind == tokNumber {
			f, err := strconv.ParseFloat(toks[1].val, 64)
			return err == nil && f == 0
		}
	case len(toks) == 3 && toks[1].kind == tokSymbol && toks[1].val == "=" &&
		toks[0].kind == tokNumber && toks[2].kind == tokNumber:
		a, e1 := strconv.ParseFloat(toks[0].val, 64)
		b, e2 := strconv.ParseFloat(toks[2].val, 64)
		return e1 == nil && e2 == nil && a == b
	case len(toks) == 3 && toks[1].kind == tokSymbol && toks[1].val == "=" &&
		toks[0].kind == tokWord && toks[2].kind == tokWord &&
		toks[0].val == "TRUE" && toks[2].val == "TRUE":
		return true
	}
	return false
}

func kupasKurung(toks []token) []token {
	for len(toks) >= 2 && toks[0].kind == tokSymbol && toks[0].val == "(" {
		d := 0
		tutup := -1
		for i, t := range toks {
			if t.kind == tokSymbol && t.val == "(" {
				d++
			}
			if t.kind == tokSymbol && t.val == ")" {
				d--
				if d == 0 {
					tutup = i
					break
				}
			}
		}
		if tutup != len(toks)-1 {
			break
		}
		toks = toks[1 : len(toks)-1]
	}
	return toks
}

// pisahKata memecah di kata kunci kedalaman relatif 0.
func pisahKata(toks []token, kata string) [][]token {
	var out [][]token
	d, mulai := 0, 0
	for i, t := range toks {
		if t.kind == tokSymbol && t.val == "(" {
			d++
		}
		if t.kind == tokSymbol && t.val == ")" {
			d--
		}
		if d == 0 && t.kind == tokWord && t.val == kata {
			out = append(out, toks[mulai:i])
			mulai = i + 1
		}
	}
	if len(out) == 0 {
		return [][]token{toks}
	}
	return append(out, toks[mulai:])
}

// nilaiBahaya mengembalikan Danger bila statement berbahaya, nil bila aman.
func nilaiBahaya(s parsedStatement) *Danger {
	kata, idx := s.kataUtama()
	switch kata {
	case "DELETE", "UPDATE":
		tabel := ""
		if kata == "DELETE" {
			tabel = s.tabelDelete(idx)
		} else {
			tabel = s.tabelUpdate(idx)
		}
		aksi := "dihapus"
		if kata == "UPDATE" {
			aksi = "berubah"
		}
		diTabel := ""
		if tabel != "" {
			diTabel = " di tabel " + tabel
		}
		where := s.cariKataAtas(idx, "WHERE")
		if where < 0 {
			kind := "delete_no_where"
			if kata == "UPDATE" {
				kind = "update_no_where"
			}
			pesan := fmt.Sprintf("Semua baris%s akan %s karena tidak ada WHERE.", diTabel, aksi)
			if lim := s.limitAtas(idx); lim >= 0 {
				pesan = fmt.Sprintf("Hingga %d baris%s akan %s, dan baris mana yang kena tidak ditentukan karena tidak ada WHERE.", lim, diTabel, aksi)
			}
			return &Danger{Statement: s.text, Kind: kind, Table: tabel,
				Reason: kata + " tanpa WHERE" + diTabel, Message: pesan}
		}
		// Ekspresi WHERE sampai kata kunci penutup tingkat atas.
		akhir := len(s.tokens)
		for j := where + 1; j < len(s.tokens); j++ {
			if s.depth[j] == 0 && s.tokens[j].kind == tokWord {
				switch s.tokens[j].val {
				case "ORDER", "GROUP", "LIMIT", "HAVING", "RETURNING", "UNION", "WINDOW", "INTO":
					akhir = j
				}
				if akhir != len(s.tokens) {
					break
				}
			}
		}
		if selaluBenar(s.tokens[where+1 : akhir]) {
			pesan := fmt.Sprintf("WHERE-nya selalu benar, jadi semua baris%s akan %s.", diTabel, aksi)
			if lim := s.limitAtas(idx); lim >= 0 {
				pesan = fmt.Sprintf("WHERE-nya selalu benar. Hingga %d baris%s akan %s, dan baris mana yang kena tidak ditentukan.", lim, diTabel, aksi)
			}
			return &Danger{Statement: s.text, Kind: "where_always_true", Table: tabel,
				Reason: kata + " dengan WHERE yang selalu benar" + diTabel, Message: pesan}
		}
		return nil
	case "DROP":
		i := idx + 1
		objek := ""
		if i < len(s.tokens) && s.tokens[i].kind == tokWord {
			objek = s.tokens[i].val
			i++
			if objek == "TEMPORARY" && i < len(s.tokens) && s.tokens[i].kind == tokWord {
				objek = s.tokens[i].val
				i++
			}
		}
		for i < len(s.tokens) && s.tokens[i].kind == tokWord &&
			(s.tokens[i].val == "IF" || s.tokens[i].val == "EXISTS") {
			i++
		}
		nama := s.namaDi(i)
		pesan := "Objek ini akan dihapus permanen beserta isinya."
		if objek == "DATABASE" || objek == "SCHEMA" {
			pesan = "Database ini akan dihapus permanen beserta semua tabel dan isinya."
		} else if objek == "TABLE" {
			pesan = "Tabel ini akan dihapus permanen beserta semua barisnya."
		}
		alasan := "DROP"
		if objek != "" {
			alasan += " " + objek
		}
		if nama != "" {
			alasan += " " + nama
		}
		return &Danger{Statement: s.text, Kind: "drop", Table: nama, Reason: alasan, Message: pesan}
	case "TRUNCATE":
		i := idx + 1
		if i < len(s.tokens) && s.tokens[i].kind == tokWord && s.tokens[i].val == "TABLE" {
			i++
		}
		nama := s.namaDi(i)
		alasan := "TRUNCATE"
		if nama != "" {
			alasan += " tabel " + nama
		}
		return &Danger{Statement: s.text, Kind: "truncate", Table: nama, Reason: alasan,
			Message: "Semua baris di tabel ini akan dikosongkan."}
	}
	return nil
}

// pragmaBaca: PRAGMA tanpa "=" dan bukan pragma penyetel berargumen.
func (s parsedStatement) pragmaBaca(idx int) bool {
	for _, t := range s.tokens[idx:] {
		if t.kind == tokSymbol && t.val == "=" {
			return false
		}
	}
	// Nama pragma (mungkin skema.nama).
	i := idx + 1
	nama := ""
	for i < len(s.tokens) && (s.tokens[i].kind == tokWord || s.tokens[i].kind == tokIdent ||
		(s.tokens[i].kind == tokSymbol && s.tokens[i].val == ".")) {
		if s.tokens[i].kind != tokSymbol {
			nama = strings.ToUpper(s.tokens[i].val)
		}
		i++
	}
	berargumen := i < len(s.tokens) && s.tokens[i].kind == tokSymbol && s.tokens[i].val == "("
	switch nama {
	case "OPTIMIZE", "INCREMENTAL_VACUUM", "SHRINK_MEMORY", "WAL_CHECKPOINT":
		return false
	}
	if berargumen {
		switch nama {
		case "JOURNAL_MODE", "SYNCHRONOUS", "FOREIGN_KEYS", "USER_VERSION",
			"APPLICATION_ID", "ENCODING", "PAGE_SIZE", "AUTO_VACUUM",
			"WRITABLE_SCHEMA", "REVERSE_UNORDERED_SELECTS", "CACHE_SIZE",
			"MMAP_SIZE", "TEMP_STORE", "LOCKING_MODE", "SECURE_DELETE",
			"BUSY_TIMEOUT", "QUERY_ONLY", "LEGACY_FILE_FORMAT", "MAX_PAGE_COUNT":
			return false
		}
	}
	return true
}

// statementTulis: daftar-izin. Yang boleh di read-only hanya bacaan
// jelas; sisanya (INSERT/UPDATE/DELETE/REPLACE/CREATE/ALTER/DROP/
// TRUNCATE/GRANT/VACUUM/ATTACH/SET/dll.) dianggap tulis.
func statementTulis(s parsedStatement) bool {
	kata, idx := s.kataUtama()
	switch kata {
	case "SELECT":
		// SELECT ... INTO OUTFILE/DUMPFILE menulis file di server.
		for j := idx; j < len(s.tokens); j++ {
			if s.depth[j] == 0 && s.tokens[j].kind == tokWord &&
				(s.tokens[j].val == "OUTFILE" || s.tokens[j].val == "DUMPFILE") {
				return true
			}
		}
		return false
	case "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "USE":
		return false
	case "PRAGMA":
		return !s.pragmaBaca(idx)
	}
	return true
}

// statementQuery: dijalankan lewat Query (mengembalikan baris).
func statementQuery(s parsedStatement) bool {
	kata, _ := s.kataUtama()
	switch kata {
	case "SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "PRAGMA", "TABLE", "VALUES":
		return true
	case "INSERT", "UPDATE", "DELETE", "REPLACE":
		return s.cariKataAtas(0, "RETURNING") >= 0
	}
	return false
}

// statementEksporUlangAman: bolehkah statement ini dijalankan ULANG
// otomatis oleh ekspor untuk mengambil semua baris? Hanya bacaan murni.
// Daftar-izin ketat; ragu = false (ekspor jatuh ke baris termuat +
// peringatan, tidak pernah mengubah data dua kali). Yang ditolak walau
// mengembalikan baris: INSERT/UPDATE/DELETE/REPLACE ... RETURNING,
// SELECT ... INTO (OUTFILE/DUMPFILE/@variabel/tabel), SELECT ... FOR
// UPDATE / LOCK IN SHARE MODE (mengunci), penugasan @x := ..., variabel
// pengguna @x (nilainya dari sesi lama tidak ikut ke koneksi ekspor),
// fungsi berefek samping (GET_LOCK dkk), dan EXPLAIN ANALYZE (di MySQL
// benar-benar mengeksekusi statement di dalamnya).
func statementEksporUlangAman(s parsedStatement) bool {
	kata, idx := s.kataUtama()
	switch kata {
	case "SELECT", "VALUES", "TABLE", "SHOW", "DESCRIBE", "DESC":
	case "EXPLAIN":
		for j := idx + 1; j < len(s.tokens) && j <= idx+2; j++ {
			if s.tokens[j].kind == tokWord && s.tokens[j].val == "ANALYZE" {
				return false
			}
		}
	case "PRAGMA":
		if !s.pragmaBaca(idx) {
			return false
		}
	default:
		return false
	}
	if statementTulis(s) && kata != "TABLE" && kata != "VALUES" {
		return false
	}
	for j, t := range s.tokens {
		if t.kind == tokSymbol && t.val == "@" {
			// @@variabel sistem juga ditolak: arah aman, jatuh ke
			// baris termuat saja.
			return false
		}
		if t.kind != tokWord {
			continue
		}
		switch t.val {
		case "INSERT", "UPDATE", "DELETE", "REPLACE", "DROP", "TRUNCATE",
			"CREATE", "ALTER", "GRANT", "REVOKE", "INTO", "OUTFILE",
			"DUMPFILE", "GET_LOCK", "RELEASE_LOCK", "IS_FREE_LOCK",
			"IS_USED_LOCK", "LOAD_FILE", "BENCHMARK":
			return false
		case "FOR":
			// SELECT ... FOR UPDATE / FOR SHARE mengunci baris.
			if j+1 < len(s.tokens) && s.tokens[j+1].kind == tokWord &&
				(s.tokens[j+1].val == "UPDATE" || s.tokens[j+1].val == "SHARE" ||
					s.tokens[j+1].val == "NO") {
				return false
			}
		case "LOCK":
			if j+2 < len(s.tokens) && s.tokens[j+1].kind == tokWord &&
				s.tokens[j+1].val == "IN" {
				return false
			}
		}
	}
	return true
}
