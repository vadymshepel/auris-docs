package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jung-kurt/gofpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	qrcode "github.com/skip2/go-qrcode"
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

// IsLicensed gibt true zurГјck, wenn die Lizenz gГјltig ist.
func (a *App) IsLicensed() bool {
	return a.licensed
}

// VerifyLicense prГјft einen vom Benutzer eingegebenen LizenzschlГјssel.
func (a *App) VerifyLicense(key string) bool {
	if VerifyLicense(key) {
		a.licensed = true
		runtime.EventsEmit(a.ctx, "license-ok")
		return true
	}
	return false
}

// InvoiceEntry reprГ¤sentiert eine geparste Rechnung fГјr die UI.
type InvoiceEntry struct {
	Filename string `json:"filename"`
	Path     string `json:"path"`
	Seller   string `json:"seller"`
	Net      string `json:"net"`
	Total    string `json:"total"`
	Tax      string `json:"tax"`
	Status   string `json:"status"`
	Warn     bool   `json:"warn"`
	Format   string `json:"format"`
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
			Format: "CII",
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
			Format: "UBL",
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
		return nil, fmt.Errorf("PDF kann nicht geГ¶ffnet werden: %w", err)
	}
	defer f.Close()

	conf := model.NewDefaultConfiguration()
	atts, err := api.Attachments(f, conf)
	if err != nil {
		return nil, fmt.Errorf("PDF-AnhГ¤nge nicht lesbar: %w", err)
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

// --- Г–FFENTLICHE METHODEN (Frontend-Bindings) ---

// SelectFiles Г¶ffnet einen nativen Mehrfachauswahl-Dialog fГјr XML- und PDF-Dateien.
func (a *App) SelectFiles() []string {
	if !a.licensed {
		return nil
	}
	files, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "XRechnung-Dateien auswГ¤hlen (*.xml, *.pdf)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Rechnungsdateien (*.xml;*.pdf)", Pattern: "*.xml;*.pdf"},
		},
	})
	if err != nil || len(files) == 0 {
		return []string{}
	}
	return files
}

// SelectFolder Г¶ffnet einen nativen Ordnerauswahl-Dialog.
func (a *App) SelectFolder() string {
	if !a.licensed {
		return ""
	}
	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Verzeichnis mit XRechnung-Dateien auswГ¤hlen",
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

// ExportToExcel erzeugt aus der Гјbergebenen Liste von RechnungseintrГ¤gen eine
// Excel-Datei im vom Benutzer gewГ¤hlten Verzeichnis.
func (a *App) ExportToExcel(entries []InvoiceEntry) InvoiceResult {
	if len(entries) == 0 {
		return InvoiceResult{Success: false, Message: "Keine EintrГ¤ge zum Exportieren vorhanden."}
	}

	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Zielverzeichnis fГјr den Export auswГ¤hlen",
	})
	if err != nil || folder == "" {
		return InvoiceResult{Success: false, Message: "Kein Zielverzeichnis ausgewГ¤hlt."}
	}

	f := excelize.NewFile()
	defer f.Close()

	sheet := "Sheet1"
	headers := []string{"Dateiname", "VerkГ¤ufer (Seller)", "Bruttobetrag (EUR)", "MwSt. (EUR)", "Status"}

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
		SellerName:  fmt.Sprintf("%d EintrГ¤ge exportiert", count),
		TotalAmount: "invoice_report.xlsx",
		TaxAmount:   folder,
		Message:     "Export erfolgreich abgeschlossen.",
	}
}

// InvoiceData enthГ¤lt alle Daten fГјr die PDF-Rechnungserstellung.
type InvoiceData struct {
	InvoiceNumber string        `json:"invoiceNumber"`
	InvoiceDate   string        `json:"invoiceDate"`
	DueDate       string        `json:"dueDate"`
	SenderName    string        `json:"senderName"`
	SenderStreet  string        `json:"senderStreet"`
	SenderCity    string        `json:"senderCity"`
	SenderPhone   string        `json:"senderPhone"`
	SenderEmail   string        `json:"senderEmail"`
	RecipientName string        `json:"recipientName"`
	RecipientAddr string        `json:"recipientAddr"`
	Items         []InvoiceItem `json:"items"`
	NetTotal      string        `json:"netTotal"`
	TaxRate       string        `json:"taxRate"`
	TaxAmount     string        `json:"taxAmount"`
	GrossTotal    string        `json:"grossTotal"`
	IBAN          string        `json:"iban"`
	BIC           string        `json:"bic"`
	HRB           string        `json:"hrb"`
	UStID         string        `json:"ustId"`
}

