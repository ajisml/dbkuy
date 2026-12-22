package main

// models.go — tipe binding PERSIS KONTRAK.md + KONTRAK-v0.2.md. Semua JSON camelCase.
// Sel NULL = null (*string). Slice selalu diinisialisasi non-nil oleh
// backend supaya JSON-nya [] bukan null.

const versiApp = "0.2.4"

type Connection struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"` // "mysql" | "sqlite"
	Host          string `json:"host"`
	Port          int    `json:"port"`
	User          string `json:"user"`
	Database      string `json:"database"`
	SSL           bool   `json:"ssl"`
	File          string `json:"file"`
	ReadOnly      bool   `json:"readOnly"`
	Production    bool   `json:"production"`
	PasswordSaved bool   `json:"passwordSaved"`
}

// ConnectionInput = Connection + password. Password kosong saat edit
// berarti pertahankan password yang sudah tersimpan.
type ConnectionInput struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	User          string `json:"user"`
	Database      string `json:"database"`
	SSL           bool   `json:"ssl"`
	File          string `json:"file"`
	ReadOnly      bool   `json:"readOnly"`
	Production    bool   `json:"production"`
	PasswordSaved bool   `json:"passwordSaved"`
	Password      string `json:"password"`
}

func (in ConnectionInput) connection() Connection {
	return Connection{
		ID: in.ID, Name: in.Name, Type: in.Type, Host: in.Host, Port: in.Port,
		User: in.User, Database: in.Database, SSL: in.SSL, File: in.File,
		ReadOnly: in.ReadOnly, Production: in.Production,
	}
}

type HistoryItem struct {
	ID       string `json:"id"`
	Time     string `json:"time"` // RFC3339
	ConnID   string `json:"connId"`
	ConnName string `json:"connName"`
	Database string `json:"database"`
	SQL      string `json:"sql"`
	OK       bool   `json:"ok"`
	Error    string `json:"error"`
}

type Bootstrap struct {
	Connections []Connection  `json:"connections"`
	History     []HistoryItem `json:"history"`
	Theme       string        `json:"theme"`
	Version     string        `json:"version"`
	ConfigDir   string        `json:"configDir"`
}

type ConnectResult struct {
	Connection    Connection `json:"connection"`
	Databases     []string   `json:"databases"`
	Database      string     `json:"database"`
	ServerVersion string     `json:"serverVersion"`
}

type ColumnInfo struct {
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Nullable bool    `json:"nullable"`
	PK       bool    `json:"pk"`
	PKPos    int     `json:"pkPos"`
	Default  *string `json:"default"`
	Extra    string  `json:"extra"`
}

type TableInfo struct {
	Name        string       `json:"name"`
	Kind        string       `json:"kind"`        // "table" | "view"
	RowEstimate int64        `json:"rowEstimate"` // -1 = tak diketahui
	Columns     []ColumnInfo `json:"columns"`
}

// SchemaObject: trigger (SQLite+MySQL) dan procedure/function (MySQL).
// Table hanya terisi untuk trigger, selain itu "".
type SchemaObject struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"` // "trigger" | "procedure" | "function"
	Table string `json:"table"`
}

type Schema struct {
	Database string         `json:"database"`
	Tables   []TableInfo    `json:"tables"`
	Objects  []SchemaObject `json:"objects"`
}

type IndexInfo struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique"`
}

type ForeignKey struct {
	Name      string `json:"name"`
	Column    string `json:"column"`
	RefTable  string `json:"refTable"`
	RefColumn string `json:"refColumn"`
}

type Structure struct {
	Table       string       `json:"table"`
	Kind        string       `json:"kind"`
	Columns     []ColumnInfo `json:"columns"`
	Indexes     []IndexInfo  `json:"indexes"`
	ForeignKeys []ForeignKey `json:"foreignKeys"`
	DDL         string       `json:"ddl"`
}

type ResultColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type StatementResult struct {
	Statement    string         `json:"statement"`
	Columns      []ResultColumn `json:"columns"`
	Rows         [][]*string    `json:"rows"`
	RowsAffected int64          `json:"rowsAffected"`
	DurationMs   int64          `json:"durationMs"`
	Error        string         `json:"error"`
	Truncated    bool           `json:"truncated"`
	IsQuery      bool           `json:"isQuery"`
	// Database efektif saat statement ini jalan (mengikuti USE di
	// batch yang sama). ExportAll: statement baca yang aman dijalankan
	// ulang backend untuk ekspor SEMUA baris; false = ekspor hanya
	// baris termuat (mis. INSERT ... RETURNING tidak diulang).
	Database  string `json:"database"`
	ExportAll bool   `json:"exportAll"`
}

