// Package store holds the schema and every query tsuki runs. It stores
// sealed bytes and never sees what is in them.
package store

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/ShashankRaoCoding/kumo"
	"github.com/ShashankRaoCoding/tsuki/vault"
)

//go:embed schema.sql
var schema string

// ErrNotFound is a row that is not there.
var ErrNotFound = errors.New("not found")

// Store is the open database.
type Store struct{ db *kumo.Database }

// Open opens (or creates) the database file and applies the schema.
func Open(path string) (*Store, error) {
	// Create the file first, so only you can read it.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	// kumo puts the path in a URI, where these characters mean something.
	esc := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23")
	db, err := kumo.Open(esc.Replace(filepath.ToSlash(path)))
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Lock returns the vault's lock, or ErrNotFound before a password is set.
func (s *Store) Lock() (l vault.Lock, err error) {
	err = s.one(`SELECT salt, rounds, wrapped FROM vault`, nil, &l.Salt, &l.Rounds, &l.Wrapped)
	return l, err
}

// SetLock stores the lock. It fails if there already is one, since replacing
// it would make everything stored unreadable.
func (s *Store) SetLock(l vault.Lock) error {
	_, err := s.db.Exec(`INSERT INTO vault (id, salt, rounds, wrapped) VALUES (1, ?, ?, ?)`, l.Salt, l.Rounds, l.Wrapped)
	return err
}

// one reads a single row into dest.
func (s *Store) one(query string, args []any, dest ...any) error {
	rows := s.db.Query(query, args...)
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return ErrNotFound
	}
	return rows.Scan(dest...)
}

// change runs a statement that must touch a row.
func (s *Store) change(query string, args ...any) error {
	res, err := s.db.Exec(query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		err = ErrNotFound
	}
	return err
}
