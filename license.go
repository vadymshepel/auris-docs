package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
)

const licenseSecret = "AurisDocs-Core-2026-SecureSalt!@#"

// licenseFileName – Dateiname der Lizenzdatei im Arbeitsverzeichnis der Anwendung.
const licenseFileName = "license.key"

// validateLicense liest license.key aus dem angegebenen Verzeichnis und gleicht den
// SHA-256-Hash (Firmenname + Salt) ab. Gibt true zurück, wenn die Datei existiert
// und der Schlüssel übereinstimmt.
func validateLicense(dir string) bool {
	data, err := os.ReadFile(dir + "/" + licenseFileName)
	if err != nil {
		return false
	}
	expected := generateLicenseKey(companyName)
	return string(data) == expected
}

// companyName – fest codierter Name des Kundenunternehmens.
// In einer Produktivumgebung sollte dieser Wert separat übergeben oder aus einer
// Konfigurationsdatei gelesen werden.
const companyName = "AurisDocs GmbH"

// generateLicenseKey berechnet den SHA-256-Hash aus Firmenname + Salt und gibt
// die Hex-Zeichenkette zurück.
func generateLicenseKey(company string) string {
	h := sha256.New()
	h.Write([]byte(company + licenseSecret))
	return hex.EncodeToString(h.Sum(nil))
}
