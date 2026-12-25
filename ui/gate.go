package ui

import (
	"crypto/rand"
	"errors"
	"net/http"
	"sync"
	"unicode/utf8"

	"github.com/ShashankRaoCoding/tsuki/notes"
	"github.com/ShashankRaoCoding/tsuki/store"
	"github.com/ShashankRaoCoding/tsuki/vault"
)

const cookie = "tsuki"

// gate holds the data key while tsuki is unlocked, and the token of every
// browser that unlocked it. Both are only in memory: stopping tsuki locks it.
type gate struct {
	mu     sync.Mutex
	data   *vault.Key
	tokens map[string]bool
	trying sync.Mutex // one password at a time, so guessing stays slow
}

// key returns the data key if the request carries a valid token, else nil.
func (g *gate) key(r *http.Request) *vault.Key {
	c, err := r.Cookie(cookie)
	if err != nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.tokens[c.Value] {
		return nil
	}
	return g.data
}

// let gives a browser a token.
func (g *gate) let(w http.ResponseWriter, key *vault.Key) {
	token := rand.Text()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.tokens == nil {
		g.tokens = map[string]bool{}
	}
	g.data = key
	g.tokens[token] = true
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// shut forgets the key and every token.
func (g *gate) shut() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.data, g.tokens = nil, nil
}

const minPassword = 8

type unlockView struct {
	Title, Nav string
	First      bool // no password has been set yet
	Problem    string
}

func (u *UI) unlockPage(w http.ResponseWriter, r *http.Request) error {
	if u.gate.key(r) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return nil
	}
	return u.askPassword(w, http.StatusOK, "")
}

func (u *UI) askPassword(w http.ResponseWriter, status int, problem string) error {
	_, err := u.store.Lock()
	first := errors.Is(err, store.ErrNotFound)
	if err != nil && !first {
		return err
	}
	return u.show(w, status, "unlock", unlockView{Title: "Unlock", First: first, Problem: problem})
}

// unlock checks the password, or sets it the first time.
func (u *UI) unlock(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		return err
	}
	password := r.PostForm.Get("password")

	u.gate.trying.Lock()
	defer u.gate.trying.Unlock()
	lock, err := u.store.Lock()
	var key *vault.Key
	switch {
	case errors.Is(err, store.ErrNotFound):
		if utf8.RuneCountInString(password) < minPassword {
			return u.askPassword(w, http.StatusBadRequest, "Use at least 8 characters.")
		}
		if password != r.PostForm.Get("again") {
			return u.askPassword(w, http.StatusBadRequest, "The two passwords are different.")
		}
		if lock, key, err = vault.Create(password, vault.Rounds); err == nil {
			err = u.store.SetLock(lock)
		}
	case err == nil:
		key, err = lock.Open(password)
		if errors.Is(err, vault.ErrPassword) {
			return u.askPassword(w, http.StatusUnauthorized, "That password is not right.")
		}
	}
	if err != nil {
		return err
	}
	if err := (notes.Notes{Store: u.store, Key: key}).Purge(); err != nil {
		return err
	}
	u.gate.let(w, key)
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return nil
}

func (u *UI) lock(w http.ResponseWriter, r *http.Request) error {
	if u.gate.key(r) != nil {
		u.gate.shut()
	}
	http.Redirect(w, r, "/unlock", http.StatusSeeOther)
	return nil
}
