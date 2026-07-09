export namespace main {
	
	export class InvoiceItem {
	    description: string;
	    quantity: string;
	    unitPrice: string;
	    totalPrice: string;
	
	    static createFrom(source: any = {}) {
	        return new InvoiceItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.description = source["description"];
	        this.quantity = source["quantity"];
	        this.unitPrice = source["unitPrice"];
	        this.totalPrice = source["totalPrice"];
	    }
	}
	export class InvoiceData {
	    invoiceNumber: string;
	    invoiceDate: string;
	    dueDate: string;
	    senderName: string;
	    senderStreet: string;
	    senderCity: string;
	    senderPhone: string;
	    senderEmail: string;
	    recipientName: string;
	    recipientAddr: string;
	    items: InvoiceItem[];
	    netTotal: string;
	    taxRate: string;
	    taxAmount: string;
	    grossTotal: string;
	    iban: string;
	    bic: string;
	    hrb: string;
	    ustId: string;
	
	    static createFrom(source: any = {}) {
	        return new InvoiceData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.invoiceNumber = source["invoiceNumber"];
	        this.invoiceDate = source["invoiceDate"];
	        this.dueDate = source["dueDate"];
	        this.senderName = source["senderName"];
	        this.senderStreet = source["senderStreet"];
	        this.senderCity = source["senderCity"];
	        this.senderPhone = source["senderPhone"];
	        this.senderEmail = source["senderEmail"];
	        this.recipientName = source["recipientName"];
	        this.recipientAddr = source["recipientAddr"];
	        this.items = this.convertValues(source["items"], InvoiceItem);
	        this.netTotal = source["netTotal"];
	        this.taxRate = source["taxRate"];
	        this.taxAmount = source["taxAmount"];
	        this.grossTotal = source["grossTotal"];
	        this.iban = source["iban"];
	        this.bic = source["bic"];
	        this.hrb = source["hrb"];
	        this.ustId = source["ustId"];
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
	export class InvoiceEntry {
	    filename: string;
	    path: string;
	    seller: string;
	    net: string;
	    total: string;
	    tax: string;
	    status: string;
	    warn: boolean;
	    format: string;
	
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
	        this.format = source["format"];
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

