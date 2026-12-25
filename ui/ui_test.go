package ui

import (
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ShashankRaoCoding/kumo"
	"github.com/ShashankRaoCoding/tsuki/store"
)

// browser is a client that keeps cookies and follows redirects.
type browser struct {
	*testing.T
	*http.Client
	url string
}

func start(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	u, err := New(st, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	s := &kumo.Server{Mux: http.NewServeMux()}
	u.Routes(s)
	srv := httptest.NewServer(kumo.Guard(s.Mux))
	t.Cleanup(srv.Close)
	return srv
}

func open(t *testing.T, srv *httptest.Server) browser {
	jar, _ := cookiejar.New(nil)
	return browser{t, &http.Client{Jar: jar}, srv.URL}
}

func (b browser) read(res *http.Response, err error) (int, string, string) {
	b.Helper()
	if err != nil {
		b.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Request.URL.RequestURI(), string(body)
}

func (b browser) post(path string, form url.Values) (int, string, string) {
	b.Helper()
	return b.read(b.PostForm(b.url+path, form))
}

func (b browser) get(path string) (int, string, string) {
	b.Helper()
	return b.read(b.Get(b.url + path))
}

func TestLockedUntilPassword(t *testing.T) {
	srv := start(t)
	b := open(t, srv)
	for _, p := range []string{"/", "/notes", "/notes/1", "/notes/list", "/images/1"} {
		if _, at, page := b.get(p); at != "/unlock" || !strings.Contains(page, "Set a password") {
			t.Errorf("GET %s while locked went to %s", p, at)
		}
	}
	for _, p := range []string{"/notes", "/notes/1", "/notes/1/delete", "/images"} {
		if code, _, _ := b.post(p, nil); code != http.StatusUnauthorized {
			t.Errorf("POST %s while locked = %d", p, code)
		}
	}

	if code, _, _ := b.post("/unlock", url.Values{"password": {"short"}, "again": {"short"}}); code != http.StatusBadRequest {
		t.Errorf("short password = %d", code)
	}
	if code, _, _ := b.post("/unlock", url.Values{"password": {"long enough"}, "again": {"different"}}); code != http.StatusBadRequest {
		t.Errorf("mismatched passwords = %d", code)
	}
	if code, at, _ := b.post("/unlock", url.Values{"password": {"long enough"}, "again": {"long enough"}}); code != 200 || at != "/" {
		t.Fatalf("setting a password = %d at %s", code, at)
	}

	// Another browser still has to give the password.
	c := open(t, srv)
	if _, at, _ := c.get("/"); at != "/unlock" {
		t.Error("a second browser got in without a password")
	}
	if code, _, _ := c.post("/unlock", url.Values{"password": {"wrong password"}, "again": {"wrong password"}}); code != http.StatusUnauthorized {
		t.Errorf("wrong password = %d", code)
	}
	// And can't lock out the first one.
	c.post("/lock", nil)
	if _, at, _ := b.get("/"); at != "/" {
		t.Error("a stranger locked tsuki")
	}
	b.post("/lock", nil)
	if _, at, _ := b.get("/"); at != "/unlock" {
		t.Error("still open after Lock")
	}
}

func TestWriteDeleteUndo(t *testing.T) {
	b := open(t, start(t))
	b.post("/unlock", url.Values{"password": {"long enough"}, "again": {"long enough"}})
	_, at, _ := b.post("/notes", nil)
	if code, _, body := b.post(at, url.Values{"title": {"<b>Plan</b>"}, "tag": {"Lab & co"}, "body": {"\n\none two"}}); code != 200 || !strings.Contains(body, `"words":2`) {
		t.Fatalf("save = %d %s", code, body)
	}
	if code, _, _ := b.post(at, url.Values{"title": {"no body"}}); code != http.StatusBadRequest {
		t.Errorf("save with no body = %d", code)
	}
	_, _, page := b.get(at + "?tag=" + url.QueryEscape("Lab & co"))
	if strings.Contains(page, "<b>Plan") || !strings.Contains(page, "&lt;b&gt;Plan") {
		t.Error("the title is not escaped")
	}
	if !strings.Contains(page, "\n\n\none two</textarea>") { // HTML drops the first newline
		t.Error("blank lines at the start of a note are lost")
	}
	if _, _, list := b.get("/notes/list?q=nothing"); !strings.Contains(list, "No notes match") {
		t.Error("a search with no match says nothing")
	}

	_, to, page := b.post(at+"/delete", nil)
	if to != "/notes?deleted=1" || !strings.Contains(page, "Undo") {
		t.Fatalf("after deleting the only note: %s", to)
	}
	if code, _, _ := b.get(at); code != http.StatusNotFound {
		t.Errorf("deleted note = %d", code)
	}
	if code, back, _ := b.post(at+"/restore", nil); code != 200 || back != at {
		t.Errorf("undo = %d at %s", code, back)
	}
}

func TestWhen(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	for in, want := range map[time.Time]string{
		now.Add(-time.Hour):      "Today 08:00",
		now.Add(-10 * time.Hour): "Yesterday",
		now.AddDate(0, 0, -5):    "27 Dec 2026",
		now.AddDate(0, 0, 40):    "10 Feb",
	} {
		if got := whenFrom(now, in); got != want {
			t.Errorf("%v = %q, want %q", in, got, want)
		}
	}
}
