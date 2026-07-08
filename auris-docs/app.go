package main

import (
	"context"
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
	exe, err := os.Executable()
	if err != nil {
		a.licensed = false
		return
	}
	dir := filepath.Dir(exe)
	a.licensed = validateLicense(dir)
}

func validateLicense(dir string) bool {
	candidates := []string{
		"license.key",
		"license.txt",
		"auris_license.key",
		"auris_license.txt",
	}
	for _, name := range candidates {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err == nil && len(strings.TrimSpace(string(data))) > 0 {
			return true
		}
	}

	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".lic") {
				return true
			}
		}
	}

	return false
}

// IsLicensed gibt true zurück, wenn die Lizenz gültig ist. Wird vom Frontend beim Laden aufgerufen.
func (a *App) IsLicensed() bool {
	return a.licensed
}

// InvoiceResult beschreibt die Antwortstruktur für die Benutzeroberfläche (JavaScript)
type InvoiceResult struct {
	Success     bool   `json:"success"`
	SellerName  string `json:"sellerName"`
	TotalAmount string `json:"totalAmount"`
	TaxAmount   string `json:"taxAmount"`
	Message     string `json:"message"`
}

// InvoiceData enthält die geparsten Daten einer einzelnen Rechnung
type InvoiceData struct {
	Seller string
	Net    string
	Total  string
	Tax    string
	Warn   bool
}

// --- XML-PARSING-STRUKTUREN ---

// CrossIndustryInvoice bildet die CII-Nachrichtenstruktur ab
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

// UBLInvoice bildet die UBL-Rechnungsstruktur ab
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

func parseAnyXRechnung(fileData []byte) (InvoiceData, bool) {
	// Versuch 1: Als CII parsen
	var cii CrossIndustryInvoice
	if err := xml.Unmarshal(fileData, &cii); err == nil && cii.SupplyChainTradeTransaction.ApplicableHeaderTradeAgreement.SellerTradeParty.Name != "" {
		d := InvoiceData{
			Seller: cii.SupplyChainTradeTransaction.ApplicableHeaderTradeAgreement.SellerTradeParty.Name,
			Net:    cii.SupplyChainTradeTransaction.ApplicableHeaderTradeSettlement.SpecifiedTradeSettlementHeaderMonetarySummation.TaxBasisTotalAmount,
			Total:  cii.SupplyChainTradeTransaction.ApplicableHeaderTradeSettlement.SpecifiedTradeSettlementHeaderMonetarySummation.GrandTotalAmount,
			Tax:    cii.SupplyChainTradeTransaction.ApplicableHeaderTradeSettlement.SpecifiedTradeSettlementHeaderMonetarySummation.TaxTotalAmount,
		}
		if d.Net != "" {
			d.Warn = !amountsMatch(d.Net, d.Tax, d.Total)
		}
		return d, true
	}

	// Versuch 2: Als UBL parsen
	var ubl UBLInvoice
	if err := xml.Unmarshal(fileData, &ubl); err == nil && ubl.AccountingSupplierParty.Party.PartyName.Name != "" {
		taxAmt := "0.00"
		if len(ubl.TaxTotal) > 0 {
			taxAmt = ubl.TaxTotal[0].TaxAmount
		}
		d := InvoiceData{
			Seller: ubl.AccountingSupplierParty.Party.PartyName.Name,
			Net:    ubl.LegalMonetaryTotal.TaxExclusiveAmount,
			Total:  ubl.LegalMonetaryTotal.TaxInclusiveAmount,
			Tax:    taxAmt,
		}
		if d.Net != "" {
			d.Warn = !amountsMatch(d.Net, d.Tax, d.Total)
		}
		return d, true
	}

	return InvoiceData{}, false
}

// extractXMLFromPDF öffnet eine PDF-Datei, listet alle Anhänge (Attachments) auf
// und gibt den Inhalt des ersten .xml-Anhangs zurück (z. B. factur-x.xml oder
// zugferd-invoice.xml).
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

	// Nach einem .xml-Anhang suchen
	for _, att := range atts {
		if strings.HasSuffix(strings.ToLower(att.FileName), ".xml") {
			return io.ReadAll(att.Reader)
		}
	}

	return nil, fmt.Errorf("kein XML-Anhang in der PDF gefunden")
}

// amountsMatch prüft, ob Net + Tax == Total mit einer Toleranz von 0,009 (< 0,01 €)
func amountsMatch(net, tax, total string) bool {
	n, err1 := strconv.ParseFloat(net, 64)
	t, err2 := strconv.ParseFloat(tax, 64)
	g, err3 := strconv.ParseFloat(total, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return true // Kann nicht geprüft werden – wird als korrekt betrachtet
	}
	return math.Abs((n+t)-g) < 0.009
}

// --- GESCHÄFTSLOGIK – VERARBEITUNG ---

