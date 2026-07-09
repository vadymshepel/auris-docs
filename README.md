# AurisDocs

[![Go Version](https://img.shields.io/badge/Go-1.25-00ADD8?style=flat-square&logo=go)](https://go.dev/)
[![Wails](https://img.shields.io/badge/Wails-2.12-red?style=flat-square&logo=wails)](https://wails.io/)
[![License](https://img.shields.io/badge/Lizenz-Enterprise-blue?style=flat-square)](./LICENSE)
[![Build](https://img.shields.io/badge/Build-passing-brightgreen?style=flat-square)](./build/bin/AurisDocs.exe)

**AurisDocs** ist eine plattformübergreifende Desktop-Anwendung zur automatisierten Verarbeitung und Analyse von elektronischen Rechnungen im **XRechnung**-Format. Die Anwendung parst sowohl das **CII**- (Cross-Industry Invoice) als auch das **UBL**-Schema (Universal Business Language), validiert die rechnerische Korrektheit (Netto + Steuer = Brutto) und exportiert die Ergebnisse in eine professionell formatierte **Excel**-Arbeitsmappe.

**Zeit ist Gold.**

---

## Inhaltsverzeichnis

- [Architektur](#architektur)
- [Funktionsumfang](#funktionsumfang)
- [XRechnung-Parsing](#xrechnung-parsing)
  - [Unterstützte Standards](#unterstützte-standards)
  - [Rechnerische Validierung](#rechnerische-validierung)
- [Excel-Export](#excel-export)
- [DATEV-Export](#datev-export)
- [Lizenzsystem](#lizenzsystem)
- [Projektstruktur](#projektstruktur)
- [Lokale Entwicklung](#lokale-entwicklung)
  - [Voraussetzungen](#voraussetzungen)
  - [Entwicklungsmodus](#entwicklungsmodus)
  - [Produktions-Build](#produktions-build)
- [Keygen – Lizenzschlüssel-Generator](#keygen--lizenzschlüssel-generator)
- [Technologie-Stack](#technologie-stack)

---

## Architektur

```text
+------------------------------------------------------------+
|                        AurisDocs                           |
+------------------------------------------------------------+
|  Frontend (Vanilla JS + Vite)                              |
|  +-------------+  +-----------------+  +----------------+  |
|  | index.html  |  |      main.js    |  |   style.css    |  |
|  | (UI-Layout) |  |(Event-Handling) |  | (Enterprise    |  |
|  |             |  | + Wails-Bridge) |  |  Light Theme)  |  |
|  +-------------+  +-----------------+  +----------------+  |
+------------------------------------------------------------+
|  Wails-Runtime (v2.12.0)                                   |
|  +----------------------------------------------------+    |
|  |  Bindings / Events / Dialoge / WebView2            |    |
|  +----------------------------------------------------+    |
+------------------------------------------------------------+
|  Go-Backend                                                |
|  +----------+ +----------+ +-----------+ +-----------+     |
|  | main.go  | | app.go   | |license.go | | keygen/   |     |
|  | (Entry)  | | (Logik)  | |(Lizenz)   | | main.go   |     |
|  +----------+ +----------+ +-----------+ +-----------+     |
|  +----------------------------------------------------+    |
|  |  excelize/v2  |  encoding/xml  |  crypto/sha256    |    |
|  +----------------------------------------------------+    |
+------------------------------------------------------------+
```

Die Anwendung folgt dem **Wails-App-Modell**: ein in Go geschriebener Backend-Kern, der über Wails-Bindings mit einer Vanilla-JS-Frontend-Schicht kommuniziert. Es wird **kein** schwergewichtiges Frontend-Framework verwendet – die gesamte UI-Logik liegt in nativem JavaScript, gebündelt mit Vite.

### Kommunikationsfluss

1. **Frontend –> Backend:** Aufrufe über die automatisch generierten Wails-Bindings (`window.go.main.App.ProcessFolder()`)
2. **Backend –> Frontend:** Rückgabe strukturierter Go-`struct`-Werte, die nach JSON serialisiert werden
3. **System-Dialoge:** Ordnerauswahl und Datei-Drop werden über die Wails-Runtime-API abgewickelt

---

## Funktionsumfang

| Funktion | Beschreibung |
| --- | --- |
| **Ordner-Scan** | Auswahl eines Verzeichnisses per Dialog; alle `.xml`- und `.pdf`-Dateien werden analysiert |
| **Drag & Drop** | Dateien direkt auf das Anwendungsfenster ziehen |
| **CII-Parsing** | Cross-Industry Invoice (XRechnung 2.x) |
| **UBL-Parsing** | Universal Business Language (XRechnung 1.x) |
| **PDF-Extraktion** | Extrahiert eingebettetes XML aus PDFs (ZUGFeRD / Factur-X) |
| **XML-Rohdaten-Viewer** | Quell-XML im Modal mit Monospace-Darstellung und automatischer Scrollleiste |
| **Rechnerische Prüfung** | Netto + Steuer = Brutto (Toleranz < 0,01 EUR) |
| **E-Rechnung-Erkennung** | Visuelle Badges für CII- und UBL-Formate (E-Rechnung) |
| **Dashboard Quick-Actions** | Direktzugriff auf "Angebot erstellen", "Rechnung erstellen", "Ausgabe erfassen" |
| **GoBD-Konformität** | "GoBD geprüft" und "Made in Germany" Compliance-Badges |
| **Excel-Export** | `.xlsx` mit formatierter Kopfzeile, Autofilter und Spaltenbreiten-Anpassung |
| **DATEV-Export** | DATEV-konformes EXTF-CSV (Semikolon-getrennt) mit SKR04-Kontenrahmen |
| **Lizenzprüfung** | SHA-256-basierte Validierung beim Start |
| **Warnmarkierung** | Zeilen mit Rechenabweichungen werden orange hinterlegt |
| **Enterprise UI** | Lichtes korporatives Design mit hochverdichteter Datentabelle (High-Density Grid) |
| **DATEV-Integration** | Direkter Datenexport im DATEV-EXTF-Format |
| **PDF-Generierung** | Automatische Rechnungserstellung nach deutschem DIN-5008-Standard |
| **GiroCode** | EPC-QR-Code-Integration in PDFs zur sofortigen Rechnungsbegleichung |

---

## XRechnung-Parsing

### Unterstützte Standards

Die Funktion `parseAnyXRechnung()` in [`app.go`](./app.go) implementiert einen zweistufigen Fallback-Mechanismus:

#### 1. CII (Cross-Industry Invoice)

```xml
<CrossIndustryInvoice>
  <SupplyChainTradeTransaction>
    <ApplicableHeaderTradeAgreement>
      <SellerTradeParty>
        <Name>Lieferant GmbH</Name>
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

**Extrahierte Felder:**

| Feld | XML-Pfad | Spalte in Excel |
| --- | --- | --- |
| Verkäufer | `SellerTradeParty > Name` | B |
| Netto-Betrag | `TaxBasisTotalAmount` | – (intern) |
| Brutto-Betrag | `GrandTotalAmount` | C |
| Steuer-Betrag | `TaxTotalAmount` | D |

#### 2. UBL (Universal Business Language)

```xml
<Invoice>
  <AccountingSupplierParty>
    <Party>
      <PartyName>
        <Name>Lieferant GmbH</Name>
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

**Extrahierte Felder:**

| Feld | XML-Pfad | Spalte in Excel |
| --- | --- | --- |
| Verkäufer | `Party > PartyName > Name` | B |
| Netto-Betrag | `TaxExclusiveAmount` | – (intern) |
| Brutto-Betrag | `TaxInclusiveAmount` | C |
| Steuer-Betrag | `TaxTotal[0] > TaxAmount` | D |

### Rechnerische Validierung

Die Funktion `amountsMatch()` prüft die Gleichung:

```text
| (Netto + Steuer) - Brutto | < 0,009 EUR
```

- **Toleranz:** 0,009 EUR – strenger als die geforderte 0,01-EUR-Schwelle
- **Nicht prüfbar:** Wenn ein XML kein Netto-Feld enthält (z.B. ältere UBL-Dokumente ohne `TaxExclusiveAmount`), wird die Prüfung übersprungen und das Dokument als korrekt betrachtet
- **Abweichung erkannt:** Die entsprechende Zeile in der Excel-Datei erhält den Status `WARN` und wird **orange** hinterlegt

---

## Excel-Export

Der Export verwendet die Bibliothek [`github.com/xuri/excelize/v2`](https://github.com/xuri/excelize) (v2.11.0).

### Ausgabedatei

- **Dateiname:** `invoice_report.xlsx`
- **Speicherort:** Vom Benutzer ausgewähltes Zielverzeichnis

### Tabellenstruktur

| Spalte | Überschrift | Inhalt |
| --- | --- | --- |
| A | Dateiname | Dateiname der XML-/PDF-Quelle |
| B | Verkäufer (Seller) | Name des Rechnungsstellers |
| C | Bruttobetrag (EUR) | Brutto-Gesamtbetrag |
| D | MwSt. (EUR) | Umsatzsteuerbetrag |
| E | Status | `WARN` bei Abweichungen, sonst `OK` |

### Formatierung

| Element | Stil |
| --- | --- |
| **Kopfzeile** | Dunkelblau (`#002060`), weiße fette Schrift (11 pt), zentriert, weiße Unterkante |
| **Warnzeilen** | Oranger Hintergrund (`#FFC7CE`) über alle fünf Spalten |
| **Spaltenbreite** | Automatisch berechnet (maximale Zeichenlänge + 4) |
| **Autofilter** | Aktiviert für den gesamten Datenbereich (`A1:E{n}`) |

---

## DATEV-Export

Die Funktion `ExportToDATEV()` in [`app.go`](./app.go) generiert eine DATEV-konforme CSV-Datei im **EXTF**-Format (ASCII, Semikolon-getrennt) mit folgender Struktur:

| Feld | Inhalt |
| --- | --- |
| **Umsatz** | Bruttobetrag aus der Rechnung |
| **Soll/Haben** | `H` (Haben = Einnahme) |
| **Konto** | `4400` (Erlöse, SKR04) |
| **Gegenkonto** | `1000` (Kasse/Bank, SKR04) |
| **Belegdatum** | `01.01.2025` (Standardwert) |
| **Belegfeld 1** | Dateiname der Quelldatei |
| **Buchungstext** | Name des Rechnungsstellers |

**Ausgabedatei:** `datev_export.csv` im vom Benutzer gewählten Zielverzeichnis.

---

## Lizenzsystem

Die Anwendung verwendet ein dateibasiertes Lizenzmodell, implementiert in [`license.go`](./license.go).

### Funktionsweise

```text
SHA-256(Firmenname + Geheimer Salt) -> Hex-String
```

- **Firmenname:** `"AurisDocs GmbH"` (hartcodiert)
- **Salt:** `"AurisDocs-Core-2026-SecureSalt!@#"` (hartcodiert)
- **Lizenzdatei:** `license.key` im selben Verzeichnis wie die `.exe`

### Ablauf beim Start

1. `startup()` ermittelt den Pfad der ausführbaren Datei via `os.Executable()`
2. `validateLicense()` liest `license.key` und vergleicht mit dem erwarteten Hash
3. Ergebnis wird im Feld `App.licensed` gespeichert
4. Frontend ruft `IsLicensed()` auf – bei `false` wird eine Sperrmeldung angezeigt
5. `ProcessFolder()` und `ProcessDroppedFiles()` verweigern die Ausführung ohne gültige Lizenz

---

## Projektstruktur

```text
auris-docs/
+-- main.go                     # Wails-Einstiegspunkt, Fensterkonfiguration
+-- app.go                      # Geschäftslogik: XML-Parsing, Excel-/DATEV-Export
+-- license.go                  # Lizenzvalidierung (SHA-256)
+-- go.mod / go.sum             # Go-Modul-Definition
+-- wails.json                  # Wails-Projektkonfiguration
+-- cmd/
|   +-- keygen/
|       +-- main.go             # Eigenständiger Lizenzschlüssel-Generator
+-- frontend/
|   +-- package.json            # Vite-Abhängigkeiten
|   +-- src/
|       +-- index.html          # HTML-Grundgerüst (Benutzeroberfläche)
|       +-- main.js             # Frontend-Logik, Event-Handler
|       +-- style.css           # Enterprise Light Theme
|       +-- assets/             # Schriftarten, Bilder, Icons
+-- build/
|   +-- appicon.png             # Anwendungssymbol
|   +-- windows/                # Windows-spezifische Build-Artefakte
|   +-- bin/
|       +-- AurisDocs.exe       # Kompilierte Anwendung
+-- README.md                   # Diese Dokumentation
```

---

## Lokale Entwicklung

### Voraussetzungen

| Komponente | Version | Installation |
| --- | --- | --- |
| **Go** | >= 1.23 | [go.dev/dl](https://go.dev/dl/) |
| **Node.js** | >= 18 | [nodejs.org](https://nodejs.org/) |
| **Wails CLI** | >= 2.12 | `go install github.com/wailsapp/wails/v2/cmd/wails@latest` |
| **WebView2** | – | Unter Windows 11 vorinstalliert |

> **Hinweis:** Für den Produktions-Build unter Windows wird die WebView2-Runtime automatisch eingebettet.

### Entwicklungsmodus

```bash
# Abhängigkeiten installieren
cd auris-docs
go mod tidy

# Dev-Server mit Hot-Reload starten
wails dev
```

`wails dev` startet:

- Einen Vite-Dev-Server für das Frontend (Hot Module Replacement)
- Die Wails-WebView2-Anwendung im Debug-Modus
- Automatische Bindung der Go-Methoden an das Frontend

### Produktions-Build

```bash
# Kompletten Produktions-Build erstellen
wails build

# Nur für Windows (Standard, wenn keine Plattform angegeben)
wails build -platform windows/amd64

# Mit deutschem Fenstertitel und Icon
wails build -nsis
```

Die kompilierte `.exe` wird in `build/bin/AurisDocs.exe` abgelegt.

---

## Keygen – Lizenzschlüssel-Generator

Das Unterverzeichnis `cmd/keygen/` enthält ein eigenständiges Go-Programm zur Erzeugung von Lizenzschlüsseln.

```bash
# Ausführen
go run ./cmd/keygen "AurisDocs GmbH"

# Beispiel-Ausgabe
# a1b2c3d4e5f6... (64 Zeichen, SHA-256 Hex)
```

### Verwendung

1. Schlüssel mit dem Firmennamen generieren
2. Ausgabe in eine Datei `license.key` schreiben
3. Datei im selben Verzeichnis wie `AurisDocs.exe` ablegen

```powershell
# Windows PowerShell
go run ./cmd/keygen "AurisDocs GmbH" | Out-File -FilePath license.key -NoNewline
```

---

## Technologie-Stack

| Schicht | Technologie | Version |
| --- | --- | --- |
| **Sprache** | Go | 1.25 |
| **Desktop-Framework** | Wails | 2.12.0 |
| **Excel-Bibliothek** | excelize | 2.11.0 |
| **PDF-Bibliothek** | pdfcpu | 0.13.0 |
| **Frontend-Bundler** | Vite | 3.x |
| **UI** | Vanilla JavaScript | – |
| **CSS-Ansatz** | Enterprise Light Theme | – |
| **XML-Parsing** | `encoding/xml` (Standardbibliothek) | – |
| **Kryptographie** | `crypto/sha256` (Standardbibliothek) | – |
| **Zielplattform** | Windows (amd64) | – |

---

## Kontakt

| Rolle | Name | Kontakt |
| --- | --- | --- |
| **Entwickler** | Vadym Shepel | [GitHub](https://github.com/vadymshepel) |
| **E-Mail** | [vadyms0102@gmail.com](mailto:vadyms0102@gmail.com) | |

---

## Lizenz

**Enterprise-Lizenz** – Alle Rechte vorbehalten. Die Nutzung ist ausschließlich mit einem gültigen `license.key` gestattet. Bei Fragen zur Lizenzierung wenden Sie sich an den AurisDocs-Support.
