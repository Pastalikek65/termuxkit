# termuxkit

Shared plumbing for the Termux tools in this family, so a fix lands once instead
of in five pull requests and one missed.

What each package replaces is a real defect that was measured in a sibling repo:

| Package | The bug it removes | Seen in |
|---|---|---|
| `db` | Opening a "read-only viewer" created the file and rewrote its journal mode; `0600` applied before the file existed so it never took; `-wal`/`-shm` left unprotected; no `busy_timeout` | sqlite-tui, passman, habit, txs |
| `paths` | `os.UserHomeDir()` error swallowed and the state file dropped into `/tmp`; persistent vaults stored under `~/.cache` where cleaners look | passman, dotman, txs |
| `httpx` | `Authorization` re-attached to every pagination hop, so a `Link:` header pointing at another host exfiltrated the token | txs (fixed there after gh-starview already had the guard) |
| `version` | Hand-edited `var version = "0.1.0"` shipped in releases tagged v1.0.0, and one tool put that stale string in its User-Agent | all seven |
| `list` | `if i > 20 { break }` with a cursor that could reach 199 — selection travelled off screen; no `WindowSizeMsg`; byte slicing split UTF-8 runes | txs, logcat-viewer, habit, passman, dotman, sqlite-tui, gh-starview |

## Usage

```go
import "github.com/Pastalikek65/termuxkit/db"

handle, err := db.Open(path, db.Options{ReadOnly: true})   // never creates, never writes
if mode, err := db.JournalMode(handle); err == nil { ... } // reads the pragma, does not set it
```

```go
import "github.com/Pastalikek65/termuxkit/httpx"

base, err := httpx.Base(os.Getenv("GITHUB_API_BASE"))
next := httpx.NextLink(resp.Header.Get("Link"), base) // "" unless same scheme+host
resp, err := httpx.Do(client, req, token)             // token only when https/loopback
```

```go
import "github.com/Pastalikek65/termuxkit/list"

m := list.New(len(rows))
m.SetSize(msg.Width, msg.Height-headerFooter)          // handle tea.WindowSizeMsg
if m.HandleMsg(msg) { return m, nil }                  // j/k, arrows, pgup/pgdn, home/end
view := m.View(func(i int) string { return rows[i].Text })
```

`list.Model.View` calls `render` only for rows inside the window, and the cursor
is always inside that window — the invariant every tool here broke at least once.

## Rules this package keeps

- No silent fallbacks. A path that cannot be resolved returns an error; it does
  not become `/tmp`.
- No created files behind the caller's back. `ReadOnly` is enforced by the SQLite
  VFS (`SQLITE_READONLY`), not by a session flag, and there is a test that proves
  it by attempting five writes.
- No control characters or separators accepted as filenames.
- Version numbers come from the build, not from a string someone forgot to edit.

## Status

Nothing consumes it yet. `MIGRATION.md` lists the exact call sites to change in
each repo, one small commit per repo, each with its own test run.

```
go vet ./...      # clean
go test ./...     # 5 packages ok
go tool cover     # see MIGRATION.md for the current number
```
