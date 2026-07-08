package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

const licenseSecret = "AurisDocs-Core-2026-SecureSalt!@#"

// licenseSeed – fest codierter Seed, der mit dem Keygen übereinstimmen muss.
const licenseSeed = "AurisDocs_Enterprise_Valid"

const appDataFolder = "AurisDocs"
const licenseFile = "license.dat"

// getLicensePath liefert den vollständigen Pfad zur Lizenzdatei unter %APPDATA%.
func getLicensePath() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		// Fallback für Nicht-Windows-Systeme
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		appData = filepath.Join(home, ".config")
	}
	dir := filepath.Join(appData, appDataFolder)
	return filepath.Join(dir, licenseFile), nil
}

// saveLicense speichert den Lizenzschlüssel in %APPDATA%/AurisDocs/license.dat.
func saveLicense(key string) error {
	path, err := getLicensePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(key), 0600)
}

// loadLicense liest den Lizenzschlüssel aus %APPDATA%/AurisDocs/license.dat.
// Gibt den gelesenen Schlüssel und true zurück, oder "" und false bei Fehler.
func loadLicense() (string, bool) {
	path, err := getLicensePath()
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
