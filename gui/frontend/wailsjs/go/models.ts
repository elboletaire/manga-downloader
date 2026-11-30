export namespace main {
	
	export class ChapterDTO {
	    index: number;
	    number: number;
	    title: string;
	    language: string;
	    group: string;
	    volume: number;
	    locked: boolean;
	    part?: string;
	    wholeTitle?: string;
	    unnumbered?: boolean;
	    linked?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ChapterDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.number = source["number"];
	        this.title = source["title"];
	        this.language = source["language"];
	        this.group = source["group"];
	        this.volume = source["volume"];
	        this.locked = source["locked"];
	        this.part = source["part"];
	        this.wholeTitle = source["wholeTitle"];
	        this.unnumbered = source["unnumbered"];
	        this.linked = source["linked"];
	    }
	}
	export class Message {
	    key: string;
	    args?: Record<string, any>;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new Message(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.args = source["args"];
	        this.text = source["text"];
	    }
	}
	export class FailureDTO {
	    label: string;
	    reason: string;
	    reasonMsg?: Message;
	
	    static createFrom(source: any = {}) {
	        return new FailureDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.reason = source["reason"];
	        this.reasonMsg = this.convertValues(source["reasonMsg"], Message);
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
	export class FilterDTO {
	    values: string[];
	    all: boolean;
	    selected: string;
	
	    static createFrom(source: any = {}) {
	        return new FilterDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.values = source["values"];
	        this.all = source["all"];
	        this.selected = source["selected"];
	    }
	}
	export class JobDTO {
	    title: string;
	    titleMsg?: Message;
	    tags: string;
	    number: number;
	    total: number;
	    done: number;
	    state: string;
	    reason: string;
	    reasonMsg?: Message;
	    status: string;
	    statusMsg?: Message;
	    volume: boolean;
	
	    static createFrom(source: any = {}) {
	        return new JobDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.titleMsg = this.convertValues(source["titleMsg"], Message);
	        this.tags = source["tags"];
	        this.number = source["number"];
	        this.total = source["total"];
	        this.done = source["done"];
	        this.state = source["state"];
	        this.reason = source["reason"];
	        this.reasonMsg = this.convertValues(source["reasonMsg"], Message);
	        this.status = source["status"];
	        this.statusMsg = this.convertValues(source["statusMsg"], Message);
	        this.volume = source["volume"];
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
	export class LibraryInvalidDTO {
	    reason: string;
	    reasonMsg?: Message;
	    key: string;
	    editable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LibraryInvalidDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.reason = source["reason"];
	        this.reasonMsg = this.convertValues(source["reasonMsg"], Message);
	        this.key = source["key"];
	        this.editable = source["editable"];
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
	export class LibraryResultDTO {
	    result: string;
	    saved: number;
	    failed: number;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new LibraryResultDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.result = source["result"];
	        this.saved = source["saved"];
	        this.failed = source["failed"];
	        this.error = source["error"];
	    }
	}
	export class LibraryEntryDTO {
	    id: number;
	    url: string;
	    host: string;
	    line: number;
	    title: string;
	    chapters: number;
	    updated: string;
	    last?: LibraryResultDTO;
	    files?: number;
	    existing: number;
	    locked: number;
	    latest: number;
	    lastSaved: string;
	    values: OptionsDTO;
	    volumes: string;
	    own: string[];
	    extra: SettingDTO[];
	    invalid?: LibraryInvalidDTO;
	    probing: boolean;
	    probeError: string;
	    probeErrorMsg?: Message;
	    fileTag: string;
	
	    static createFrom(source: any = {}) {
	        return new LibraryEntryDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.url = source["url"];
	        this.host = source["host"];
	        this.line = source["line"];
	        this.title = source["title"];
	        this.chapters = source["chapters"];
	        this.updated = source["updated"];
	        this.last = this.convertValues(source["last"], LibraryResultDTO);
	        this.files = source["files"];
	        this.existing = source["existing"];
	        this.locked = source["locked"];
	        this.latest = source["latest"];
	        this.lastSaved = source["lastSaved"];
	        this.values = this.convertValues(source["values"], OptionsDTO);
	        this.volumes = source["volumes"];
	        this.own = source["own"];
	        this.extra = this.convertValues(source["extra"], SettingDTO);
	        this.invalid = this.convertValues(source["invalid"], LibraryInvalidDTO);
	        this.probing = source["probing"];
	        this.probeError = source["probeError"];
	        this.probeErrorMsg = this.convertValues(source["probeErrorMsg"], Message);
	        this.fileTag = source["fileTag"];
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
	export class SettingDTO {
	    key: string;
	    value: string;
	    line: number;
	
	    static createFrom(source: any = {}) {
	        return new SettingDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.value = source["value"];
	        this.line = source["line"];
	    }
	}
	export class OptionsDTO {
	    outputDir: string;
	    format: string;
	    readingDirection: string;
	    packAs: string;
	    language: string;
	    scanlator: string;
	    convertImages: string;
	    jpegQuality: number;
	    concurrency: number;
	    concurrencyPages: number;
	    retry: number;
	    compress: boolean;
	    skipPages: string;
	    seriesFolder: boolean;
	    skipExisting: boolean;
	    filenameTemplate: string;
	    browserVisible: boolean;
	
	    static createFrom(source: any = {}) {
	        return new OptionsDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.outputDir = source["outputDir"];
	        this.format = source["format"];
	        this.readingDirection = source["readingDirection"];
	        this.packAs = source["packAs"];
	        this.language = source["language"];
	        this.scanlator = source["scanlator"];
	        this.convertImages = source["convertImages"];
	        this.jpegQuality = source["jpegQuality"];
	        this.concurrency = source["concurrency"];
	        this.concurrencyPages = source["concurrencyPages"];
	        this.retry = source["retry"];
	        this.compress = source["compress"];
	        this.skipPages = source["skipPages"];
	        this.seriesFolder = source["seriesFolder"];
	        this.skipExisting = source["skipExisting"];
	        this.filenameTemplate = source["filenameTemplate"];
	        this.browserVisible = source["browserVisible"];
	    }
	}
	export class LibraryValuesDTO {
	    values: OptionsDTO;
	    volumes: string;
	    own: string[];
	    extra: SettingDTO[];
	
	    static createFrom(source: any = {}) {
	        return new LibraryValuesDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.values = this.convertValues(source["values"], OptionsDTO);
	        this.volumes = source["volumes"];
	        this.own = source["own"];
	        this.extra = this.convertValues(source["extra"], SettingDTO);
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
	export class LibraryNoticeDTO {
	    added: number;
	    changed: number;
	    removed: number;
	
	    static createFrom(source: any = {}) {
	        return new LibraryNoticeDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = source["added"];
	        this.changed = source["changed"];
	        this.removed = source["removed"];
	    }
	}
	export class LibraryFileErrorDTO {
	    line: number;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new LibraryFileErrorDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.reason = source["reason"];
	    }
	}
	export class LibraryDTO {
	    path: string;
	    exists: boolean;
	    rev: string;
	    error?: LibraryFileErrorDTO;
	    notice?: LibraryNoticeDTO;
	    defaults: LibraryValuesDTO;
	    outputDir: string;
	    entries: LibraryEntryDTO[];
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new LibraryDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.exists = source["exists"];
	        this.rev = source["rev"];
	        this.error = this.convertValues(source["error"], LibraryFileErrorDTO);
	        this.notice = this.convertValues(source["notice"], LibraryNoticeDTO);
	        this.defaults = this.convertValues(source["defaults"], LibraryValuesDTO);
	        this.outputDir = source["outputDir"];
	        this.entries = this.convertValues(source["entries"], LibraryEntryDTO);
	        this.text = source["text"];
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
	
	export class LibraryFileDTO {
	    name: string;
	    size: number;
	    modTime: string;
	    isDir: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LibraryFileDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	        this.isDir = source["isDir"];
	    }
	}
	
	export class LibraryFilesDTO {
	    files: LibraryFileDTO[];
	    more: number;
	    shared: boolean;
	    known: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LibraryFilesDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = this.convertValues(source["files"], LibraryFileDTO);
	        this.more = source["more"];
	        this.shared = source["shared"];
	        this.known = source["known"];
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
	
	export class LibraryKeyDTO {
	    name: string;
	    field: string;
	    type: string;
	    default: string;
	    defaultsOnly: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LibraryKeyDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.field = source["field"];
	        this.type = source["type"];
	        this.default = source["default"];
	        this.defaultsOnly = source["defaultsOnly"];
	    }
	}
	
	
	export class LibraryRowDTO {
	    id: number;
	    title: string;
	    state: string;
	    saved: number;
	    failed: number;
	    existing: number;
	    locked: number;
	    fraction: number;
	    done: number;
	    total: number;
	    reason: string;
	    reasonMsg?: Message;
	    needsPerson: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LibraryRowDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.state = source["state"];
	        this.saved = source["saved"];
	        this.failed = source["failed"];
	        this.existing = source["existing"];
	        this.locked = source["locked"];
	        this.fraction = source["fraction"];
	        this.done = source["done"];
	        this.total = source["total"];
	        this.reason = source["reason"];
	        this.reasonMsg = this.convertValues(source["reasonMsg"], Message);
	        this.needsPerson = source["needsPerson"];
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
	export class LibrarySummaryDTO {
	    cancelled: boolean;
	    updated: number;
	    upToDate: number;
	    failed: number;
	    saved: number;
	    leftOut: number;
	    dir: string;
	    failures: FailureDTO[];
	    failedIDs: number[];
	
	    static createFrom(source: any = {}) {
	        return new LibrarySummaryDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cancelled = source["cancelled"];
	        this.updated = source["updated"];
	        this.upToDate = source["upToDate"];
	        this.failed = source["failed"];
	        this.saved = source["saved"];
	        this.leftOut = source["leftOut"];
	        this.dir = source["dir"];
	        this.failures = this.convertValues(source["failures"], FailureDTO);
	        this.failedIDs = source["failedIDs"];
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
	export class LibraryRunDTO {
	    running: boolean;
	    cancelling: boolean;
	    attended: boolean;
	    done: number;
	    total: number;
	    fraction: number;
	    rows: LibraryRowDTO[];
	    summary?: LibrarySummaryDTO;
	
	    static createFrom(source: any = {}) {
	        return new LibraryRunDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.cancelling = source["cancelling"];
	        this.attended = source["attended"];
	        this.done = source["done"];
	        this.total = source["total"];
	        this.fraction = source["fraction"];
	        this.rows = this.convertValues(source["rows"], LibraryRowDTO);
	        this.summary = this.convertValues(source["summary"], LibrarySummaryDTO);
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
	export class LibraryStateDTO {
	    count: number;
	    running: boolean;
	    failed: number;
	    finished: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LibraryStateDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.count = source["count"];
	        this.running = source["running"];
	        this.failed = source["failed"];
	        this.finished = source["finished"];
	    }
	}
	
	
	export class LogDTO {
	    level: string;
	    text: string;
	    msg?: Message;
	
	    static createFrom(source: any = {}) {
	        return new LogDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.text = source["text"];
	        this.msg = this.convertValues(source["msg"], Message);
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
	
	
	export class PrefsDTO {
	    uiLanguage?: string;
	    checkUpdates: boolean;
	    simpleStart: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PrefsDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.uiLanguage = source["uiLanguage"];
	        this.checkUpdates = source["checkUpdates"];
	        this.simpleStart = source["simpleStart"];
	    }
	}
	export class RunDTO {
	    chapters: number;
	    bundle: boolean;
	    volumes: boolean;
	    rows: number;
	
	    static createFrom(source: any = {}) {
	        return new RunDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.chapters = source["chapters"];
	        this.bundle = source["bundle"];
	        this.volumes = source["volumes"];
	        this.rows = source["rows"];
	    }
	}
	
	export class UpdateDTO {
	    latest: string;
	    url: string;
	    oneClick: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UpdateDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.latest = source["latest"];
	        this.url = source["url"];
	        this.oneClick = source["oneClick"];
	    }
	}
	export class VolumesDTO {
	    text: string;
	    site: string;
	    listed: number;
	
	    static createFrom(source: any = {}) {
	        return new VolumesDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.site = source["site"];
	        this.listed = source["listed"];
	    }
	}
	export class SummaryDTO {
	    dir: string;
	    cancelled: boolean;
	    saved: number;
	    volumes: number;
	    parts: boolean;
	    bundled: boolean;
	    bundle: string;
	    skipped: number;
	    existing: number;
	    failures: FailureDTO[];
	    error: string;
	    errorMsg?: Message;
	
	    static createFrom(source: any = {}) {
	        return new SummaryDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.cancelled = source["cancelled"];
	        this.saved = source["saved"];
	        this.volumes = source["volumes"];
	        this.parts = source["parts"];
	        this.bundled = source["bundled"];
	        this.bundle = source["bundle"];
	        this.skipped = source["skipped"];
	        this.existing = source["existing"];
	        this.failures = this.convertValues(source["failures"], FailureDTO);
	        this.error = source["error"];
	        this.errorMsg = this.convertValues(source["errorMsg"], Message);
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
	export class State {
	    url: string;
	    loading: boolean;
	    loaded: boolean;
	    loadError: string;
	    loadErrorMsg?: Message;
	    title: string;
	    chapterCount: number;
	    hasDuplicates: boolean;
	    hasGroupDuplicates: boolean;
	    stale: boolean;
	    loadedLanguage: string;
	    loadedScanlator: string;
	    selectedCount: number;
	    running: boolean;
	    cancelling: boolean;
	    run: RunDTO;
	    jobs: JobDTO[];
	    summary?: SummaryDTO;
	    options: OptionsDTO;
	    prefs: PrefsDTO;
	    volumes: VolumesDTO;
	    languages?: FilterDTO;
	    scanlators?: FilterDTO;
	    version: string;
	    releaseURL: string;
	    update?: UpdateDTO;
	    browserVisibleAuto: boolean;
	    browserAlert: string;
	    browserAlertMsg?: Message;
	    library: LibraryStateDTO;
	    filenameTemplateDefault: string;
	    filenameTemplateWarning: string;
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.loading = source["loading"];
	        this.loaded = source["loaded"];
	        this.loadError = source["loadError"];
	        this.loadErrorMsg = this.convertValues(source["loadErrorMsg"], Message);
	        this.title = source["title"];
	        this.chapterCount = source["chapterCount"];
	        this.hasDuplicates = source["hasDuplicates"];
	        this.hasGroupDuplicates = source["hasGroupDuplicates"];
	        this.stale = source["stale"];
	        this.loadedLanguage = source["loadedLanguage"];
	        this.loadedScanlator = source["loadedScanlator"];
	        this.selectedCount = source["selectedCount"];
	        this.running = source["running"];
	        this.cancelling = source["cancelling"];
	        this.run = this.convertValues(source["run"], RunDTO);
	        this.jobs = this.convertValues(source["jobs"], JobDTO);
	        this.summary = this.convertValues(source["summary"], SummaryDTO);
	        this.options = this.convertValues(source["options"], OptionsDTO);
	        this.prefs = this.convertValues(source["prefs"], PrefsDTO);
	        this.volumes = this.convertValues(source["volumes"], VolumesDTO);
	        this.languages = this.convertValues(source["languages"], FilterDTO);
	        this.scanlators = this.convertValues(source["scanlators"], FilterDTO);
	        this.version = source["version"];
	        this.releaseURL = source["releaseURL"];
	        this.update = this.convertValues(source["update"], UpdateDTO);
	        this.browserVisibleAuto = source["browserVisibleAuto"];
	        this.browserAlert = source["browserAlert"];
	        this.browserAlertMsg = this.convertValues(source["browserAlertMsg"], Message);
	        this.library = this.convertValues(source["library"], LibraryStateDTO);
	        this.filenameTemplateDefault = source["filenameTemplateDefault"];
	        this.filenameTemplateWarning = source["filenameTemplateWarning"];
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

