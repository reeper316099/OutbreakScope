export namespace main {
	
	export class AppInfo {
	    name: string;
	    version: string;
	    electron: string;
	    chrome: string;
	    platform: string;
	    isPackaged: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.electron = source["electron"];
	        this.chrome = source["chrome"];
	        this.platform = source["platform"];
	        this.isPackaged = source["isPackaged"];
	    }
	}
	export class ExternalResult {
	    ok: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ExternalResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.message = source["message"];
	    }
	}

}

export namespace shell {
	
	export class OpenFileRequest {
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new OpenFileRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	    }
	}
	export class OpenFileResult {
	    ok: boolean;
	    name: string;
	    text: string;
	    reason: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new OpenFileResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.name = source["name"];
	        this.text = source["text"];
	        this.reason = source["reason"];
	        this.message = source["message"];
	    }
	}
	export class SaveFileRequest {
	    kind: string;
	    defaultName: string;
	    data: string;
	    encoding: string;
	
	    static createFrom(source: any = {}) {
	        return new SaveFileRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.defaultName = source["defaultName"];
	        this.data = source["data"];
	        this.encoding = source["encoding"];
	    }
	}
	export class SaveFileResult {
	    ok: boolean;
	    name: string;
	    reason: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new SaveFileResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.name = source["name"];
	        this.reason = source["reason"];
	        this.message = source["message"];
	    }
	}

}