// InvoiceItem reprГ¤sentiert eine Position in der Rechnung.
type InvoiceItem struct {
	Description string `json:"description"`
	Quantity    string `json:"quantity"`
	UnitPrice   string `json:"unitPrice"`
	TotalPrice  string `json:"totalPrice"`
}

// generateGiroCode erzeugt einen EPC-QR-Code (GiroCode) als PNG-Bilddaten.
// Format: EPC 001, UTF-8, Medium error correction.
func generateGiroCode(data InvoiceData) ([]byte, error) {
	// EPC-QR-Code nach European Payments Council Standard (Version 001)
	// Jede Zeile endet mit LF (\n), keine Leerzeichen am Zeilenende.
	epc := "BCD\n"                                                                   // Service Tag
	epc += "001\n"                                                                   // Version
	epc += "1\n"                                                                     // Character set: 1 = UTF-8
	epc += "SCT\n"                                                                   // Identification: SEPA Credit Transfer
	epc += data.BIC + "\n"                                                           // BIC
	epc += data.SenderName + "\n"                                                    // Name des ZahlungsempfГ¤ngers
	epc += cleanIBAN(data.IBAN) + "\n"                                               // IBAN
	epc += "EUR" + formatEPCAmount(data.GrossTotal) + "\n"                           // Betrag
	epc += "\n"                                                                      // Purpose (4-zeichen Code, optional)
	epc += "\n"                                                                      // Structured remittance (ISO 11649, optional)
	epc += fmt.Sprintf("Rechnung %s %s", data.InvoiceNumber, data.SenderName) + "\n" // Unstructured remittance
	epc += "\n"                                                                      // Hinweis (optional)

	qr, err := qrcode.New(epc, qrcode.Medium)
	if err != nil {
		return nil, fmt.Errorf("QR-Code-Erzeugung fehlgeschlagen: %w", err)
	}

	var buf bytes.Buffer
	img := qr.Image(256)
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("PNG-Kodierung fehlgeschlagen: %w", err)
	}
	return buf.Bytes(), nil
}

// cleanIBAN entfernt Leerzeichen aus der IBAN.
func cleanIBAN(iban string) string {
	return strings.ReplaceAll(iban, " ", "")
}

// formatEPCAmount formatiert einen Euro-Betrag fГјr EPC (z.B. "1234.56" -> "EUR1234.56").
// Der volle Aufruf ist bereits in der EPC-Zeichenkette enthalten; diese Funktion
// gibt nur den Betragsteil ohne "EUR"-PrГ¤fix zurГјck.
func formatEPCAmount(amount string) string {
	// Entferne eventuelle Leerzeichen und в‚¬-Zeichen
	s := strings.TrimSpace(amount)
	s = strings.ReplaceAll(s, "в‚¬", "")
	s = strings.ReplaceAll(s, "EUR", "")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, ",", ".")
	// Stelle sicher, dass genau zwei Nachkommastellen vorhanden sind
	if !strings.Contains(s, ".") {
		s += ".00"
	}
	parts := strings.Split(s, ".")
	if len(parts) == 2 && len(parts[1]) > 2 {
		parts[1] = parts[1][:2]
	}
	if len(parts) == 2 && len(parts[1]) == 1 {
		parts[1] = parts[1] + "0"
	}
	if len(parts) >= 2 {
		s = parts[0] + "." + parts[1]
	}
	return s
}

