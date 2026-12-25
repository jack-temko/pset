# tools

Programs that live with the code but aren't the app.

| Tool                               | What it is                                                                                                                                                                                                                                                                                                                                                          |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `dev`                              | `make dev`: the Go server rebuilt on save, the TS types regenerated when a `wire.go` changes, and Vite with `/api` proxied to the server, on its own data in `.dev/data`.                                                                                                                                                                                           |
| `seedusage`                        | `go run ./tools/seedusage`: fills `.dev/data` with a sample book, a homework set (a retried question with a failed call, a plain one), an Ask turn, an assignment read and their `calls` rows, so the usage line, modal and the book's Usage dialog show realistic data without a model key. Idempotent; refuses a directory outside `.dev`; reload the page after. |
| `findertest`                       | Measures finding: Jack's real misses, the professors' references and the typed forms, run against his books, checked against known pages.                                                                                                                                                                                                                           |
| `assignmenttest`                   | Measures reading assignments: ten made-up documents (sheets, web pages, an email), uploaded as PDFs and scored on due dates, labels, notes and the problems written out.                                                                                                                                                                                            |
| `samplegen`                        | Generates the sample books in `testdata/`, byte for byte (`tools/samplegen/README.md`).                                                                                                                                                                                                                                                                             |
| `release`                          | `make release VERSION=x.y.z`: every release file in `dist/` (Linux and macOS tarballs, `install.sh`, `SHA256SUMS`). `tools/release/README-linux.txt` and `README-macos.txt` are what a user reads.                                                                                                                                                                  |
| `release/sign`, `release/smoke.sh` | The runner's two helpers (`.github/workflows/release.yml`): `sign` makes the release key pair (`-generate`) and signs `SHA256SUMS`; `smoke.sh` starts a built binary and checks its version, its web page and the API.                                                                                                                                              |
| `verify-classes.mjs`               | After `npm run build`, checks every theme utility used in `web/src` exists in the built CSS (the Tailwind theme is locked down, so a wrong class fails silently).                                                                                                                                                                                                   |

## findertest and assignmenttest

Both drive a running PSet over HTTP with its real chat model, so they cost
a few model calls each, and they run on Jack's machine against his library,
not in CI: the books and the professors' documents are copyrighted and stay
out of the repo. Start the app (`make dev`, or the app itself), then:

```sh
go run ./tools/findertest -addr http://127.0.0.1:8420 [-book title] [-cases file] [-wait 20m]
go run ./tools/assignmenttest -addr http://127.0.0.1:8420 [-doc name] [-keep] [-out dir] [-wait 20m]
```

`findertest` reads `tools/findertest/cases.json`: for each book (by
sha256) it makes a homework set, adds the references, waits for each to be
found, compares the page with the known answer, and removes the set, so no
guide is written.

`assignmenttest` runs on the new backend: read the books into a course first
(their titles are how it finds the course). Each document is uploaded as a
PDF, read, scored, and taken back with Undo, the read and the sheet it was
kept as, so nothing is added; `-keep` leaves them to look over in the app, and
`-out` writes each PDF out. A web page is written as the PDF PSet makes of one,
so its text and tables are measured and fetching it is not (PSet opens only
public addresses). The cost it prints is the readings', not the sheets' own
import. `-doc` (like `findertest`'s `-book`) runs only those whose name
contains it. It fails when it could measure nothing.

Why they exist and what they hold: `ideas/finder-tests.md`.
