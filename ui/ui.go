// Package ui is tsuki in the browser. Handlers read the request, call one
// function and write the answer; what tsuki does with a note is in notes/.
package ui

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/ShashankRaoCoding/kumo"
	"github.com/ShashankRaoCoding/tsuki/notes"
	"github.com/ShashankRaoCoding/tsuki/store"
)

//go:embed templates static
var files embed.FS

// UI serves the pages.
type UI struct {
	store *store.Store
	log   *log.Logger
	pages *template.Template
	gate  gate
}

// New prepares the pages.
func New(st *store.Store, l *log.Logger) (*UI, error) {
	t, err := template.New("").Funcs(template.FuncMap{"when": when}).ParseFS(files, "templates/*.html")
	return &UI{store: st, log: l, pages: t}, err
}

// Routes registers every page.
func (u *UI) Routes(s *kumo.Server) {
	s.Mux.Handle("GET /static/", http.FileServerFS(files))
	s.Handle("GET /unlock", u.safe(u.unlockPage))
	s.Handle("POST /unlock", u.safe(u.unlock))
	s.Handle("POST /lock", u.safe(u.lock))

	// Everything else needs tsuki to be unlocked.
	s.Handle("GET /{$}", u.open(u.overview))
	s.Handle("GET /notes", u.open(u.firstNote))
	s.Handle("GET /notes/list", u.open(u.noteList))
	s.Handle("GET /notes/{id}", u.open(u.note))
	s.Handle("POST /notes", u.open(u.newNote))
	s.Handle("POST /notes/{id}", u.open(u.saveNote))
	s.Handle("POST /notes/{id}/pin", u.open(u.pinNote))
	s.Handle("POST /notes/{id}/delete", u.open(u.deleteNote))
	s.Handle("POST /notes/{id}/restore", u.open(u.restoreNote))
	s.Handle("GET /images/{id}", u.open(u.image))
	s.Handle("POST /images", u.open(u.addImage))
}

// handler is a handler that can fail, before it has written anything.
type handler func(w http.ResponseWriter, r *http.Request) error

// openHandler also gets the unlocked notes.
type openHandler func(w http.ResponseWriter, r *http.Request, b notes.Notes) error

// policy lets pages load only what tsuki itself serves. The editor writes its
// own <style>, hence unsafe-inline for styles.
const policy = "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'"

func (u *UI) safe(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		// Keep unlocked pages out of the browser's cache on disk.
		w.Header().Set("Cache-Control", "no-store")
		if err := h(w, r); err != nil {
			u.fail(w, err)
		}
	}
}

// open is safe for pages that need tsuki unlocked.
func (u *UI) open(h openHandler) http.HandlerFunc {
	return u.safe(func(w http.ResponseWriter, r *http.Request) error {
		key := u.gate.key(r)
		if key != nil {
			return h(w, r, notes.Notes{Store: u.store, Key: key})
		}
		if r.Method == http.MethodGet && r.Header.Get("HX-Request") == "" {
			http.Redirect(w, r, "/unlock", http.StatusSeeOther)
			return nil
		}
		w.Header().Set("HX-Redirect", "/unlock")
		http.Error(w, "tsuki is locked", http.StatusUnauthorized)
		return nil
	})
}

func (u *UI) fail(w http.ResponseWriter, err error) {
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, store.ErrNotFound):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.As(err, &tooBig):
		http.Error(w, "too large", http.StatusRequestEntityTooLarge)
	case errors.Is(err, notes.ErrImage):
		http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
	default:
		u.log.Printf("error: %v", err)
		http.Error(w, "something went wrong; tsuki's log says what", http.StatusInternalServerError)
	}
}

// show draws a template. It is drawn in full first, so a mistake in one gives
// an error rather than half a page.
func (u *UI) show(w http.ResponseWriter, status int, name string, data any) error {
	var page bytes.Buffer
	if err := u.pages.ExecuteTemplate(&page, name, data); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = page.WriteTo(w)
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}

// when is a time the way you would say it today.
func when(t time.Time) string { return whenFrom(time.Now(), t) }

func whenFrom(now, t time.Time) string {
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch {
	case day(t) == day(now):
		return "Today " + t.Format("15:04")
	case day(t) == day(now.AddDate(0, 0, -1)):
		return "Yesterday"
	case t.Year() == now.Year():
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}
