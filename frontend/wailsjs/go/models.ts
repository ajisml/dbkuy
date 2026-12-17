export namespace main {
	
	export class HistoryItem {
	    id: string;
	    time: string;
	    connId: string;
	    connName: string;
	    database: string;
	    sql: string;
	    ok: boolean;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new HistoryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.connId = source["connId"];
	        this.connName = source["connName"];
	        this.database = source["database"];
	        this.sql = source["sql"];
	        this.ok = source["ok"];
	        this.error = source["error"];
	    }
	}
	export class Connection {
	    id: string;
	    name: string;
	    type: string;
	    host: string;
	    port: number;
	    user: string;
	    database: string;
	    ssl: boolean;
	    file: string;
	    readOnly: boolean;
	    production: boolean;
	    passwordSaved: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Connection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.type = source["type"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.database = source["database"];
	        this.ssl = source["ssl"];
	        this.file = source["file"];
	        this.readOnly = source["readOnly"];
	        this.production = source["production"];
	        this.passwordSaved = source["passwordSaved"];
	    }
	}
	export class Bootstrap {
	    connections: Connection[];
	    history: HistoryItem[];
	    theme: string;
	    version: string;
	    configDir: string;
	
	    static createFrom(source: any = {}) {
	        return new Bootstrap(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connections = this.convertValues(source["connections"], Connection);
	        this.history = this.convertValues(source["history"], HistoryItem);
	        this.theme = source["theme"];
	        this.version = source["version"];
	        this.configDir = source["configDir"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CSVPreview {
	    path: string;
	    fileName: string;
	    sizeBytes: number;
	    totalRows: number;
	    columnCount: number;
	    rows: string[][];
	
	    static createFrom(source: any = {}) {
	        return new CSVPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.fileName = source["fileName"];
	        this.sizeBytes = source["sizeBytes"];
	        this.totalRows = source["totalRows"];
	        this.columnCount = source["columnCount"];
	        this.rows = source["rows"];
	    }
	}
	export class ColumnInfo {
	    name: string;
	    type: string;
	    nullable: boolean;
	    pk: boolean;
	    pkPos: number;
	    default?: string;
	    extra: string;
	
	    static createFrom(source: any = {}) {
	        return new ColumnInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.nullable = source["nullable"];
	        this.pk = source["pk"];
	        this.pkPos = source["pkPos"];
	        this.default = source["default"];
	        this.extra = source["extra"];
	    }
	}
	export class ColumnStats {
	    column: string;
	    type: string;
	    numeric: boolean;
	    total: number;
	    empty: number;
	    unique: number;
	    min?: string;
	    max?: string;
	    avg?: string;
	    sum?: string;
	
	    static createFrom(source: any = {}) {
	        return new ColumnStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.column = source["column"];
	        this.type = source["type"];
	        this.numeric = source["numeric"];
	        this.total = source["total"];
	        this.empty = source["empty"];
	        this.unique = source["unique"];
	        this.min = source["min"];
	        this.max = source["max"];
	        this.avg = source["avg"];
	        this.sum = source["sum"];
	    }
	}
	export class TableFilter {
	    column: string;
	    operator: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new TableFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.column = source["column"];
	        this.operator = source["operator"];
	        this.value = source["value"];
	    }
	}
	export class ColumnStatsRequest {
	    connId: string;
	    database: string;
	    table: string;
	    column: string;
	    filters: TableFilter[];
	
	    static createFrom(source: any = {}) {
	        return new ColumnStatsRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connId = source["connId"];
	        this.database = source["database"];
	        this.table = source["table"];
	        this.column = source["column"];
	        this.filters = this.convertValues(source["filters"], TableFilter);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ConnectResult {
	    connection: Connection;
	    databases: string[];
	    database: string;
	    serverVersion: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connection = this.convertValues(source["connection"], Connection);
	        this.databases = source["databases"];
	        this.database = source["database"];
	        this.serverVersion = source["serverVersion"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ConnectionInput {
	    id: string;
	    name: string;
	    type: string;
	    host: string;
	    port: number;
	    user: string;
	    database: string;
	    ssl: boolean;
	    file: string;
	    readOnly: boolean;
	    production: boolean;
	    passwordSaved: boolean;
	    password: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.type = source["type"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.database = source["database"];
	        this.ssl = source["ssl"];
	        this.file = source["file"];
	        this.readOnly = source["readOnly"];
	        this.production = source["production"];
	        this.passwordSaved = source["passwordSaved"];
	        this.password = source["password"];
	    }
	}
	export class Danger {
	    statement: string;
	    kind: string;
	    table: string;
	    reason: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Danger(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.statement = source["statement"];
	        this.kind = source["kind"];
	        this.table = source["table"];
	        this.reason = source["reason"];
	        this.message = source["message"];
	    }
	}
	export class ForeignKey {
	    name: string;
	    column: string;
	    refTable: string;
	    refColumn: string;
	
	    static createFrom(source: any = {}) {
	        return new ForeignKey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.column = source["column"];
	        this.refTable = source["refTable"];
	        this.refColumn = source["refColumn"];
	    }
	}
	export class ERDTable {
	    name: string;
	    kind: string;
	    columns: ColumnInfo[];
	    foreignKeys: ForeignKey[];
	
	    static createFrom(source: any = {}) {
	        return new ERDTable(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.columns = this.convertValues(source["columns"], ColumnInfo);
	        this.foreignKeys = this.convertValues(source["foreignKeys"], ForeignKey);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ERD {
	    database: string;
	    tables: ERDTable[];
	
	    static createFrom(source: any = {}) {
	        return new ERD(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.database = source["database"];
	        this.tables = this.convertValues(source["tables"], ERDTable);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class EditChange {
	    pk: Record<string, string>;
	    column: string;
	    value?: string;
	
	    static createFrom(source: any = {}) {
	        return new EditChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pk = source["pk"];
	        this.column = source["column"];
	        this.value = source["value"];
	    }
	}
	export class ExecuteRequest {
	    connId: string;
	    database: string;
	    sql: string;
	    confirmedDanger: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExecuteRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connId = source["connId"];
	        this.database = source["database"];
	        this.sql = source["sql"];
	        this.confirmedDanger = source["confirmedDanger"];
	    }
	}
	export class ResultColumn {
	    name: string;
	    type: string;
	
	    static createFrom(source: any = {}) {
	        return new ResultColumn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	    }
	}
	export class StatementResult {
	    statement: string;
	    columns: ResultColumn[];
	    rows: string[][];
	    rowsAffected: number;
	    durationMs: number;
	    error: string;
	    truncated: boolean;
	    isQuery: boolean;
	    database: string;
	    exportAll: boolean;
	
	    static createFrom(source: any = {}) {
	        return new StatementResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.statement = source["statement"];
	        this.columns = this.convertValues(source["columns"], ResultColumn);
	        this.rows = source["rows"];
	        this.rowsAffected = source["rowsAffected"];
	        this.durationMs = source["durationMs"];
	        this.error = source["error"];
	        this.truncated = source["truncated"];
	        this.isQuery = source["isQuery"];
	        this.database = source["database"];
	        this.exportAll = source["exportAll"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ExecuteResponse {
	    results: StatementResult[];
	    dangers: Danger[];
	    needsConfirmation: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExecuteResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.results = this.convertValues(source["results"], StatementResult);
	        this.dangers = this.convertValues(source["dangers"], Danger);
	        this.needsConfirmation = source["needsConfirmation"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ExportQueryRequest {
	    connId: string;
	    database: string;
	    statement: string;
	    format: string;
	    suggestedName: string;
	    columns: string[];
	    rows: string[][];
	
	    static createFrom(source: any = {}) {
	        return new ExportQueryRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connId = source["connId"];
	        this.database = source["database"];
	        this.statement = source["statement"];
	        this.format = source["format"];
	        this.suggestedName = source["suggestedName"];
	        this.columns = source["columns"];
	        this.rows = source["rows"];
	    }
	}
	export class ExportRequest {
	    format: string;
	    suggestedName: string;
	    columns: string[];
	    rows: string[][];
	    connId: string;
	    table: string;
	    columnTypes: string[];
	
	    static createFrom(source: any = {}) {
	        return new ExportRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.format = source["format"];
	        this.suggestedName = source["suggestedName"];
	        this.columns = source["columns"];
	        this.rows = source["rows"];
	        this.connId = source["connId"];
	        this.table = source["table"];
	        this.columnTypes = source["columnTypes"];
	    }
	}
	export class ExportResult {
	    path: string;
	    rows: number;
	    warning: string;
	
	    static createFrom(source: any = {}) {
	        return new ExportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.rows = source["rows"];
	        this.warning = source["warning"];
	    }
	}
	export class ExportTableRequest {
	    connId: string;
	    database: string;
	    table: string;
	    format: string;
	    filters: TableFilter[];
	    sortColumn: string;
	    sortDir: string;
	
	    static createFrom(source: any = {}) {
	        return new ExportTableRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connId = source["connId"];
	        this.database = source["database"];
	        this.table = source["table"];
	        this.format = source["format"];
	        this.filters = this.convertValues(source["filters"], TableFilter);
	        this.sortColumn = source["sortColumn"];
	        this.sortDir = source["sortDir"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ExportTextRequest {
	    suggestedName: string;
	    content: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new ExportTextRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.suggestedName = source["suggestedName"];
	        this.content = source["content"];
	        this.kind = source["kind"];
	    }
	}
	
	
	export class ImportCSVRequest {
	    connId: string;
	    database: string;
	    table: string;
	    path: string;
	    hasHeader: boolean;
	    mapping: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportCSVRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connId = source["connId"];
	        this.database = source["database"];
	        this.table = source["table"];
	        this.path = source["path"];
	        this.hasHeader = source["hasHeader"];
	        this.mapping = source["mapping"];
	    }
	}
	export class IndexInfo {
	    name: string;
	    columns: string[];
	    unique: boolean;
	
	    static createFrom(source: any = {}) {
	        return new IndexInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.columns = source["columns"];
	        this.unique = source["unique"];
	    }
	}
	
	export class SQLFile {
	    path: string;
	    name: string;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new SQLFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.content = source["content"];
	    }
	}
	export class SaveEditsRequest {
	    connId: string;
	    database: string;
	    table: string;
	    changes: EditChange[];
	    inserts: any[];
	    deletes: any[];
	
	    static createFrom(source: any = {}) {
	        return new SaveEditsRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connId = source["connId"];
	        this.database = source["database"];
	        this.table = source["table"];
	        this.changes = this.convertValues(source["changes"], EditChange);
	        this.inserts = source["inserts"];
	        this.deletes = source["deletes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SchemaObject {
	    name: string;
	    kind: string;
	    table: string;
	
	    static createFrom(source: any = {}) {
	        return new SchemaObject(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.table = source["table"];
	    }
	}
	export class TableInfo {
	    name: string;
	    kind: string;
	    rowEstimate: number;
	    columns: ColumnInfo[];
	
	    static createFrom(source: any = {}) {
	        return new TableInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.rowEstimate = source["rowEstimate"];
	        this.columns = this.convertValues(source["columns"], ColumnInfo);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Schema {
	    database: string;
	    tables: TableInfo[];
	    objects: SchemaObject[];
	
	    static createFrom(source: any = {}) {
	        return new Schema(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.database = source["database"];
	        this.tables = this.convertValues(source["tables"], TableInfo);
	        this.objects = this.convertValues(source["objects"], SchemaObject);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ScriptInfo {
	    name: string;
	    modified: string;
	
	    static createFrom(source: any = {}) {
	        return new ScriptInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.modified = source["modified"];
	    }
	}
	export class SearchDataRequest {
	    connId: string;
	    database: string;
	    keyword: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchDataRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connId = source["connId"];
	        this.database = source["database"];
	        this.keyword = source["keyword"];
	    }
	}
	export class SearchHit {
	    table: string;
	    kind: string;
	    column: string;
	    count: number;
	    examples: string[];
	
	    static createFrom(source: any = {}) {
	        return new SearchHit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.table = source["table"];
	        this.kind = source["kind"];
	        this.column = source["column"];
	        this.count = source["count"];
	        this.examples = source["examples"];
	    }
	}
	export class SearchDataResult {
	    hits: SearchHit[];
	    tablesSearched: number;
	    tablesSkipped: number;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SearchDataResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hits = this.convertValues(source["hits"], SearchHit);
	        this.tablesSearched = source["tablesSearched"];
	        this.tablesSkipped = source["tablesSkipped"];
	        this.truncated = source["truncated"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Structure {
	    table: string;
	    kind: string;
	    columns: ColumnInfo[];
	    indexes: IndexInfo[];
	    foreignKeys: ForeignKey[];
	    ddl: string;
	
	    static createFrom(source: any = {}) {
	        return new Structure(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.table = source["table"];
	        this.kind = source["kind"];
	        this.columns = this.convertValues(source["columns"], ColumnInfo);
	        this.indexes = this.convertValues(source["indexes"], IndexInfo);
	        this.foreignKeys = this.convertValues(source["foreignKeys"], ForeignKey);
	        this.ddl = source["ddl"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableData {
	    columns: ColumnInfo[];
	    rows: string[][];
	    total: number;
	    page: number;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new TableData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.columns = this.convertValues(source["columns"], ColumnInfo);
	        this.rows = source["rows"];
	        this.total = source["total"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableDataRequest {
	    connId: string;
	    database: string;
	    table: string;
	    page: number;
	    pageSize: number;
	    sortColumn: string;
	    sortDir: string;
	    filters: TableFilter[];
	
	    static createFrom(source: any = {}) {
	        return new TableDataRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connId = source["connId"];
	        this.database = source["database"];
	        this.table = source["table"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.sortColumn = source["sortColumn"];
	        this.sortDir = source["sortDir"];
	        this.filters = this.convertValues(source["filters"], TableFilter);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

