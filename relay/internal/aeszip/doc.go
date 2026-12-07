// Package aeszip is a small copy of github.com/yeka/zip (a fork of github.com/alexmullins/zip, itself based on
// the Go standard library's archive/zip) that adds WinZip-compatible AES-256 password protection to zip files.
//
// Changes made here: the package name, and the key derivation uses the standard library's crypto/pbkdf2
// (Go 1.24 or newer) instead of golang.org/x/crypto, so nothing has to be downloaded to build. Licences:
// LICENSE-MIT-yeka-alexmullins (the AES additions) and LICENSE-BSD-go (the parts from archive/zip).
// This is the one place where this project uses code that is not from its own authors or the standard library.
package aeszip
