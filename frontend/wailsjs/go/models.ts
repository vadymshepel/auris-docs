export namespace main {
	
	export class InvoiceEntry {
	    filename: string;
	    path: string;
	    seller: string;
	    net: string;
	    total: string;
	    tax: string;
	    status: string;
	    warn: boolean;
	
	    static createFrom(source: any = {}) {
	        return new InvoiceEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.filename = source["filename"];
	        this.path = source["path"];
	        this.seller = source["seller"];
	        this.net = source["net"];
	        this.total = source["total"];
	        this.tax = source["tax"];
	        this.status = source["status"];
	        this.warn = source["warn"];
	    }
	}
	export class InvoiceResult {
	    success: boolean;
	    sellerName: string;
	    totalAmount: string;
	    taxAmount: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new InvoiceResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.sellerName = source["sellerName"];
	        this.totalAmount = source["totalAmount"];
	        this.taxAmount = source["taxAmount"];
	        this.message = source["message"];
	    }
	}

}

