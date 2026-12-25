package notes

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ShashankRaoCoding/tsuki/store"
	"github.com/ShashankRaoCoding/tsuki/vault"
)

func book(t *testing.T) (Notes, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "odd #name?.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	_, key, err := vault.Create("password", 1000)
	if err != nil {
		t.Fatal(err)
	}
	return Notes{st, key}, path
}

func add(t *testing.T, b Notes, text Text) int64 {
	t.Helper()
	id, err := b.New()
	if err == nil {
		err = b.Save(id, text)
	}
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestNotes(t *testing.T) {
	b, path := book(t)
	a := add(t, b, Text{"Regulatory networks", "Course", "Feed-forward **loops**"})
	c := add(t, b, Text{"Lighthouse", "Games", "The lamp is lit"})
	if a == c {
		t.Fatal("a written note was used again as a blank one")
	}
	if x, _ := b.New(); x == a || x == c {
		t.Fatal("New returned a written note")
	} else if y, _ := b.New(); x != y {
		t.Error("New made a second blank note")
	} else if err := b.Delete(x); err != nil {
		t.Fatal(err)
	}

	if err := b.Store.PinNote(a, true); err != nil {
		t.Fatal(err)
	}
	all, err := b.All()
	if err != nil || len(all) != 2 || all[0].ID != a {
		t.Fatalf("pinned note is not first: %+v, %v", all, err)
	}
	if tags := Tags(all); len(tags) != 2 || tags[0] != "Course" {
		t.Errorf("tags = %v", tags)
	}
	for _, f := range []struct {
		query, tag string
		want       int
	}{{"", "", 2}, {"loops feed", "", 1}, {"LAMP", "", 1}, {"lamp", "Course", 0}, {"", "Games", 1}, {"loops lamp", "", 0}} {
		if got := len(Find(all, f.query, f.tag)); got != f.want {
			t.Errorf("Find(%q, %q) = %d notes, want %d", f.query, f.tag, got, f.want)
		}
	}

	// Deleting hides a note, saving can't bring it back, undo can.
	if err := b.Delete(a); err != nil {
		t.Fatal(err)
	}
	if err := b.Save(a, Text{Title: "late save"}); err != store.ErrNotFound {
		t.Errorf("saving a deleted note: %v", err)
	}
	if err := b.Purge(); err != nil { // too soon to remove it
		t.Fatal(err)
	}
	if err := b.Restore(a); err != nil {
		t.Fatal(err)
	}
	if n, err := b.Get(a); err != nil || n.Title != "Regulatory networks" || !n.Pinned {
		t.Errorf("restored %+v, %v", n, err)
	}

	// Nothing readable reaches the disk.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Regulatory", "Course", "loops"} {
		if bytes.Contains(raw, []byte(s)) {
			t.Errorf("%q is in the file in plain text", s)
		}
	}
}

func TestPlainText(t *testing.T) {
	n := Note{Text: Text{Body: "## To check\n\n- [ ] Redraw *the* case\n- [x] It's done\n\n![a b](/images/1) [slides](http://x.y/z)\n\n---\n"}}
	if got, want := n.Excerpt(), "To check Redraw the case It's done slides"; got != want {
		t.Errorf("excerpt %q, want %q", got, want)
	}
	if n.Words() != 8 {
		t.Errorf("words = %d", n.Words())
	}
}

func TestImages(t *testing.T) {
	b, _ := book(t)
	id, err := b.AddImage("image/png", []byte("pixels"))
	if err != nil {
		t.Fatal(err)
	}
	if mime, data, err := b.Image(id); err != nil || mime != "image/png" || string(data) != "pixels" {
		t.Errorf("%s %q %v", mime, data, err)
	}
	if _, err := b.AddImage("image/svg+xml", nil); err != ErrImage {
		t.Errorf("svg: %v", err)
	}
}
