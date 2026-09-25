# Migration — repo repo, tek commit, kendi doğrulamasıyla

Satır numaraları 2026-09-25 çalışma ağacından alındı; bir repoya dokunmadan önce
`grep -n` ile yeniden doğrula, çünkü bu difflerin hiçbiri push edilmedi.

Her adımdan sonra koşulacak üç komut, kural olarak:

```bash
go vet ./...
go test ./... -count=1 -coverprofile=cover.out && go tool cover -func=cover.out | tail -1
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./...
```

## 0. Modülü bağlamak

Her repoda `go.mod` içine geçici olarak:

```
require github.com/Pastalikek65/termuxkit v0.0.0
replace github.com/Pastalikek65/termuxkit => ../termuxkit
```

`replace` **push edilmez**: termuxkit önce kendi reposunda yayınlanmalı, sonra her
consumer gerçek bir sürüm gereksinimine geçmeli. Yayınlanmadan önce yapılması
gereken tek iş, `git remote add github.com/Pastalikek65/termuxkit` + ilk tag.

## 1. `version` — 8 çağrı noktası

| Repo | Dosya | Şu anki değer |
|---|---|---|
| gh-starview | `main.go:24` | `0.1.0` |
| gh-starview | `internal/github/client.go:22` | `0.2.1` — **User-Agent bunu yazıyor** (`client.go:95`) |
| txs | `main.go:20` | `0.1.0` |
| passman | `main.go:19` | `0.1.0` |
| habit | `main.go:17` | `0.1.0` |
| dotman | `main.go:13` | `0.1.0` |
| sqlite-tui | `main.go:13` | `0.1.0` |
| logcat-viewer | `main.go:20` | `0.1.0` |

Yedisi de v1.0.0 etiketiyle yayınlandı. Değiştirme:

```go
- var version = "0.1.0"
+ var version = versionpkg.String()   // "github.com/Pastalikek65/termuxkit/version"
```

ve goreleaser ldflags hedefi `main.version` yerine
`-X github.com/Pastalikek65/termuxkit/version.Override={{.Version}}` olur.
gh-starview'da `client.go:22` tamamen silinir, `User-Agent` için
`version.UserAgent("gh-starview")` kullanılır — aynı repoda iki farklı sürüm
string'i olmasının kendisi hata.

## 2. `db` — beş call site

| Repo | Dosya | Durum |
|---|---|---|
| sqlite-tui | `internal/db/db.go` | zaten `mode=ro` + `_pragma=busy_timeout` kullanıyor; `db.Open` ile değiştir, DSN kurucusunu buraya taşı |
| passman | `store/store.go:45-50` | WAL + busy_timeout + geç `Chmod`; `db.Open` + `db.Secure` |
| habit | `store/store.go` | WAL + busy_timeout + `secure()`; `db.Open` ile aynı dosya setini kapsar |
| txs | `store/store.go` | WAL + busy_timeout var, `Chmod` **yok**; `db.Open` 0600'u da getirir |
| gh-starview | `internal/cache/store.go` | WAL + busy_timeout + `Chmod(path,0600)` — sidecar'lar korunmuyor; `db.Open` düzeltir |

```go
- db, err := sql.Open("sqlite", path)
- if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil { ... }
+ db, err := db.Open(path, db.Options{})            // yazar
+ if err := db.SetJournalMode(db, "WAL"); err != nil { ... }
- _ = os.Chmod(path, 0600)
+ // yok: db.Open zaten db/-wal/-shm dosyalarını 0600 yapıyor ve hatayı döndürüyor
```

İki davranış değişikliği bilinçli: (a) `Open` artık dosyayı `0600` ile **yaratan**
bir `OpenFile` kullanıyor, yani ilk açılışta da doğru mod; (b) sidecar dosyaları
kapsanıyor. Testleri `db/db_test.go`'de hazır (`TestReadOnlyNeverCreatesOrModifies`,
`TestWritableOpenAppliesPrivateModeToSideFiles`, `TestJournalModeIsReadNotWritten`).

## 3. `httpx` — iki çağrı noktası

- `txs/panel/github/panel.go:111-113` — `User-Agent` sabit `"txs"`, `Authorization`
  elle set ediliyor. `httpx.Do(client, req, token)` + `version.UserAgent("txs")`.
- `gh-starview/internal/github/client.go:91` — aynı şey; `httpx.Do`ya devret.
- Pagination: `txs/panel/github/panel.go` içindeki `sameHostNextLink` ve
  `sendTokenTo` yerel kopyaları `httpx.NextLink` / `httpx.SendToken` ile değiştir;
  `gh-starview`'daki karşılıkları da aynı şekilde. İki repodaki testler
  (`security_test.go`, `client_test.go`) geçene kadar silmeyin — `httpx` testleri
  bunların küçültülmüş hali, eşdeğerliği siz doğrulayın.

## 4. `paths` — üç çağrı noktası

| Repo | Şu an | Sonra |
|---|---|---|
| passman | `main.go` `defaultDB()` + cache→data migrasyonu elle | `paths.DataFile("passman", "pass.db")`; migrasyon ayrı kalır |
| dotman | `store/store.go` `RepoDir()` | `paths.DataDir("dotman")` + `paths.EnsurePrivate` |
| habit | `main.go` `dbPath()` | `paths.CacheFile("habit", "habit.db")` (veya bilinçli olarak `DataFile`) |
| txs | `main.go` db yolu | `paths.CacheFile("txs", "txs.db")` |

## 5. `list` — yedi çağrı noktası

Her TUI'da aynı üç satır: elle `cursor`, `if i > N { break }` kesimi,
`WindowSizeMsg` yokluğu.

| Repo | Dosya | Not |
|---|---|---|
| logcat-viewer | `main.go` | `bubbles/viewport` kullanıyor; `list` ona geçiş kolaylığı için tutuldu — ya `list` ya `viewport`, ikisi birden değil |
| txs | `panel/github/panel.go`, `panel/jobs/panel.go`, `panel/files/panel.go` | üç ayrı elle cursor; hepsi `list.Model` olabilir |
| habit | `tui/model.go` | |
| passman | `tui/model.go` | |
| dotman | `tui/model.go` | |
| sqlite-tui | `internal/tui/model.go` | `WindowSizeMsg` elle işleniyor; `list.SetSize` yeterli |
| gh-starview | `internal/tui/model.go` | |

```go
- for i, r := range m.rows { if i > 20 { break } ... }
+ view := m.list.View(func(i int) string { return rowText(m.rows[i]) })
```

## Sıra

1. `version` (8 nokta, riski en düşük, elle yazılmış sayı yalanını bitirir)
2. `db` (beş nokta; passman/habit/txs'te gerçekten eksik olan `0600` ve sidecar korumasını getirir)
3. `httpx` (iki nokta; security testleri zaten var, eşdeğerliği kanıtlanır)
4. `paths` (dört nokta; `~/.cache` kararını düzeltir)
5. `list` (yedi nokta; en çok dosyaya dokunan, en sona bırakılmalı)

Her biri ayrı commit, ayrı `go test` koşumu. Hepsi bittiğinde bu repodaki
kodun önemli bir kısmı silinmiş olur — hedef de o.
