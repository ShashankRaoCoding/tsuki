package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ShashankRaoCoding/tsuki/notes"
	"github.com/ShashankRaoCoding/tsuki/store"
)

type overviewView struct {
	Title, Nav string
	Today      string
	Latest     *notes.Note
	Recent     []notes.Note
}

func (u *UI) overview(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	all, err := b.All()
	if err != nil {
		return err
	}
	v := overviewView{Title: "Overview", Nav: "overview", Today: time.Now().Format("Monday 2 January")}
	// "Continue writing" is the note edited last, pinned or not.
	latest := -1
	for i, n := range all {
		if latest < 0 || n.Updated.After(all[latest].Updated) {
			latest = i
		}
	}
	for i := range all {
		if i == latest {
			v.Latest = &all[i]
		} else if len(v.Recent) < 3 {
			v.Recent = append(v.Recent, all[i])
		}
	}
	return u.show(w, http.StatusOK, "overview", v)
}

// listView is the tags and notes beside the editor.
type listView struct {
	Query, Tag string
	Selected   int64
	Tags       []string
	Notes      []notes.Note
	Any        bool // there are notes, whether or not they match
}

// Link is the address of a note, or with id 0 of the list, that keeps the search.
func (l listView) Link(id int64, tag string) string {
	path := "/notes"
	if id != 0 {
		path = fmt.Sprintf("/notes/%d", id)
	}
	q := url.Values{}
	if l.Query != "" {
		q.Set("q", l.Query)
	}
	if tag != "" {
		q.Set("tag", tag)
	}
	if len(q) == 0 {
		return path
	}
	return path + "?" + q.Encode()
}

type notesView struct {
	Title, Nav string
	List       listView
	Note       *notes.Note
	Deleted    *notes.Note // just deleted, so it can be undone
}

func list(r *http.Request, b notes.Notes, selected int64) (listView, error) {
	all, err := b.All()
	if err != nil {
		return listView{}, err
	}
	l := listView{Query: r.FormValue("q"), Tag: r.FormValue("tag"), Selected: selected, Tags: notes.Tags(all), Any: len(all) > 0}
	found := false
	for _, t := range l.Tags {
		found = found || t == l.Tag
	}
	if !found { // the last note with this tag has changed
		l.Tag = ""
	}
	l.Notes = notes.Find(all, l.Query, l.Tag)
	return l, nil
}

// firstNote opens the first note in the list, or an empty page.
func (u *UI) firstNote(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	l, err := list(r, b, 0)
	if err != nil {
		return err
	}
	if len(l.Notes) > 0 && r.FormValue("deleted") == "" {
		http.Redirect(w, r, l.Link(l.Notes[0].ID, l.Tag), http.StatusSeeOther)
		return nil
	}
	return u.showNotes(w, r, b, l, nil)
}

func (u *UI) note(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	l, err := list(r, b, id)
	if err != nil {
		return err
	}
	all, err := b.All() // Get would also find deleted notes
	if err != nil {
		return err
	}
	for i := range all {
		if all[i].ID == id {
			return u.showNotes(w, r, b, l, &all[i])
		}
	}
	return store.ErrNotFound
}

func (u *UI) showNotes(w http.ResponseWriter, r *http.Request, b notes.Notes, l listView, n *notes.Note) error {
	v := notesView{Title: "Notes", Nav: "notes", List: l, Note: n}
	if n != nil {
		v.Title = n.Name()
	}
	var gone int64
	if _, err := fmt.Sscan(r.FormValue("deleted"), &gone); err == nil {
		if d, err := b.Get(gone); err == nil {
			v.Deleted = &d
		}
	}
	return u.show(w, http.StatusOK, "notes", v)
}

// noteList answers a search as you type.
func (u *UI) noteList(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	var selected int64
	_, _ = fmt.Sscan(r.FormValue("selected"), &selected)
	l, err := list(r, b, selected)
	if err != nil {
		return err
	}
	return u.show(w, http.StatusOK, "list", l)
}

func (u *UI) newNote(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	id, err := b.New()
	if err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprintf("/notes/%d", id), http.StatusSeeOther)
	return nil
}

// saveNote is called by the page as you type.
func (u *UI) saveNote(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	if err := r.ParseForm(); err != nil {
		return err
	}
	if !r.PostForm.Has("body") { // half a request must not blank a note
		http.Error(w, "no note in the request", http.StatusBadRequest)
		return nil
	}
	f := r.PostForm
	if err := b.Save(id, notes.Text{Title: f.Get("title"), Tag: f.Get("tag"), Body: f.Get("body")}); err != nil {
		return err
	}
	n, err := b.Get(id)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(map[string]any{"when": strings.ToLower(when(n.Updated)), "words": n.Words()})
}

func (u *UI) pinNote(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := b.Store.PinNote(id, r.PostFormValue("pin") == "1"); err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprintf("/notes/%d", id), http.StatusSeeOther)
	return nil
}

// deleteNote hides a note and opens the next one, with a way to undo.
func (u *UI) deleteNote(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := b.Delete(id); err != nil {
		return err
	}
	all, err := b.All()
	if err != nil {
		return err
	}
	next := "/notes"
	if len(all) > 0 {
		next = fmt.Sprintf("/notes/%d", all[0].ID)
	}
	http.Redirect(w, r, fmt.Sprintf("%s?deleted=%d", next, id), http.StatusSeeOther)
	return nil
}

func (u *UI) restoreNote(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := b.Restore(id); err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprintf("/notes/%d", id), http.StatusSeeOther)
	return nil
}

func (u *UI) image(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	mime, data, err := b.Image(id)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", mime)
	_, _ = w.Write(data)
	return nil
}

// addImage keeps a picture sent as the request body and answers with its address.
func (u *UI) addImage(w http.ResponseWriter, r *http.Request, b notes.Notes) error {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, notes.MaxImage))
	if err != nil {
		return err
	}
	id, err := b.AddImage(http.DetectContentType(data), data)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(map[string]string{"url": fmt.Sprintf("/images/%d", id)})
}
