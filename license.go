package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
)

const licenseSecret = "AurisDocs-Core-2026-SecureSalt!@#"

// licenseSeed – fest codierter Seed, der mit dem Keygen übereinstimmen muss.
const licenseSeed = "AurisDocs_Enterprise_Valid"

// licenseFileName – Dateiname der Lizenzdatei im Arbeitsverzeichnis der Anwendung.
const licenseFileName = "license.key"

// validateLicense liest license.key aus dem angegebenen Verzeichnis und gleicht den
// SHA-256-Hash (Seed + Salt) ab. Gibt true zurück, wenn die Datei existiert
// und der Schlüssel übereinstimmt.
func validateLicense(dir string) bool {
	data, err := os.ReadFile(dir + "/" + licenseFileName)
	if err != nil {
		return false
	}
	expected := generateLicenseKey(licenseSeed)
	return string(data) == expected
}

// generateLicenseKey berechnet den SHA-256-Hash aus Seed + Salt und gibt
// die Hex-Zeichenkette zurück.
func generateLicenseKey(seed string) string {
	h := sha256.New()
	h.Write([]byte(seed + licenseSecret))
	return hex.EncodeToString(h.Sum(nil))
}
