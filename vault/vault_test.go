package vault

import (
	"bytes"
	"errors"
	"testing"
)

func TestVault(t *testing.T) {
	lock, key, err := Create("correct horse", 1000)
	if err != nil {
		t.Fatal(err)
	}
	sealed := key.Seal("note", []byte("secret"))
	if bytes.Contains(sealed, []byte("secret")) {
		t.Fatal("sealed data holds the plain text")
	}
	if _, err := lock.Open("wrong"); !errors.Is(err, ErrPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	again, err := lock.Open("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := again.Open("note", sealed); err != nil || string(got) != "secret" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := again.Open("image", sealed); err == nil {
		t.Error("a note opened as an image")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := again.Open("note", sealed); err == nil {
		t.Error("changed data was accepted")
	}
}
