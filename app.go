package main

import (
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/xuri/excelize/v2"
)

// App beschreibt die Struktur der Anwendung
type App struct {
	ctx      context.Context
	licensed bool
}

// NewApp erzeugt eine neue App-Instanz
func NewApp() *App {
	return &App{}
}

// startup wird beim Anwendungsstart aufgerufen und speichert den OS-Kontext
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.licensed = validateLicense()
	if a.licensed {
		runtime.EventsEmit(a.ctx, "license-ok")
	} else {
		runtime.EventsEmit(a.ctx, "license-failed")
	}
}

// IsLicensed gibt true zurück, wenn die Lizenz gültig ist.
func (a *App) IsLicensed() bool {
	return a.licensed
}

// VerifyLicense prüft einen vom Benutzer eingegebenen Lizenzschlüssel.
func (a *App) VerifyLicense(key string) bool {
	if VerifyLicense(key) {
		a.licensed = true
		runtime.EventsEmit(a.ctx, "license-ok")
		return true
	}
	return false
}

// InvoiceEntry repräsentiert eine geparste Rechnung für die UI.
type InvoiceEntry struct {
	Filename string `json:"filename"`
	Path     string `json:"path"`
	Seller   string `json:"seller"`
	Net      string `json:"net"`
	Total    string `json:"total"`
	Tax      string `json:"tax"`
	Status   string `json:"status"`
	Warn     bool   `json:"warn"`
}

// InvoiceResult beschreibt die Antwort auf einen Export-Vorgang.
type InvoiceResult struct {
	Success     bool   `json:"success"`
	SellerName  string `json:"sellerName"`
	TotalAmount string `json:"totalAmount"`
	TaxAmount   string `json:"taxAmount"`
	Message     string `json:"message"`
}

// --- XML-PARSING-STRUKTUREN ---

type CrossIndustryInvoice struct {
	XMLName                     xml.Name `xml:"CrossIndustryInvoice"`
	SupplyChainTradeTransaction struct {
		ApplicableHeaderTradeAgreement struct {
			SellerTradeParty struct {
				Name string `xml:"Name"`
			} `xml:"SellerTradeParty"`
		} `xml:"ApplicableHeaderTradeAgreement"`
		ApplicableHeaderTradeSettlement struct {
			SpecifiedTradeSettlementHeaderMonetarySummation struct {
				TaxBasisTotalAmount string `xml:"TaxBasisTotalAmount"`
				GrandTotalAmount    string `xml:"GrandTotalAmount"`
				TaxTotalAmount      string `xml:"TaxTotalAmount"`
			} `xml:"SpecifiedTradeSettlementHeaderMonetarySummation"`
		} `xml:"ApplicableHeaderTradeSettlement"`
	} `xml:"SupplyChainTradeTransaction"`
}

type UBLInvoice struct {
	XMLName                 xml.Name `xml:"Invoice"`
	AccountingSupplierParty struct {
		Party struct {
			PartyName struct {
				Name string `xml:"Name"`
			} `xml:"PartyName"`
		} `xml:"Party"`
	} `xml:"AccountingSupplierParty"`
	LegalMonetaryTotal struct {
		TaxExclusiveAmount string `xml:"TaxExclusiveAmount"`
		TaxInclusiveAmount string `xml:"TaxInclusiveAmount"`
	} `xml:"LegalMonetaryTotal"`
	TaxTotal []struct {
		TaxAmount string `xml:"TaxAmount"`
	} `xml:"TaxTotal"`
}

// --- UNIVERSELLER PARSING-ALGORITHMUS ---

func parseAnyXRechnung(fileData []byte) (InvoiceEntry, bool) {
	var cii CrossIndustryInvoice
	if err := xml.Unmarshal(fileData, &cii); err == nil && cii.SupplyChainTradeTransaction.ApplicableHeaderTradeAgreement.SellerTradeParty.Name != "" {
		s := cii.SupplyChainTradeTransaction.ApplicableHeaderTradeSettlement.SpecifiedTradeSettlementHeaderMonetarySummation
		entry := InvoiceEntry{
			Seller: cii.SupplyChainTradeTransaction.ApplicableHeaderTradeAgreement.SellerTradeParty.Name,
			Net:    s.TaxBasisTotalAmount,
			Total:  s.GrandTotalAmount,
			Tax:    s.TaxTotalAmount,
			Status: "OK",
		}
		if entry.Net != "" && !amountsMatch(entry.Net, entry.Tax, entry.Total) {
			entry.Status = "WARN"
			entry.Warn = true
		}
		return entry, true
	}

	var ubl UBLInvoice
	if err := xml.Unmarshal(fileData, &ubl); err == nil && ubl.AccountingSupplierParty.Party.PartyName.Name != "" {
		taxAmt := "0.00"
		if len(ubl.TaxTotal) > 0 {
			taxAmt = ubl.TaxTotal[0].TaxAmount
		}
		entry := InvoiceEntry{
			Seller: ubl.AccountingSupplierParty.Party.PartyName.Name,
			Net:    ubl.LegalMonetaryTotal.TaxExclusiveAmount,
			Total:  ubl.LegalMonetaryTotal.TaxInclusiveAmount,
			Tax:    taxAmt,
			Status: "OK",
		}
		if entry.Net != "" && !amountsMatch(entry.Net, entry.Tax, entry.Total) {
			entry.Status = "WARN"
			entry.Warn = true
		}
		return entry, true
	}

	return InvoiceEntry{}, false
}

