# AurisDocs

[![Go Version](https://img.shields.io/badge/Go-1.25-00ADD8?style=flat-square&logo=go)](https://go.dev/)
[![Wails](https://img.shields.io/badge/Wails-2.12-red?style=flat-square&logo=wails)](https://wails.io/)
[![License](https://img.shields.io/badge/License-Enterprise-blue?style=flat-square)](./LICENSE)
[![Build](https://img.shields.io/badge/Build-passing-brightgreen?style=flat-square)](./build/bin/AurisDocs.exe)

**AurisDocs** is a cross-platform desktop application for the automated processing and analysis of electronic invoices in the **XRechnung** format. The application parses both **CII** (Cross-Industry Invoice) and **UBL** (Universal Business Language) schemas, validates arithmetic correctness (net + tax = gross), and exports the results into a professionally formatted **Excel** workbook.

**Time is money.** *(Zeit ist Gold.)*

---

## Table of Contents

- [Architecture](#architecture)
- [Feature Overview](#feature-overview)
- [XRechnung Parsing](#xrechnung-parsing)
  - [Supported Standards](#supported-standards)
  - [Arithmetic Validation](#arithmetic-validation)
- [Excel Export](#excel-export)
- [DATEV Export](#datev-export)
- [License System](#license-system)
- [Project Structure](#project-structure)
- [Local Development](#local-development)
  - [Prerequisites](#prerequisites)
  - [Development Mode](#development-mode)
  - [Production Build](#production-build)
- [Keygen – License Key Generator](#keygen--license-key-generator)
- [Technology Stack](#technology-stack)

---

## Architecture

```text
+------------------------------------------------------------+
|                        AurisDocs                           |
+------------------------------------------------------------+
|  Frontend (Vanilla JS + Vite)                              |
|  +-------------+  +-----------------+  +----------------+  |
|  | index.html  |  |      main.js    |  |   style.css    |  |
|  | (UI Layout) |  |(Event Handling) |  | (Enterprise    |  |
|  |             |  | + Wails Bridge) |  |  Light Theme)  |  |
|  +-------------+  +-----------------+  +----------------+  |
+------------------------------------------------------------+
|  Wails Runtime (v2.12.0)                                   |
|  +----------------------------------------------------+    |
|  |  Bindings / Events / Dialogs / WebView2            |    |
|  +----------------------------------------------------+    |
+------------------------------------------------------------+
|  Go Backend                                                |
|  +----------+ +----------+ +-----------+ +-----------+     |
|  | main.go  | | app.go   | |license.go | | keygen/   |     |
|  | (Entry)  | | (Logic)  | |(License)  | | main.go   |     |
|  +----------+ +----------+ +-----------+ +-----------+     |
|  +----------------------------------------------------+    |
|  |  excelize/v2  |  encoding/xml  |  crypto/sha256    |    |
|  +----------------------------------------------------+    |
+------------------------------------------------------------+
```

The application follows the **Wails app model**: a Go backend core communicating with a vanilla JavaScript frontend layer via Wails bindings. **No** heavyweight frontend framework is used — all UI logic resides in native JavaScript, bundled with Vite.

### Communication Flow

1. **Frontend -> Backend:** Calls via the auto-generated Wails bindings (`window.go.main.App.ProcessFolder()`)
2. **Backend -> Frontend:** Returns structured Go `struct` values serialized to JSON
3. **System Dialogs:** Folder selection and file drops are handled through the Wails runtime API

---

## Feature Overview

| Feature | Description |
| --- | --- |
| **Folder Scan** | Select a directory via dialog; all `.xml` and `.pdf` files are analyzed |
| **Drag & Drop** | Drop files directly onto the application window |
| **CII Parsing** | Cross-Industry Invoice (XRechnung 2.x) |
| **UBL Parsing** | Universal Business Language (XRechnung 1.x) |
| **PDF Extraction** | Extracts embedded XML from PDFs (ZUGFeRD / Factur-X) |
| **Raw XML Viewer** | Source XML displayed in a modal with monospace font and scrollable area |
| **Arithmetic Check** | Net + Tax = Gross (tolerance < EUR 0.01) |
| **E-Invoice Detection** | Visual badges for CII and UBL formats (E-Rechnung) |
| **Dashboard Quick-Actions** | Direct access to "Angebot erstellen", "Rechnung erstellen", "Ausgabe erfassen" |
| **GoBD Compliance** | "GoBD gepruft" and "Made in Germany" compliance badges |
| **Excel Export** | `.xlsx` with formatted header row, auto-filter, and column width auto-fit |
| **DATEV Export** | DATEV-compliant EXTF-CSV (semicolon-delimited) using the SKR04 chart of accounts |
| **License Validation** | SHA-256-based verification at startup |
| **Warning Highlighting** | Rows with calculation discrepancies highlighted in orange |
| **Enterprise UI** | Light corporate theme with a High-Density Data Grid |
| **DATEV Integration** | Direct data export to the DATEV EXTF format |
| **PDF Generation** | Automated invoice creation compliant with the German DIN 5008 standard |
| **GiroCode** | EPC-QR code integration in PDFs for instant invoice payments |

---

## XRechnung Parsing

### Supported Standards

The `parseAnyXRechnung()` function in [`app.go`](./app.go) implements a two-stage fallback mechanism:

#### 1. CII (Cross-Industry Invoice)

```xml
<CrossIndustryInvoice>
  <SupplyChainTradeTransaction>
    <ApplicableHeaderTradeAgreement>
      <SellerTradeParty>
        <Name>Supplier Ltd.</Name>
      </SellerTradeParty>
    </ApplicableHeaderTradeAgreement>
    <ApplicableHeaderTradeSettlement>
      <SpecifiedTradeSettlementHeaderMonetarySummation>
        <TaxBasisTotalAmount>1000.00</TaxBasisTotalAmount>
        <GrandTotalAmount>1190.00</GrandTotalAmount>
        <TaxTotalAmount>190.00</TaxTotalAmount>
      </SpecifiedTradeSettlementHeaderMonetarySummation>
    </ApplicableHeaderTradeSettlement>
  </SupplyChainTradeTransaction>
</CrossIndustryInvoice>
```

**Extracted Fields:**

| Field | XML Path | Excel Column |
| --- | --- | --- |
| Seller | `SellerTradeParty > Name` | B |
| Net Amount | `TaxBasisTotalAmount` | – (internal) |
| Gross Amount | `GrandTotalAmount` | C |
| Tax Amount | `TaxTotalAmount` | D |

#### 2. UBL (Universal Business Language)

```xml
<Invoice>
  <AccountingSupplierParty>
    <Party>
      <PartyName>
        <Name>Supplier Ltd.</Name>
      </PartyName>
    </Party>
  </AccountingSupplierParty>
  <LegalMonetaryTotal>
    <TaxExclusiveAmount>1000.00</TaxExclusiveAmount>
    <TaxInclusiveAmount>1190.00</TaxInclusiveAmount>
  </LegalMonetaryTotal>
  <TaxTotal>
    <TaxAmount>190.00</TaxAmount>
  </TaxTotal>
</Invoice>
```

**Extracted Fields:**

| Field | XML Path | Excel Column |
| --- | --- | --- |
| Seller | `Party > PartyName > Name` | B |
| Net Amount | `TaxExclusiveAmount` | – (internal) |
| Gross Amount | `TaxInclusiveAmount` | C |
| Tax Amount | `TaxTotal[0] > TaxAmount` | D |

### Arithmetic Validation

The `amountsMatch()` function checks the equation:

```text
| (Net + Tax) - Gross | < 0.009 EUR
```

- **Tolerance:** EUR 0.009 — stricter than the required EUR 0.01 threshold
- **Not auditable:** If an XML document lacks a net amount field (e.g., older UBL documents without `TaxExclusiveAmount`), the check is skipped and the document is treated as correct
- **Discrepancy detected:** The corresponding Excel row receives the status `WARN` and an **orange** background

---

## Excel Export

The export uses the [`github.com/xuri/excelize/v2`](https://github.com/xuri/excelize) library (v2.11.0).

### Output File

- **Filename:** `invoice_report.xlsx`
- **Save Location:** User-selected target directory

### Table Structure

| Column | Header | Content |
| --- | --- | --- |
| A | Dateiname | Source filename (XML / PDF) |
| B | Verkaufer (Seller) | Name of the invoicing party |
| C | Bruttobetrag (EUR) | Gross total amount |
| D | MwSt. (EUR) | VAT amount |
| E | Status | `WARN` if discrepancy, otherwise `OK` |

### Formatting

| Element | Style |
| --- | --- |
| **Header Row** | Dark blue (`#002060`), white bold font (11 pt), centered, white bottom border |
| **Warning Rows** | Orange background (`#FFC7CE`) across all five columns |
| **Column Width** | Auto-calculated (max character length + 4) |
| **Auto-Filter** | Enabled for the entire data range (`A1:E{n}`) |

---

## DATEV Export

The `ExportToDATEV()` function in [`app.go`](./app.go) generates a DATEV-compliant CSV file in **EXTF** format (ASCII, semicolon-delimited) with the following structure:

| Field | Content |
| --- | --- |
| **Umsatz** | Gross amount from the invoice |
| **Soll/Haben** | `H` (Haben = revenue) |
| **Konto** | `4400` (Revenue, SKR04) |
| **Gegenkonto** | `1000` (Cash/Bank, SKR04) |
| **Belegdatum** | `01.01.2025` (default value) |
| **Belegfeld 1** | Source filename |
| **Buchungstext** | Name of the invoicing party |

**Output file:** `datev_export.csv` in the user-selected target directory.

---

## License System

The application uses a file-based license model, implemented in [`license.go`](./license.go).

### How It Works

```text
SHA-256(Company Name + Secret Salt) -> Hex String
```

- **Company Name:** `"AurisDocs GmbH"` (hardcoded)
- **Salt:** `"AurisDocs-Core-2026-SecureSalt!@#"` (hardcoded)
- **License File:** `license.key` in the same directory as the `.exe`

### Startup Flow

1. `startup()` determines the executable path via `os.Executable()`
2. `validateLicense()` reads `license.key` and compares it against the expected hash
3. The result is stored in `App.licensed`
4. The frontend calls `IsLicensed()` — on `false`, a blocking overlay is displayed
5. `ProcessFolder()` and `ProcessDroppedFiles()` refuse execution without a valid license

---

## Project Structure

```text
auris-docs/
+-- main.go                     # Wails entry point, window configuration
+-- app.go                      # Business logic: XML parsing, Excel/DATEV export
+-- license.go                  # License validation (SHA-256)
+-- go.mod / go.sum             # Go module definition
+-- wails.json                  # Wails project configuration
+-- cmd/
|   +-- keygen/
|       +-- main.go             # Standalone license key generator
+-- frontend/
|   +-- package.json            # Vite dependencies
|   +-- src/
|       +-- index.html          # HTML skeleton (user interface)
|       +-- main.js             # Frontend logic, event handlers
|       +-- style.css           # Enterprise Light Theme
|       +-- assets/             # Fonts, images, icons
+-- build/
|   +-- appicon.png             # Application icon
|   +-- windows/                # Windows-specific build artifacts
|   +-- bin/
|       +-- AurisDocs.exe       # Compiled application
+-- README.md                   # This documentation (German)
```

---

## Local Development

### Prerequisites

| Component | Version | Installation |
| --- | --- | --- |
| **Go** | >= 1.23 | [go.dev/dl](https://go.dev/dl/) |
| **Node.js** | >= 18 | [nodejs.org](https://nodejs.org/) |
| **Wails CLI** | >= 2.12 | `go install github.com/wailsapp/wails/v2/cmd/wails@latest` |
| **WebView2** | – | Pre-installed on Windows 11 |

> **Note:** For production builds on Windows, the WebView2 Runtime is embedded automatically.

### Development Mode

```bash
# Install dependencies
cd auris-docs
go mod tidy

# Start the dev server with hot reload
wails dev
```

`wails dev` starts:

- A Vite dev server for the frontend (Hot Module Replacement)
- The Wails WebView2 application in debug mode
- Automatic binding of Go methods to the frontend

### Production Build

```bash
# Create a full production build
wails build

# Windows only (default when no platform is specified)
wails build -platform windows/amd64

# With German window title and icon
wails build -nsis
```

The compiled `.exe` is placed in `build/bin/AurisDocs.exe`.

---

## Keygen – License Key Generator

The `cmd/keygen/` subdirectory contains a standalone Go program for generating license keys.

```bash
# Run
go run ./cmd/keygen "AurisDocs GmbH"

# Example output
# a1b2c3d4e5f6... (64 characters, SHA-256 hex)
```

### Usage

1. Generate a key with the company name
2. Write the output to a `license.key` file
3. Place the file in the same directory as `AurisDocs.exe`

```powershell
# Windows PowerShell
go run ./cmd/keygen "AurisDocs GmbH" | Out-File -FilePath license.key -NoNewline
```

---

## Technology Stack

| Layer | Technology | Version |
| --- | --- | --- |
| **Language** | Go | 1.25 |
| **Desktop Framework** | Wails | 2.12.0 |
| **Excel Library** | excelize | 2.11.0 |
| **PDF Library** | pdfcpu | 0.13.0 |
| **Frontend Bundler** | Vite | 3.x |
| **UI** | Vanilla JavaScript | – |
| **CSS Approach** | Enterprise Light Theme | – |
| **XML Parsing** | `encoding/xml` (standard library) | – |
| **Cryptography** | `crypto/sha256` (standard library) | – |
| **Target Platform** | Windows (amd64) | – |

---

## Contact

| Role | Name | Contact |
| --- | --- | --- |
| **Developer** | Vadym Shepel | [GitHub](https://github.com/vadymshepel) |
| **Email** | [vadyms0102@gmail.com](mailto:vadyms0102@gmail.com) | |

---

## License

**Enterprise License** — All rights reserved. Use is permitted exclusively with a valid `license.key`. For licensing inquiries, contact AurisDocs Support.
