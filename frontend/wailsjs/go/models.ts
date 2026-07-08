export namespace main {
	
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

