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
	export class Chain {
	    dim: number;
	    samples: number[];
	    logPosterior: number[];
	    acceptRateBurnIn: number;
	    acceptRatePost: number;
	    adaptationIterations: number[];
	
	    static createFrom(source: any = {}) {
	        return new Chain(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dim = source["dim"];
	        this.samples = source["samples"];
	        this.logPosterior = source["logPosterior"];
	        this.acceptRateBurnIn = source["acceptRateBurnIn"];
	        this.acceptRatePost = source["acceptRatePost"];
	        this.adaptationIterations = source["adaptationIterations"];
	    }
	}
	export class EnsembleReply {
	    status: string;
	    message: string;
	    method: string;
	    times: number[];
	    I: number[];
	    cumInfections: number[];
	    major: number[];
	    extinct: number[];
	
	    static createFrom(source: any = {}) {
	        return new EnsembleReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.message = source["message"];
	        this.method = source["method"];
	        this.times = source["times"];
	        this.I = source["I"];
	        this.cumInfections = source["cumInfections"];
	        this.major = source["major"];
	        this.extinct = source["extinct"];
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
	export class OptimRun {
	    x: number[];
	    value: number;
	    iterations: number;
	    evaluations: number;
	    converged: boolean;
	
	    static createFrom(source: any = {}) {
	        return new OptimRun(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.value = source["value"];
	        this.iterations = source["iterations"];
	        this.evaluations = source["evaluations"];
	        this.converged = source["converged"];
	    }
	}
	export class Optim {
	    best: OptimRun;
	    all: OptimRun[];
	    agreeing: number;
	    agreeTolerance: number;
	    reliable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Optim(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.best = this.convertValues(source["best"], OptimRun);
	        this.all = this.convertValues(source["all"], OptimRun);
	        this.agreeing = source["agreeing"];
	        this.agreeTolerance = source["agreeTolerance"];
	        this.reliable = source["reliable"];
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
	export class FitReply {
	    status: string;
	    message: string;
	    optim?: Optim;
	    chains: Chain[];
	
	    static createFrom(source: any = {}) {
	        return new FitReply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.message = source["message"];
	        this.optim = this.convertValues(source["optim"], Optim);
	        this.chains = this.convertValues(source["chains"], Chain);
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

export namespace sim {
	
	export class BetaPrior {
	    a: number;
	    b: number;
	
	    static createFrom(source: any = {}) {
	        return new BetaPrior(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.a = source["a"];
	        this.b = source["b"];
	    }
	}
	export class LogNormalPrior {
	    median: number;
	    sigmaLog: number;
	
	    static createFrom(source: any = {}) {
	        return new LogNormalPrior(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.median = source["median"];
	        this.sigmaLog = source["sigmaLog"];
	    }
	}
	export class FitPriors {
	    r0: LogNormalPrior;
	    i0: LogNormalPrior;
	    rho: BetaPrior;
	    dispersion: LogNormalPrior;
	    incubation: LogNormalPrior;
	    infectious: LogNormalPrior;
	
	    static createFrom(source: any = {}) {
	        return new FitPriors(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.r0 = this.convertValues(source["r0"], LogNormalPrior);
	        this.i0 = this.convertValues(source["i0"], LogNormalPrior);
	        this.rho = this.convertValues(source["rho"], BetaPrior);
	        this.dispersion = this.convertValues(source["dispersion"], LogNormalPrior);
	        this.incubation = this.convertValues(source["incubation"], LogNormalPrior);
	        this.infectious = this.convertValues(source["infectious"], LogNormalPrior);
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
	export class NaturalParams {
	    r0: number;
	    i0: number;
	    rho: number;
	    dispersion: number;
	    incubationDays: number;
	    infectiousDays: number;
	
	    static createFrom(source: any = {}) {
	        return new NaturalParams(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.r0 = source["r0"];
	        this.i0 = source["i0"];
	        this.rho = source["rho"];
	        this.dispersion = source["dispersion"];
	        this.incubationDays = source["incubationDays"];
	        this.infectiousDays = source["infectiousDays"];
	    }
	}
	export class FitConfig {
	    model: string;
	    population: number;
	    values: NaturalParams;
	    fitted: string[];
	    likelihood: string;
	    reportingDelayDays: number;
	    priors: FitPriors;
	
	    static createFrom(source: any = {}) {
	        return new FitConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.model = source["model"];
	        this.population = source["population"];
	        this.values = this.convertValues(source["values"], NaturalParams);
	        this.fitted = source["fitted"];
	        this.likelihood = source["likelihood"];
	        this.reportingDelayDays = source["reportingDelayDays"];
	        this.priors = this.convertValues(source["priors"], FitPriors);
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
	
	export class FitRunOptions {
	    seed: number;
	    restarts: number;
	    chains: number;
	    burnIn: number;
	    iterations: number;
	    thin: number;
	
	    static createFrom(source: any = {}) {
	        return new FitRunOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.seed = source["seed"];
	        this.restarts = source["restarts"];
	        this.chains = source["chains"];
	        this.burnIn = source["burnIn"];
	        this.iterations = source["iterations"];
	        this.thin = source["thin"];
	    }
	}
	export class Intervention {
	    type: string;
	    startDay: number;
	    endDay: number;
	    strength: number;
	
	    static createFrom(source: any = {}) {
	        return new Intervention(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.startDay = source["startDay"];
	        this.endDay = source["endDay"];
	        this.strength = source["strength"];
	    }
	}
	
	
	export class ObservedSeries {
	    label: string;
	    counts: number[];
	    endDays: number[];
	    intervalDays: number;
	    dates: string[];
	
	    static createFrom(source: any = {}) {
	        return new ObservedSeries(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.counts = source["counts"];
	        this.endDays = source["endDays"];
	        this.intervalDays = source["intervalDays"];
	        this.dates = source["dates"];
	    }
	}
	export class UserParams {
	    model: string;
	    r0: number;
	    incubationDays: number;
	    infectiousDays: number;
	    population: number;
	    initialInfected: number;
	    vaccineEfficacy: number;
	    horizonDays: number;
	
	    static createFrom(source: any = {}) {
	        return new UserParams(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.model = source["model"];
	        this.r0 = source["r0"];
	        this.incubationDays = source["incubationDays"];
	        this.infectiousDays = source["infectiousDays"];
	        this.population = source["population"];
	        this.initialInfected = source["initialInfected"];
	        this.vaccineEfficacy = source["vaccineEfficacy"];
	        this.horizonDays = source["horizonDays"];
	    }
	}
	export class Scenario {
	    params: UserParams;
	    interventions: Intervention[];
	    seed: number;
	    ensembleSize: number;
	
	    static createFrom(source: any = {}) {
	        return new Scenario(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.params = this.convertValues(source["params"], UserParams);
	        this.interventions = this.convertValues(source["interventions"], Intervention);
	        this.seed = source["seed"];
	        this.ensembleSize = source["ensembleSize"];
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

