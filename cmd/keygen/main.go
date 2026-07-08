package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
)

const licenseSecret = "AurisDocs-Core-2026-SecureSalt!@#"

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: keygen <company-name>")
		fmt.Println("Example: keygen \"AurisDocs GmbH\"")
		os.Exit(1)
	}
	company := os.Args[1]
	h := sha256.New()
	h.Write([]byte(company + licenseSecret))
	key := hex.EncodeToString(h.Sum(nil))
	fmt.Println(key)
}
