package aeszip

import (
	"bytes"
	"io"
	"testing"
)

func writeZip(t *testing.T, password string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := NewWriter(&buf)
	e, err := w.Encrypt("secret.txt", password, AES256Encryption)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Write([]byte("the pairing secret is 12345")); err != nil {
		t.Fatal(err)
	}
	// a plain, unprotected entry in the same archive
	p, err := w.Create("plain.txt")
	if err != nil {
		t.Fatal(err)
	}
	p.Write([]byte("plain"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRoundTripRightPassword(t *testing.T) {
	data := writeZip(t, "Correct-Horse9!")
	r, err := NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.File {
		if f.Name != "secret.txt" {
			continue
		}
		if !f.IsEncrypted() {
			t.Fatal("entry is not marked encrypted")
		}
		f.SetPassword("Correct-Horse9!")
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		if err != nil || string(b) != "the pairing secret is 12345" {
			t.Fatalf("got %q err %v", b, err)
		}
		rc.Close()
		return
	}
	t.Fatal("entry not found")
}

func TestWrongOrMissingPasswordFails(t *testing.T) {
	data := writeZip(t, "Correct-Horse9!")
	r, _ := NewReader(bytes.NewReader(data), int64(len(data)))
	for _, pw := range []string{"", "wrong-Password1!"} {
		for _, f := range r.File {
			if f.Name != "secret.txt" {
				continue
			}
			f.SetPassword(pw)
			rc, err := f.Open()
			if err == nil {
				_, err = io.ReadAll(rc)
				rc.Close()
			}
			if err == nil {
				t.Fatalf("password %q must not open the entry", pw)
			}
		}
	}
}

func TestTamperedDataFailsTheCheck(t *testing.T) {
	data := writeZip(t, "Correct-Horse9!")
	i := bytes.Index(data, []byte("secret.txt"))
	// flip one byte somewhere inside the encrypted data (after the first local header)
	bad := append([]byte(nil), data...)
	bad[i+len("secret.txt")+60] ^= 0x55
	r, err := NewReader(bytes.NewReader(bad), int64(len(bad)))
	if err != nil {
		return // a broken directory is also a failure, which is fine
	}
	for _, f := range r.File {
		if f.Name != "secret.txt" {
			continue
		}
		f.SetPassword("Correct-Horse9!")
		rc, err := f.Open()
		if err == nil {
			_, err = io.ReadAll(rc)
			rc.Close()
		}
		if err == nil {
			t.Fatal("a changed byte must be noticed")
		}
	}
}

func TestPlainEntryNeedsNoPassword(t *testing.T) {
	data := writeZip(t, "Correct-Horse9!")
	r, _ := NewReader(bytes.NewReader(data), int64(len(data)))
	for _, f := range r.File {
		if f.Name == "plain.txt" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			if string(b) != "plain" {
				t.Fatalf("got %q", b)
			}
		}
	}
}

// An entry that is flagged as encrypted but carries no AES data and has no password set
// (what a hostile backup could contain) must give an error, never a panic.
func TestEncryptedFlagWithoutPasswordIsAnErrorNotAPanic(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	p, err := w.Create("plain.txt")
	if err != nil {
		t.Fatal(err)
	}
	p.Write([]byte("plain"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	// set the "encrypted" bit (bit 0 of the general purpose flags) in the local header (flags at +6)
	// and in the central directory (flags at +8)
	if i := bytes.Index(data, []byte("PK\x03\x04")); i >= 0 {
		data[i+6] |= 1
	} else {
		t.Fatal("no local header")
	}
	if i := bytes.Index(data, []byte("PK\x01\x02")); i >= 0 {
		data[i+8] |= 1
	} else {
		t.Fatal("no central directory entry")
	}
	r, err := NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return // refusing the archive is also fine
	}
	for _, f := range r.File {
		if _, err := f.Open(); err == nil {
			t.Fatal("an entry flagged encrypted without a password must not open")
		}
	}
}
