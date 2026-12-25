# tsuki

A local web app for your own data. Notes work so far; contacts, emails and finance are next.

```
go run .
```

Tsuki opens in your browser at http://127.0.0.1:8407. The first time, it asks you to set a password. That password encrypts your notes and pictures, and **it can't be reset**.

| Flag | What it does |
|---|---|
| `-db path` | Database file. Default: `$TSUKI_DB`, else `tsuki/tsuki.db` in your user config folder |
| `-addr host:port` | Listen address. Default: `127.0.0.1:8407` |
| `-open=false` | Don't open a browser |

## Where things are

| Path | What it holds |
|---|---|
| `main.go` | Flags and start-up |
| `vault/` | Encryption: the password unlocks a random key, which encrypts everything else |
| `store/` | The SQLite schema and every query. It only sees encrypted text |
| `notes/` | What tsuki does with notes, with no HTTP in it |
| `ui/` | Pages, styles and handlers |
| `ui/editor/` | Source of the notes editor (CodeMirror 6). `npm install && npm run build` writes `ui/static/editor.js`, which is committed, so building tsuki needs only Go |
| `design/` | Mockups |

A new kind of data gets the same three parts: queries in `store/`, a package of its own, and handlers in `ui/`.

Run the tests with `go test ./...`.