type Danger struct {
	Statement string `json:"statement"`
	Kind      string `json:"kind"` // delete_no_where|update_no_where|where_always_true|drop|truncate
	Table     string `json:"table"`
	Reason    string `json:"reason"`
	Message   string `json:"message"`
}

type ExecuteRequest struct {
	ConnID          string `json:"connId"`
	Database        string `json:"database"`
	SQL             string `json:"sql"`
	ConfirmedDanger bool   `json:"confirmedDanger"`
}

type ExecuteResponse struct {
	Results           []StatementResult `json:"results"`
	Dangers           []Danger          `json:"dangers"`
	NeedsConfirmation bool              `json:"needsConfirmation"`
}

// TableFilter: satu syarat saring data. Banyak filter digabung AND.
// Value diabaikan untuk isnull/notnull; contains = LIKE %nilai% dengan
// escape % _ \ + ESCAPE. Kolom divalidasi skema, nilai selalu parameter.
type TableFilter struct {
	Column   string `json:"column"`
	Operator string `json:"operator"` // eq|ne|lt|gt|lte|gte|contains|isnull|notnull
	Value    string `json:"value"`
}

type TableDataRequest struct {
	ConnID     string        `json:"connId"`
	Database   string        `json:"database"`
	Table      string        `json:"table"`
	Page       int           `json:"page"` // 1-based; 0 diperlakukan sebagai 1
	PageSize   int           `json:"pageSize"`
	SortColumn string        `json:"sortColumn"`
	SortDir    string        `json:"sortDir"`
	Filters    []TableFilter `json:"filters"` // boleh kosong/null
}

type TableData struct {
	Columns  []ColumnInfo `json:"columns"`
	Rows     [][]*string  `json:"rows"`
	Total    int64        `json:"total"`
	Page     int          `json:"page"`
	PageSize int          `json:"pageSize"`
}

type EditChange struct {
	PK     map[string]string `json:"pk"`
	Column string            `json:"column"`
	Value  *string           `json:"value"`
}

// SaveEditsRequest: changes+inserts+deletes dalam SATU transaksi.
// Insert: kolom tak disebut memakai default DB, nilai null eksplisit =
// NULL. Delete wajib membawa primary key lengkap. Tabel tanpa PK hanya
// boleh inserts; view dan read-only ditolak semuanya.
type SaveEditsRequest struct {
	ConnID   string               `json:"connId"`
	Database string               `json:"database"`
	Table    string               `json:"table"`
	Changes  []EditChange         `json:"changes"`
	Inserts  []map[string]*string `json:"inserts"`
	Deletes  []map[string]string  `json:"deletes"`
}

type ExportRequest struct {
	Format        string      `json:"format"` // "csv" | "json" | "sql"
	SuggestedName string      `json:"suggestedName"`
	Columns       []string    `json:"columns"`
	Rows          [][]*string `json:"rows"`
	// Untuk sql: Table = nama tabel tujuan (tetap dikutip aman),
	// ColumnTypes sejajar Columns (boleh kosong), ConnID menentukan
	// dialek (kosong = sqlite/standar).
	ConnID      string   `json:"connId"`
	Table       string   `json:"table"`
	ColumnTypes []string `json:"columnTypes"`
}

// ExportTableRequest: backend membaca ulang dari DB dengan filter/sort
// yang sama (bukan halaman di layar) dan men-stream SEMUA baris yang
// cocok ke file (csv/json/sql, tanpa batas jumlah baris).
type ExportTableRequest struct {
	ConnID     string        `json:"connId"`
	Database   string        `json:"database"`
	Table      string        `json:"table"`
	Format     string        `json:"format"` // "csv" | "json" | "sql"
	Filters    []TableFilter `json:"filters"`
	SortColumn string        `json:"sortColumn"`
	SortDir    string        `json:"sortDir"`
}