// processFilesList generiert einen Bericht aus einer Liste von Dateipfaden
func (a *App) processFilesList(folderPath string, files []string) InvoiceResult {
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Sheet1"
	headers := []string{"Имя файла", "Продавец (Seller)", "Сумма Брутто (EUR)", "Налог НДС (EUR)", "Статус"}

	// Kopfzeilenstil: dunkelblauer Hintergrund, weiße fette Schrift
	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF", Size: 11},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"002060"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "bottom", Color: "FFFFFF", Style: 1},
		},
	})
	if err != nil {
		return InvoiceResult{Success: false, Message: "Не удалось создать стиль шапки."}
	}

	// Warnzeilenstil: blassroter Hintergrund
	warnStyle, err := f.NewStyle(&excelize.Style{
		Fill: excelize.Fill{Type: "pattern", Color: []string{"FFC7CE"}, Pattern: 1},
	})
	if err != nil {
		return InvoiceResult{Success: false, Message: "Не удалось создать стиль предупреждения."}
	}

	// Kopfzeile schreiben
	for i, h := range headers {
		col, _ := excelize.ColumnNumberToName(i + 1)
		cell := col + "1"
		f.SetCellValue(sheet, cell, h)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	count := 0
	for _, path := range files {
		ext := strings.ToLower(filepath.Ext(path))
		var data []byte
		var err error

		if ext == ".pdf" {
			// ZUGFeRD: XML aus PDF-Anhang extrahieren
			data, err = extractXMLFromPDF(path)
		} else {
			// Reine XML-Datei (XRechnung CII/UBL)
			data, err = os.ReadFile(path)
		}
		if err != nil {
			continue
		}

		inv, ok := parseAnyXRechnung(data)
		if ok {
			row := count + 2
			f.SetCellValue(sheet, fmt.Sprintf("A%d", row), filepath.Base(path))
			f.SetCellValue(sheet, fmt.Sprintf("B%d", row), inv.Seller)
			f.SetCellValue(sheet, fmt.Sprintf("C%d", row), inv.Total)
			f.SetCellValue(sheet, fmt.Sprintf("D%d", row), inv.Tax)
			if inv.Warn {
				f.SetCellValue(sheet, fmt.Sprintf("E%d", row), "WARN: Расхождение в расчетах")
				f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("E%d", row), warnStyle)
			}
			count++
		}
	}

	if count == 0 {
		return InvoiceResult{Success: false, Message: "В выбранном источнике нет валидных файлов XRechnung."}
	}

	// Automatische Spaltenbreite (Heuristik: maximale Wertlänge)
	for colIdx := 1; colIdx <= len(headers); colIdx++ {
		col, _ := excelize.ColumnNumberToName(colIdx)
		maxLen := 0
		for row := 1; row <= count+1; row++ {
			cell := fmt.Sprintf("%s%d", col, row)
			val, err := f.GetCellValue(sheet, cell)
			if err == nil {
				runes := len([]rune(val))
				if runes > maxLen {
					maxLen = runes
				}
			}
		}
		f.SetColWidth(sheet, col, col, float64(maxLen)+4)
	}

	// Autofilter für alle Datenspalten
	lastCol, _ := excelize.ColumnNumberToName(len(headers))
	f.AutoFilter(sheet, fmt.Sprintf("A1:%s%d", lastCol, count+1), []excelize.AutoFilterOptions{})

	xlsxPath := filepath.Join(folderPath, "invoice_report.xlsx")
	if err := f.SaveAs(xlsxPath); err != nil {
		return InvoiceResult{Success: false, Message: "Не удалось сохранить файл отчета."}
	}

	return InvoiceResult{
		Success:     true,
		SellerName:  fmt.Sprintf("Успешно обработано: %d шт.", count),
		TotalAmount: "Отчет сформирован",
		TaxAmount:   "invoice_report.xlsx",
		Message:     "✅ Анализ документов завершен!",
	}
}

// ProcessFolder wird per Button ausgelöst: öffnet den Ordnerdialog
func (a *App) ProcessFolder() InvoiceResult {
	if !a.licensed {
		return InvoiceResult{Success: false, Message: "Лицензия не найдена. Обратитесь в AurisDocs Support"}
	}
	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Выберите папку со счетами XRechnung",
	})
	if err != nil || folder == "" {
		return InvoiceResult{Success: false, Message: "Папка не выбрана"}
	}

	entries, _ := os.ReadDir(folder)
	var paths []string
	for _, e := range entries {
		if !e.IsDir() && (strings.HasSuffix(strings.ToLower(e.Name()), ".xml") || strings.HasSuffix(strings.ToLower(e.Name()), ".pdf")) {
			paths = append(paths, filepath.Join(folder, e.Name()))
		}
	}
	return a.processFilesList(folder, paths)
}

// ProcessDroppedFiles wird bei Drag & Drop von Dateien aufgerufen
func (a *App) ProcessDroppedFiles(paths []string) InvoiceResult {
	if !a.licensed {
		return InvoiceResult{Success: false, Message: "Лицензия не найдена. Обратитесь в AurisDocs Support"}
	}
	if len(paths) == 0 {
		return InvoiceResult{Success: false, Message: "Файлы не переданы"}
	}
	// Bericht neben der ersten abgelegten Datei speichern
	return a.processFilesList(filepath.Dir(paths[0]), paths)
}