func extractXMLFromPDF(filePath string) ([]byte, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("PDF kann nicht geöffnet werden: %w", err)
	}
	defer f.Close()

	conf := model.NewDefaultConfiguration()
	atts, err := api.Attachments(f, conf)
	if err != nil {
		return nil, fmt.Errorf("PDF-Anhänge nicht lesbar: %w", err)
	}

	for _, att := range atts {
		if strings.HasSuffix(strings.ToLower(att.FileName), ".xml") {
			return io.ReadAll(att.Reader)
		}
	}

	return nil, fmt.Errorf("kein XML-Anhang in der PDF gefunden")
}

func amountsMatch(net, tax, total string) bool {
	n, err1 := strconv.ParseFloat(net, 64)
	t, err2 := strconv.ParseFloat(tax, 64)
	g, err3 := strconv.ParseFloat(total, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return true
	}
	return math.Abs((n+t)-g) < 0.009
}

// --- PARSE-PIPELINE ---

func parseInvoiceFiles(paths []string) []InvoiceEntry {
	var results []InvoiceEntry
	for _, path := range paths {
		ext := strings.ToLower(filepath.Ext(path))
		var data []byte
		var err error

		if ext == ".pdf" {
			data, err = extractXMLFromPDF(path)
		} else {
			data, err = os.ReadFile(path)
		}
		if err != nil {
			continue
		}

		entry, ok := parseAnyXRechnung(data)
		if ok {
			entry.Filename = filepath.Base(path)
			entry.Path = path
			results = append(results, entry)
		}
	}
	return results
}

// --- RAW-INHALT-LESER ---

// GetRawInvoiceContent liefert den Quell-XML-Inhalt einer Rechnungsdatei.
// Bei .xml-Dateien wird der Dateiinhalt direkt gelesen, bei .pdf das
// eingebettete XML extrahiert.
func (a *App) GetRawInvoiceContent(filePath string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	var data []byte
	var err error

	if ext == ".pdf" {
		data, err = extractXMLFromPDF(filePath)
	} else {
		data, err = os.ReadFile(filePath)
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// --- ÖFFENTLICHE METHODEN (Frontend-Bindings) ---

// SelectFiles öffnet einen nativen Mehrfachauswahl-Dialog für XML- und PDF-Dateien.
func (a *App) SelectFiles() []string {
	if !a.licensed {
		return nil
	}
	files, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "XRechnung-Dateien auswählen (*.xml, *.pdf)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Rechnungsdateien (*.xml;*.pdf)", Pattern: "*.xml;*.pdf"},
		},
	})
	if err != nil || len(files) == 0 {
		return []string{}
	}
	return files
}

// SelectFolder öffnet einen nativen Ordnerauswahl-Dialog.
func (a *App) SelectFolder() string {
	if !a.licensed {
		return ""
	}
	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Verzeichnis mit XRechnung-Dateien auswählen",
	})
	if err != nil || folder == "" {
		return ""
	}
	return folder
}

func (a *App) ProcessFolder(folder string) []InvoiceEntry {
	if !a.licensed {
		return nil
	}

	entries, _ := os.ReadDir(folder)
	var paths []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".pdf") {
			paths = append(paths, filepath.Join(folder, e.Name()))
		}
	}
	return parseInvoiceFiles(paths)
}

func (a *App) ProcessDroppedFiles(paths []string) []InvoiceEntry {
	if !a.licensed {
		return nil
	}
	if len(paths) == 0 {
		return nil
	}
	return parseInvoiceFiles(paths)
}

