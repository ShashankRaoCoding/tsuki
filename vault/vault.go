// Package vault encrypts what tsuki stores. Your password unlocks a random
// data key, and the data key encrypts everything else, so a later password
// change only has to re-wrap that one key.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

// Rounds makes each password guess slow (OWASP's figure for PBKDF2-SHA256).
const Rounds = 600_000

// ErrPassword is a password that does not open the vault.
var ErrPassword = errors.New("that password is not right")

// Lock is what is stored to check a password later. None of it is secret.
type Lock struct {
	Salt    []byte
	Rounds  int
	Wrapped []byte // the data key, encrypted with the password
}

// Key encrypts and decrypts data. It is only ever held in memory.
type Key struct{ gcm cipher.AEAD }

// Create makes a new data key and locks it with password.
func Create(password string, rounds int) (Lock, *Key, error) {
	l := Lock{Salt: random(16), Rounds: rounds}
	outer, err := l.fromPassword(password)
	if err != nil {
		return l, nil, err
	}
	data := random(32)
	l.Wrapped = outer.Seal("key", data)
	key, err := newKey(data)
	return l, key, err
}

// Open returns the data key, or ErrPassword.
func (l Lock) Open(password string) (*Key, error) {
	outer, err := l.fromPassword(password)
	if err != nil {
		return nil, err
	}
	data, err := outer.Open("key", l.Wrapped)
	if err != nil {
		return nil, ErrPassword
	}
	return newKey(data)
}

func (l Lock) fromPassword(password string) (*Key, error) {
	k, err := pbkdf2.Key(sha256.New, password, l.Salt, l.Rounds, 32)
	if err != nil {
		return nil, err
	}
	return newKey(k)
}

func newKey(k []byte) (*Key, error) {
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	return &Key{gcm}, err
}

// Seal encrypts plain. kind ("note", "image") must match when opening, so
// one kind of data can't be passed off as another.
func (k *Key) Seal(kind string, plain []byte) []byte {
	return k.gcm.Seal(nil, nil, plain, []byte(kind))
}

// Open decrypts what Seal made, and fails if it was changed.
func (k *Key) Open(kind string, sealed []byte) ([]byte, error) {
	return k.gcm.Open(nil, nil, sealed, []byte(kind))
}

func random(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never fails: crypto/rand stops the program instead
	return b
}
