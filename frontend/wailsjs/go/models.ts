export namespace core {
	
	export class ShowIf {
	    field_id?: string;
	    operator?: string;
	    equals?: any;
	    min?: number;
	    max?: number;
	    visgroup?: string;
	
	    static createFrom(source: any = {}) {
	        return new ShowIf(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.field_id = source["field_id"];
	        this.operator = source["operator"];
	        this.equals = source["equals"];
	        this.min = source["min"];
	        this.max = source["max"];
	        this.visgroup = source["visgroup"];
	    }
	}
	export class GradeRule {
	    min: number;
	    max: number;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new GradeRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.min = source["min"];
	        this.max = source["max"];
	        this.text = source["text"];
	    }
	}
	export class Option {
	    label: string;
	    output: string;
	
	    static createFrom(source: any = {}) {
	        return new Option(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.output = source["output"];
	    }
	}
	export class Block {
	    id: string;
	    type: string;
	    label?: string;
	    content?: string;
	    default?: any;
	    required?: boolean;
	    prefix?: string;
	    suffix?: string;
	    emit?: boolean;
	    input_type?: string;
	    format?: string;
	    auto_time_format?: boolean;
	    options?: Option[];
	    rows?: string[];
	    cols?: string[];
	    vals?: any;
	    row_empty_vals?: any;
	    enum?: string;
	    last_enum?: string;
	    row_enum?: string;
	    row_format?: string;
	    formula?: string;
	    preset?: string;
	    precision?: number;
	    unit?: string;
	    hide_inputs?: boolean;
	    grade_rules?: GradeRule[];
	    show_if?: ShowIf;
	
	    static createFrom(source: any = {}) {
	        return new Block(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.type = source["type"];
	        this.label = source["label"];
	        this.content = source["content"];
	        this.default = source["default"];
	        this.required = source["required"];
	        this.prefix = source["prefix"];
	        this.suffix = source["suffix"];
	        this.emit = source["emit"];
	        this.input_type = source["input_type"];
	        this.format = source["format"];
	        this.auto_time_format = source["auto_time_format"];
	        this.options = this.convertValues(source["options"], Option);
	        this.rows = source["rows"];
	        this.cols = source["cols"];
	        this.vals = source["vals"];
	        this.row_empty_vals = source["row_empty_vals"];
	        this.enum = source["enum"];
	        this.last_enum = source["last_enum"];
	        this.row_enum = source["row_enum"];
	        this.row_format = source["row_format"];
	        this.formula = source["formula"];
	        this.preset = source["preset"];
	        this.precision = source["precision"];
	        this.unit = source["unit"];
	        this.hide_inputs = source["hide_inputs"];
	        this.grade_rules = this.convertValues(source["grade_rules"], GradeRule);
	        this.show_if = this.convertValues(source["show_if"], ShowIf);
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
	export class CalcPreset {
	    id: string;
	    name: string;
	    label: string;
	    formula: string;
	    precision: number;
	    unit: string;
	    prefix: string;
	    suffix: string;
	    format: string;
	
	    static createFrom(source: any = {}) {
	        return new CalcPreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.label = source["label"];
	        this.formula = source["formula"];
	        this.precision = source["precision"];
	        this.unit = source["unit"];
	        this.prefix = source["prefix"];
	        this.suffix = source["suffix"];
	        this.format = source["format"];
	    }
	}
	export class Folder {
	    id: string;
	    name: string;
	    parent_id?: string;
	    enabled: boolean;
	    sort_order: number;
	    trigger_key?: string;
	    collapsed_by_default?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Folder(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.parent_id = source["parent_id"];
	        this.enabled = source["enabled"];
	        this.sort_order = source["sort_order"];
	        this.trigger_key = source["trigger_key"];
	        this.collapsed_by_default = source["collapsed_by_default"];
	    }
	}
	
	export class Note {
	    id: string;
	    title: string;
	    content: string;
	    tags: string[];
	    images: string[];
	    created_at: string;
	    updated_at: string;
	
	    static createFrom(source: any = {}) {
	        return new Note(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.content = source["content"];
	        this.tags = source["tags"];
	        this.images = source["images"];
	        this.created_at = source["created_at"];
	        this.updated_at = source["updated_at"];
	    }
	}
	
	export class ScaleCriterionOption {
	    label: string;
	    score: number;
	    output: string;
	
	    static createFrom(source: any = {}) {
	        return new ScaleCriterionOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.score = source["score"];
	        this.output = source["output"];
	    }
	}
	export class ScaleCriterion {
	    id: string;
	    label: string;
	    options: ScaleCriterionOption[];
	
	    static createFrom(source: any = {}) {
	        return new ScaleCriterion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.options = this.convertValues(source["options"], ScaleCriterionOption);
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
	
	export class ScalePreset {
	    id: string;
	    title: string;
	    full_name: string;
	    badge: string;
	    description: string;
	    label: string;
	    prefix: string;
	    criteria?: ScaleCriterion[];
	    grade_rules?: GradeRule[];
	    options?: Option[];
	
	    static createFrom(source: any = {}) {
	        return new ScalePreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.full_name = source["full_name"];
	        this.badge = source["badge"];
	        this.description = source["description"];
	        this.label = source["label"];
	        this.prefix = source["prefix"];
	        this.criteria = this.convertValues(source["criteria"], ScaleCriterion);
	        this.grade_rules = this.convertValues(source["grade_rules"], GradeRule);
	        this.options = this.convertValues(source["options"], Option);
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
	export class WindowGeometry {
	    x: number;
	    y: number;
	    width: number;
	    height: number;
	
	    static createFrom(source: any = {}) {
	        return new WindowGeometry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.width = source["width"];
	        this.height = source["height"];
	    }
	}
	export class Settings {
	    theme: string;
	    font_size: number;
	    hotkey_toggle: string;
	    hotkey_search: string;
	    hotkey_capture: string;
	    hotkey_folders: string;
	    backup_enabled: boolean;
	    backup_keep_days: number;
	    disable_telemetry_tips: boolean;
	    close_after_insert: boolean;
	    instant_mode: boolean;
	    paste_delay_ms: number;
	    restore_delay_ms: number;
	    delimiters: string[];
	    form_preview_mode: string;
	    form_preview_width: number;
	    form_preview_height: number;
	    window_main_geometry?: WindowGeometry;
	    window_trigger_geometry?: WindowGeometry;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.font_size = source["font_size"];
	        this.hotkey_toggle = source["hotkey_toggle"];
	        this.hotkey_search = source["hotkey_search"];
	        this.hotkey_capture = source["hotkey_capture"];
	        this.hotkey_folders = source["hotkey_folders"];
	        this.backup_enabled = source["backup_enabled"];
	        this.backup_keep_days = source["backup_keep_days"];
	        this.disable_telemetry_tips = source["disable_telemetry_tips"];
	        this.close_after_insert = source["close_after_insert"];
	        this.instant_mode = source["instant_mode"];
	        this.paste_delay_ms = source["paste_delay_ms"];
	        this.restore_delay_ms = source["restore_delay_ms"];
	        this.delimiters = source["delimiters"];
	        this.form_preview_mode = source["form_preview_mode"];
	        this.form_preview_width = source["form_preview_width"];
	        this.form_preview_height = source["form_preview_height"];
	        this.window_main_geometry = this.convertValues(source["window_main_geometry"], WindowGeometry);
	        this.window_trigger_geometry = this.convertValues(source["window_trigger_geometry"], WindowGeometry);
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
	
	export class Stats {
	    total_inserts: number;
	    templates_usage: {[key: string]: number};
	    daily_usage: {[key: string]: number};
	
	    static createFrom(source: any = {}) {
	        return new Stats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total_inserts = source["total_inserts"];
	        this.templates_usage = source["templates_usage"];
	        this.daily_usage = source["daily_usage"];
	    }
	}
	export class Template {
	    id: string;
	    file_name?: string;
	    title: string;
	    folder_id?: string;
	    trigger: string;
	    trigger_key?: string;
	    blocks: Block[];
	    updated_at?: string;
	
	    static createFrom(source: any = {}) {
	        return new Template(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.file_name = source["file_name"];
	        this.title = source["title"];
	        this.folder_id = source["folder_id"];
	        this.trigger = source["trigger"];
	        this.trigger_key = source["trigger_key"];
	        this.blocks = this.convertValues(source["blocks"], Block);
	        this.updated_at = source["updated_at"];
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

