package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
)

const (
	licenseSeed   = "AurisDocs_Enterprise_Valid"
	licenseSecret = "AurisDocs-Core-2026-SecureSalt!@#"
)

func main() {
	h := sha256.New()
	h.Write([]byte(licenseSeed + licenseSecret))
	key := hex.EncodeToString(h.Sum(nil))

	if err := os.WriteFile("license.key", []byte(key), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Fehler beim Schreiben von license.key: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ license.key erfolgreich generiert.")
	fmt.Printf("   Hash: %s\n", key)
}
