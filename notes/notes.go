// Package notes is everything tsuki does with notes, with no HTTP in it.
package notes

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ShashankRaoCoding/tsuki/store"
	"github.com/ShashankRaoCoding/tsuki/vault"
)

// Text is the part of a note you write. It is encrypted as a whole.
type Text struct {
	Title string `json:"title"`
	Tag   string `json:"tag"`
	Body  string `json:"body"` // Markdown
}

// Note is an unlocked note.
type Note struct {
	Text
	ID      int64
	Pinned  bool
	Updated time.Time
}

// Name is the title, or a stand-in for one.
func (n Note) Name() string {
	if t := strings.TrimSpace(n.Title); t != "" {
		return t
	}
	return "Untitled"
}

// Notes reads and writes notes with an unlocked key.
type Notes struct {
	Store *store.Store
	Key   *vault.Key
}

// undoFor is how long a deleted note can still be brought back.
const undoFor = 24 * time.Hour

// All returns every note: pinned first, then the most recently edited.
func (b Notes) All() ([]Note, error) {
	rows, err := b.Store.Notes()
	if err != nil {
		return nil, err
	}
	out := make([]Note, 0, len(rows))
	for _, r := range rows {
		n, err := b.open(r)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// Get returns one note.
func (b Notes) Get(id int64) (Note, error) {
	r, err := b.Store.Note(id)
	if err != nil {
		return Note{}, err
	}
	return b.open(r)
}

// New returns the id of an empty note to write in. An empty note left from
// before is used again, so pressing New note twice doesn't leave blanks.
func (b Notes) New() (int64, error) {
	all, err := b.All()
	if err != nil {
		return 0, err
	}
	for _, n := range all {
		if n.Text == (Text{}) && !n.Pinned {
			return n.ID, nil
		}
	}
	sealed, err := b.seal(Text{})
	if err != nil {
		return 0, err
	}
	return b.Store.AddNote(sealed, time.Now().Unix())
}

// Save replaces what a note says.
func (b Notes) Save(id int64, t Text) error {
	t.Title, t.Tag = strings.TrimSpace(t.Title), strings.TrimSpace(t.Tag)
	t.Body = strings.ReplaceAll(t.Body, "\r\n", "\n") // forms send \r\n
	sealed, err := b.seal(t)
	if err != nil {
		return err
	}
	return b.Store.SaveNote(id, sealed, time.Now().Unix())
}

// Delete hides a note. Restore brings it back.
func (b Notes) Delete(id int64) error  { return b.Store.DeleteNote(id, time.Now().Unix()) }
func (b Notes) Restore(id int64) error { return b.Store.RestoreNote(id) }

// Purge removes notes deleted too long ago to undo.
func (b Notes) Purge() error { return b.Store.PurgeNotes(time.Now().Add(-undoFor).Unix()) }

func (b Notes) open(r store.Note) (Note, error) {
	n := Note{ID: r.ID, Pinned: r.Pinned, Updated: time.Unix(r.UpdatedAt, 0)}
	plain, err := b.Key.Open("note", r.Sealed)
	if err != nil {
		return n, err
	}
	return n, json.Unmarshal(plain, &n.Text)
}

func (b Notes) seal(t Text) ([]byte, error) {
	plain, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	return b.Key.Seal("note", plain), nil
}

// ---------- searching ----------

// Tags lists the tags in use, in alphabetical order.
func Tags(all []Note) []string {
	var tags []string
	for _, n := range all {
		if n.Tag != "" && !slices.Contains(tags, n.Tag) {
			tags = append(tags, n.Tag)
		}
	}
	slices.SortFunc(tags, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return tags
}

// Find keeps the notes with the tag (any, if empty) that contain every word
// of query in their title, tag or body.
func Find(all []Note, query, tag string) []Note {
	words := strings.Fields(strings.ToLower(query))
	var out []Note
	for _, n := range all {
		if tag != "" && n.Tag != tag {
			continue
		}
		text := strings.ToLower(n.Title + "\n" + n.Tag + "\n" + n.Body)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			out = append(out, n)
		}
	}
	return out
}

// ---------- plain text ----------

var (
	image  = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	link   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	prefix = regexp.MustCompile("(?m)^\\s*(#{1,6}\\s+|>\\s?|[-*+]\\s+\\[[ xX]\\]\\s+|[-*+]\\s+|\\d+[.)]\\s+|```.*$|-{3,}\\s*$)")
	marks  = regexp.MustCompile("\\*+|~~|`")
	word   = regexp.MustCompile(`[\p{L}\p{N}]+(?:['’\-][\p{L}\p{N}]+)*`)
)

func plain(md string) string {
	md = link.ReplaceAllString(image.ReplaceAllString(md, ""), "$1")
	return marks.ReplaceAllString(prefix.ReplaceAllString(md, ""), "")
}

// Words counts the words in the body, leaving out Markdown marks.
func (n Note) Words() int { return len(word.FindAllString(plain(n.Body), -1)) }

// Excerpt is the start of the body as plain text on one line.
func (n Note) Excerpt() string {
	const most = 140
	text := []rune(strings.Join(strings.Fields(plain(n.Body)), " "))
	if len(text) <= most {
		return string(text)
	}
	cut := string(text[:most])
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	}
	return cut + "…"
}

// ---------- pictures ----------

// MaxImage is the largest picture tsuki keeps.
const MaxImage = 25 << 20

// ErrImage is a file tsuki won't keep as a picture. SVG is left out because
// it can carry script.
var ErrImage = errors.New("tsuki keeps PNG, JPEG, GIF, WebP and BMP images up to 25 MB")

var imageTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp"}

// AddImage stores a picture and returns its id. mime must be worked out from
// data, not taken from the uploader's word.
func (b Notes) AddImage(mime string, data []byte) (int64, error) {
	if len(data) > MaxImage || !slices.Contains(imageTypes, mime) {
		return 0, ErrImage
	}
	return b.Store.AddImage(mime, b.Key.Seal("image", data), time.Now().Unix())
}

// Image returns a stored picture.
func (b Notes) Image(id int64) (mime string, data []byte, err error) {
	mime, sealed, err := b.Store.Image(id)
	if err != nil {
		return "", nil, err
	}
	data, err = b.Key.Open("image", sealed)
	return mime, data, err
}