// GenerateInvoicePDF erzeugt eine DIN 5008-konforme PDF-Rechnung mit
// integriertem EPC-QR-Code (GiroCode) und gibt den Dateipfad zurГјck.
func (a *App) GenerateInvoicePDF(data InvoiceData) (string, error) {
	if !a.licensed {
		return "", fmt.Errorf("Lizenz erforderlich")
	}

	// WГ¤hle Speicherort
	savePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "PDF-Rechnung speichern unter",
		DefaultFilename: fmt.Sprintf("Rechnung_%s.pdf", strings.ReplaceAll(data.InvoiceNumber, "/", "-")),
		Filters: []runtime.FileFilter{
			{DisplayName: "PDF-Dateien (*.pdf)", Pattern: "*.pdf"},
		},
	})
	if err != nil || savePath == "" {
		return "", fmt.Errorf("kein Speicherort ausgewГ¤hlt")
	}

	// GiroCode QR-Code generieren
	qrPNG, err := generateGiroCode(data)
	if err != nil {
		return "", fmt.Errorf("QR-Code-Generierung fehlgeschlagen: %w", err)
	}
	qrReader := bytes.NewReader(qrPNG)
	qrImg, _, err := image.Decode(qrReader)
	if err != nil {
		return "", fmt.Errorf("QR-Bild-Dekodierung fehlgeschlagen: %w", err)
	}
	// Schreibe QR als temporГ¤re PNG-Datei fГјr gofpdf.ImageOptions
	qrTmpFile, err := os.CreateTemp("", "girocode-*.png")
	if err != nil {
		return "", fmt.Errorf("TemporГ¤re QR-Datei kann nicht erstellt werden: %w", err)
	}
	qrTmpPath := qrTmpFile.Name()
	defer os.Remove(qrTmpPath)
	if err := png.Encode(qrTmpFile, qrImg); err != nil {
		qrTmpFile.Close()
		return "", fmt.Errorf("QR-PNG-Kodierung fehlgeschlagen: %w", err)
	}
	qrTmpFile.Close()

	// DIN-A4, Einheit mm
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(20, 20, 20)
	pdf.SetAutoPageBreak(true, 25)

	// DIN 5008 Layout-Konstanten
	leftMargin := 20.0
	rightMargin := 190.0

	pdf.AddPage()

	// === Logo / Firmenname (rechts oben) ===
	logoFound := false
	candidates := []string{
		"assets/logo.png",
		filepath.Join("frontend", "src", "assets", "images", "logo-universal.png"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			pdf.ImageOptions(p, 150, 15, 40, 0, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")
			logoFound = true
			break
		}
	}
	if !logoFound {
		pdf.SetFont("Helvetica", "B", 16)
		pdf.SetTextColor(101, 163, 13)
		pdf.SetXY(130, 20)
		pdf.CellFormat(60, 10, "AurisDocs", "", 0, "R", false, 0, "")
		pdf.SetTextColor(30, 41, 59)
	}

	// === Absender (links oben) ===
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetXY(leftMargin, 20)
	pdf.MultiCell(70, 4, data.SenderName+"\n"+data.SenderStreet+"\n"+data.SenderCity+"\nTel: "+data.SenderPhone+"\nE-Mail: "+data.SenderEmail, "", "L", false)

	// === EmpfГ¤nger (links, unter Absender) ===
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetXY(leftMargin, 55)
	pdf.MultiCell(85, 5, data.RecipientName+"\n"+data.RecipientAddr, "", "L", false)

	// === Rechnungsdaten (rechts neben EmpfГ¤nger) ===
	pdf.SetFont("Helvetica", "B", 18)
	pdf.SetTextColor(101, 163, 13)
	pdf.SetXY(120, 55)
	pdf.Cell(70, 8, "RECHNUNG")
	pdf.SetTextColor(30, 41, 59)

	pdf.SetFont("Helvetica", "", 9)
	dataBlock := [][]string{
		{"Rechnungsnummer:", data.InvoiceNumber},
		{"Rechnungsdatum:", data.InvoiceDate},
		{"FГ¤lligkeitsdatum:", data.DueDate},
		{"Steuernummer:", data.UStID},
	}
	y := 68.0
	for _, row := range dataBlock {
		pdf.SetFont("Helvetica", "B", 9)
		pdf.SetXY(120, y)
		pdf.Cell(35, 5, row[0])
		pdf.SetFont("Helvetica", "", 9)
		pdf.SetXY(155, y)
		pdf.Cell(35, 5, row[1])
		y += 5.5
	}

	// === Trennlinie ===
	pdf.SetDrawColor(226, 232, 240)
	pdf.Line(leftMargin, 105, rightMargin, 105)

	// === Positionstabelle ===
	tableTop := 110.0
	colPos := []float64{leftMargin, 28, 100, 130, 160}
	colWidths := []float64{8, 72, 30, 30, 30}
	colAligns := []string{"C", "L", "R", "R", "R"}
	headers := []string{"Pos.", "Beschreibung", "Menge", "Einzelpreis", "Gesamtpreis"}

	// Tabellenkopf
	pdf.SetFillColor(241, 245, 249)
	pdf.SetFont("Helvetica", "B", 8)
	pdf.SetXY(leftMargin, tableTop)
	for i, h := range headers {
		pdf.SetX(colPos[i])
		pdf.CellFormat(colWidths[i], 7, h, "", 0, colAligns[i], true, 0, "")
	}

	// Tabellenzeilen
	pdf.SetFont("Helvetica", "", 9)
	rowY := tableTop + 8
	for idx, item := range data.Items {
		pdf.SetX(colPos[0])
		pdf.CellFormat(colWidths[0], 6, fmt.Sprintf("%d", idx+1), "", 0, "C", false, 0, "")
		pdf.SetX(colPos[1])
		pdf.CellFormat(colWidths[1], 6, item.Description, "", 0, "L", false, 0, "")
		pdf.SetX(colPos[2])
		pdf.CellFormat(colWidths[2], 6, item.Quantity, "", 0, "R", false, 0, "")
		pdf.SetX(colPos[3])
		pdf.CellFormat(colWidths[3], 6, item.UnitPrice+" EUR", "", 0, "R", false, 0, "")
		pdf.SetX(colPos[4])
		pdf.CellFormat(colWidths[4], 6, item.TotalPrice+" EUR", "", 0, "R", false, 0, "")
		rowY += 6.5

		pdf.SetDrawColor(226, 232, 240)
		pdf.Line(leftMargin, rowY-0.5, rightMargin, rowY-0.5)
	}

	// === Summenblock (rechtsbГјndig) ===
	sumY := rowY + 8
	summaries := []struct{ label, value string }{
		{"Nettobetrag:", data.NetTotal + " EUR"},
		{"MwSt. (" + data.TaxRate + "%):", data.TaxAmount + " EUR"},
	}
	pdf.SetFont("Helvetica", "", 9)
	for _, s := range summaries {
		pdf.SetXY(140, sumY)
		pdf.CellFormat(20, 5, s.label, "", 0, "R", false, 0, "")
		pdf.SetXY(160, sumY)
		pdf.CellFormat(30, 5, s.value, "", 0, "R", false, 0, "")
		sumY += 6
	}

	// Gesamtbetrag (fett)
	pdf.SetDrawColor(101, 163, 13)
	pdf.Line(140, sumY, rightMargin, sumY)
	sumY += 3
	pdf.SetFont("Helvetica", "B", 12)
	pdf.SetTextColor(101, 163, 13)
	pdf.SetXY(140, sumY)
	pdf.CellFormat(20, 7, "Gesamt:", "", 0, "R", false, 0, "")
	pdf.SetXY(160, sumY)
	pdf.CellFormat(30, 7, data.GrossTotal+" EUR", "", 0, "R", false, 0, "")
	pdf.SetTextColor(30, 41, 59)

	// === Bankverbindung + GiroCode (unten links) ===
	footerY := 245.0
	pdf.SetFont("Helvetica", "B", 8)
	pdf.SetXY(leftMargin, footerY)
	pdf.Cell(60, 4, "Bankverbindung:")
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetXY(leftMargin, footerY+5)
	pdf.Cell(80, 4, "IBAN: "+data.IBAN)
	pdf.SetXY(leftMargin, footerY+10)
	pdf.Cell(80, 4, "BIC:  "+data.BIC)

	// GiroCode QR rechts unten im Footerbereich
	pdf.ImageOptions(qrTmpPath, 145, footerY-2, 38, 38, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")
	pdf.SetFont("Helvetica", "", 6)
	pdf.SetXY(145, footerY+37)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(38, 3, "GiroCode (EPC-QR)", "", 0, "C", false, 0, "")

	// === Rechtliches (unterster Bereich) ===
	pdf.SetFont("Helvetica", "", 7)
	pdf.SetXY(leftMargin, footerY+22)
	pdf.SetTextColor(100, 116, 139)
	pdf.Cell(0, 4, data.SenderName+" | "+data.SenderStreet+" | "+data.SenderCity)
	pdf.SetXY(leftMargin, footerY+26)
	pdf.Cell(0, 4, "HRB: "+data.HRB+" | USt-IdNr: "+data.UStID)
	pdf.SetXY(leftMargin, footerY+30)
	pdf.Cell(0, 4, "GeschГ¤ftsfГјhrer: Mustermann GmbH | Gerichtsstand: Berlin")

	// PDF speichern
	err = pdf.OutputFileAndClose(savePath)
	if err != nil {
		return "", fmt.Errorf("Fehler beim Schreiben der PDF: %w", err)
	}

	return savePath, nil
}

// ExportToDATEV erzeugt eine DATEV-konforme CSV-Datei (EXTF-Format,
// Trennzeichen Semikolon) im vom Benutzer gewГ¤hlten Verzeichnis.
func (a *App) ExportToDATEV(entries []InvoiceEntry) InvoiceResult {
	if len(entries) == 0 {
		return InvoiceResult{Success: false, Message: "Keine EintrГ¤ge zum Exportieren vorhanden."}
	}

	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Zielverzeichnis fГјr den DATEV-Export auswГ¤hlen",
	})
	if err != nil || folder == "" {
		return InvoiceResult{Success: false, Message: "Kein Zielverzeichnis ausgewГ¤hlt."}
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
	const defaultKonto = "4400"      // ErlГ¶se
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
		SellerName:  fmt.Sprintf("%d EintrГ¤ge exportiert", len(entries)),
		TotalAmount: "datev_export.csv",
		TaxAmount:   folder,
		Message:     "DATEV-Export erfolgreich abgeschlossen.",
	}
}

