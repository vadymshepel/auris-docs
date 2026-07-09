package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

const licenseSecret = "AurisDocs-Core-2026-SecureSalt!@#"

// licenseSeed – fest codierter Seed, der mit dem Keygen übereinstimmen muss.
const licenseSeed = "AurisDocs_Enterprise_Valid"

// getLicenseFilePath liefert den vollständigen Pfad zur Lizenzdatei
// unter dem systemeigenen Konfigurationsverzeichnis (AppData/Roaming auf Windows).
// Erstellt die AurisDocs-Verzeichnisstruktur, falls sie noch nicht existiert.
func getLicenseFilePath() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("Konfigurationsverzeichnis nicht ermittelbar: %w", err)
	}
	dir := filepath.Join(cfgDir, "AurisDocs")
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Fehler beim Erstellen des Konfigurationsordners %s: %v\n", dir, err)
		return "", fmt.Errorf("Konfigurationsordner konnte nicht erstellt werden: %w", err)
	}
	return filepath.Join(dir, "license.dat"), nil
}

// saveLicense speichert den Lizenzschlüssel persistent in der Lizenzdatei.
func saveLicense(key string) error {
	path, err := getLicenseFilePath()
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(key), 0600)
}

// loadLicense liest den Lizenzschlüssel aus der persistenten Lizenzdatei.
// Gibt den gelesenen Schlüssel und true zurück, oder "" und false bei Fehler.
func loadLicense() (string, bool) {
	path, err := getLicenseFilePath()
	if err != nil {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// validateLicense prüft, ob der gespeicherte Schlüssel dem erwarteten Hash entspricht.
func validateLicense() bool {
	stored, ok := loadLicense()
	if !ok {
		return false
	}
	expected := generateLicenseHash()
	return stored == expected
}

// VerifyLicense prüft einen vom Benutzer eingegebenen Schlüssel.
// Bei Übereinstimmung wird er persistent gespeichert und es wird true zurückgegeben.
func VerifyLicense(key string) bool {
	expected := generateLicenseHash()
	if key != expected {
		return false
	}
	return saveLicense(key) == nil
}

// generateLicenseHash berechnet SHA-256(licenseSeed + licenseSecret) als Hex-String.
func generateLicenseHash() string {
	h := sha256.New()
	h.Write([]byte(licenseSeed + licenseSecret))
	return hex.EncodeToString(h.Sum(nil))
}