// ExportToExcel erzeugt aus der übergebenen Liste von Rechnungseinträgen eine
// Excel-Datei im vom Benutzer gewählten Verzeichnis.
func (a *App) ExportToExcel(entries []InvoiceEntry) InvoiceResult {
	if len(entries) == 0 {
		return InvoiceResult{Success: false, Message: "Keine Einträge zum Exportieren vorhanden."}
	}

	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Zielverzeichnis für den Export auswählen",
	})
	if err != nil || folder == "" {
		return InvoiceResult{Success: false, Message: "Kein Zielverzeichnis ausgewählt."}
	}

	f := excelize.NewFile()
	defer f.Close()

	sheet := "Sheet1"
	headers := []string{"Dateiname", "Verkäufer (Seller)", "Bruttobetrag (EUR)", "MwSt. (EUR)", "Status"}

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF", Size: 11},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"002060"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "bottom", Color: "FFFFFF", Style: 1},
		},
	})
	if err != nil {
		return InvoiceResult{Success: false, Message: "Fehler beim Erstellen des Kopfzeilenstils."}
	}

	warnStyle, err := f.NewStyle(&excelize.Style{
		Fill: excelize.Fill{Type: "pattern", Color: []string{"FFC7CE"}, Pattern: 1},
	})
	if err != nil {
		return InvoiceResult{Success: false, Message: "Fehler beim Erstellen des Warnstils."}
	}

	for i, h := range headers {
		col, _ := excelize.ColumnNumberToName(i + 1)
		cell := col + "1"
		f.SetCellValue(sheet, cell, h)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	for i, entry := range entries {
		row := i + 2
		f.SetCellValue(sheet, fmt.Sprintf("A%d", row), entry.Filename)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", row), entry.Seller)
		f.SetCellValue(sheet, fmt.Sprintf("C%d", row), entry.Total)
		f.SetCellValue(sheet, fmt.Sprintf("D%d", row), entry.Tax)
		f.SetCellValue(sheet, fmt.Sprintf("E%d", row), entry.Status)
		if entry.Warn {
			f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("E%d", row), warnStyle)
		}
	}

	count := len(entries)
	for colIdx := 1; colIdx <= len(headers); colIdx++ {
		col, _ := excelize.ColumnNumberToName(colIdx)
		maxLen := 0
		for row := 1; row <= count+1; row++ {
			cell := fmt.Sprintf("%s%d", col, row)
			val, _ := f.GetCellValue(sheet, cell)
			runes := len([]rune(val))
			if runes > maxLen {
				maxLen = runes
			}
		}
		f.SetColWidth(sheet, col, col, float64(maxLen)+4)
	}

	lastCol, _ := excelize.ColumnNumberToName(len(headers))
	f.AutoFilter(sheet, fmt.Sprintf("A1:%s%d", lastCol, count+1), []excelize.AutoFilterOptions{})

	xlsxPath := filepath.Join(folder, "invoice_report.xlsx")
	if err := f.SaveAs(xlsxPath); err != nil {
		return InvoiceResult{Success: false, Message: "Fehler beim Speichern der Excel-Datei."}
	}

	return InvoiceResult{
		Success:     true,
		SellerName:  fmt.Sprintf("%d Einträge exportiert", count),
		TotalAmount: "invoice_report.xlsx",
		TaxAmount:   folder,
		Message:     "Export erfolgreich abgeschlossen.",
	}
}

// ExportToDATEV erzeugt eine DATEV-konforme CSV-Datei (EXTF-Format,
// Trennzeichen Semikolon) im vom Benutzer gewählten Verzeichnis.
func (a *App) ExportToDATEV(entries []InvoiceEntry) InvoiceResult {
	if len(entries) == 0 {
		return InvoiceResult{Success: false, Message: "Keine Einträge zum Exportieren vorhanden."}
	}

	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Zielverzeichnis für den DATEV-Export auswählen",
	})
	if err != nil || folder == "" {
		return InvoiceResult{Success: false, Message: "Kein Zielverzeichnis ausgewählt."}
	}

	path := filepath.Join(folder, "datev_export.csv")
	file, err := os.Create(path)
	if err != nil {
		return InvoiceResult{Success: false, Message: "Fehler beim Erstellen der CSV-Datei."}
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	writer.Comma = ';'

	// DATEV EXTF-Header
	header := []string{
		"Umsatz", "Soll/Haben", "Konto", "Gegenkonto",
		"Belegdatum", "Belegfeld 1", "Buchungstext",
	}
	if err := writer.Write(header); err != nil {
		return InvoiceResult{Success: false, Message: "Fehler beim Schreiben des CSV-Headers."}
	}

	// Standard-Kontennummern (DATEV SKR04)
	const defaultKonto = "4400"      // Erlöse
	const defaultGegenkonto = "1000" // Kasse/Bank
	const defaultBelegdatum = "01.01.2025"

	for _, e := range entries {
		sollHaben := "H" // Haben = Einnahme
		row := []string{
			e.Total,
			sollHaben,
			defaultKonto,
			defaultGegenkonto,
			defaultBelegdatum,
			e.Filename,
			e.Seller,
		}
		if err := writer.Write(row); err != nil {
			writer.Flush()
			return InvoiceResult{Success: false, Message: "Fehler beim Schreiben einer CSV-Zeile."}
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return InvoiceResult{Success: false, Message: "Fehler beim Schreiben der CSV-Datei."}
	}

	return InvoiceResult{
		Success:     true,
		SellerName:  fmt.Sprintf("%d Einträge exportiert", len(entries)),
		TotalAmount: "datev_export.csv",
		TaxAmount:   folder,
		Message:     "DATEV-Export erfolgreich abgeschlossen.",
	}
}