// ExportResult hasil ekspor streaming. Path "" = dialog dibatalkan.
// Warning terisi bila yang diekspor hanya baris termuat (statement
// tulis RETURNING tidak dijalankan ulang).
type ExportResult struct {
	Path    string `json:"path"`
	Rows    int64  `json:"rows"`
	Warning string `json:"warning"`
}

// ExportQueryRequest: ekspor hasil satu statement query. Statement
// baca dijalankan ulang backend di koneksi/database yang sama dan
// di-stream semua barisnya; Rows/Columns hanya dipakai sebagai
// cadangan baris termuat untuk statement yang tidak aman diulang.
type ExportQueryRequest struct {
	ConnID        string      `json:"connId"`
	Database      string      `json:"database"`
	Statement     string      `json:"statement"`
	Format        string      `json:"format"` // "csv" | "json"
	SuggestedName string      `json:"suggestedName"`
	Columns       []string    `json:"columns"`
	Rows          [][]*string `json:"rows"`
}

type ColumnStatsRequest struct {
	ConnID   string        `json:"connId"`
	Database string        `json:"database"`
	Table    string        `json:"table"`
	Column   string        `json:"column"`
	Filters  []TableFilter `json:"filters"`
}

// ColumnStats dihitung di server dengan filter aktif. Empty = jumlah
// NULL, Unique = COUNT(DISTINCT kolom) (NULL tidak dihitung), Avg/Sum
// hanya untuk kolom numerik, selain itu null.
type ColumnStats struct {
	Column  string  `json:"column"`
	Type    string  `json:"type"`
	Numeric bool    `json:"numeric"`
	Total   int64   `json:"total"`
	Empty   int64   `json:"empty"`
	Unique  int64   `json:"unique"`
	Min     *string `json:"min"`
	Max     *string `json:"max"`
	Avg     *string `json:"avg"`
	Sum     *string `json:"sum"`
}

// CSVPreview: Rows = maks 20 baris pertama apa adanya (termasuk header
// bila ada). Path "" = dialog dibatalkan. Batas 20 MB / 100.000 baris.
type CSVPreview struct {
	Path        string     `json:"path"`
	FileName    string     `json:"fileName"`
	SizeBytes   int64      `json:"sizeBytes"`
	TotalRows   int        `json:"totalRows"`
	ColumnCount int        `json:"columnCount"`
	Rows        [][]string `json:"rows"`
}

// ImportCSVRequest: Mapping sejajar kolom CSV (nama kolom tabel atau
// "" = lewati). Sel kosong = NULL. Satu transaksi.
type ImportCSVRequest struct {
	ConnID    string   `json:"connId"`
	Database  string   `json:"database"`
	Table     string   `json:"table"`
	Path      string   `json:"path"`
	HasHeader bool     `json:"hasHeader"`
	Mapping   []string `json:"mapping"`
}

type SQLFile struct {
	Path    string `json:"path"` // "" = dibatalkan
	Name    string `json:"name"`
	Content string `json:"content"`
}

type ScriptInfo struct {
	Name     string `json:"name"`
	Modified string `json:"modified"` // RFC3339
}

type ExportTextRequest struct {
	SuggestedName string `json:"suggestedName"`
	Content       string `json:"content"`
	Kind          string `json:"kind"` // "sql" | "svg" | "text"
}

type ERDTable struct {
	Name        string       `json:"name"`
	Kind        string       `json:"kind"`
	Columns     []ColumnInfo `json:"columns"`
	ForeignKeys []ForeignKey `json:"foreignKeys"`
}

type ERD struct {
	Database string     `json:"database"`
	Tables   []ERDTable `json:"tables"`
}

type SearchDataRequest struct {
	ConnID   string `json:"connId"`
	Database string `json:"database"`
	Keyword  string `json:"keyword"`
}

type SearchHit struct {
	Table    string   `json:"table"`
	Kind     string   `json:"kind"`
	Column   string   `json:"column"`
	Count    int64    `json:"count"`
	Examples []string `json:"examples"`
}

// SearchDataResult: Truncated true bila batas 200 tabel tercapai atau
// timeout keseluruhan 60 detik habis sebelum semua tabel dicari.
type SearchDataResult struct {
	Hits           []SearchHit `json:"hits"`
	TablesSearched int         `json:"tablesSearched"`
	TablesSkipped  int         `json:"tablesSkipped"`
	Truncated      bool        `json:"truncated"`
}
