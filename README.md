# Treehemoth File Explorer 1.0.0

**English** · [Polski](README_PL.md)

A desktop application (Go + Wails + Bootstrap 5) for browsing, searching and editing **huge** XML and JSON files
(including JSON Lines / NDJSON). The user interface is available in English and Polish.

## Highlights

- **Instant opening** – the file is memory-mapped (`mmap` on macOS/Linux, `MapViewOfFile` on Windows).
  Nothing is parsed up front; the operating system only pages in the parts of the file that are actually touched.
- **Lazy tree** – expanding a node scans only that node's byte range and returns its first 200 children.
  The navigator records a checkpoint every 128 children, so jumping to item #1,500,000 or revealing a search hit
  in the tree is a short scan from the nearest checkpoint instead of from the beginning of the file.
- **Explore the clipboard** – JSON or XML copied from anywhere can be explored right away
  (clipboard button in the top bar, start screen, *File → Explore clipboard* menu, `Ctrl/⌘+Shift+V`).
  The text goes to a temporary file that is deleted on close; *Save* asks for a destination path.
- **Full-text search** over the raw bytes (match case, whole words, regex) with context preview
  and a jump to the matching node in the tree.
- **Query builder** – XPath / JSONPath expressions can be assembled by clicking (steps, conditions, positions).
  *Use selected node* builds a query from the selected element and *Suggest fields* proposes fields to extract.
  Results come as a node list or as a table of selected fields → export to CSV / JSON, or save the matched
  nodes as a new file.
- **Editing** – change values, rename keys/elements, delete nodes, edit a fragment's source (validated),
  add children. Changes are queued in the *Changes* tab and the original file is left untouched until you save;
  saving streams into a temporary file which then atomically replaces the original.
- **Tools** (*Tools* menu in the top bar and in the application menu):
  - **JSON** – beautify (2/4 spaces, tab), minify, live validation pointing at the line and column of the error;
    large numbers and key order are preserved; JSON Lines supported; *Explore in tree*.
  - **XML** – beautify, minify, well-formedness validation with the error location; *Explore in tree*.
  - **JWT viewer** – splits a token into header, payload and signature; claims table with descriptions and dates
    (`exp`, `iat`, `nbf` as local time and relative time); validity status; signature verification:
    HS256/384/512 (secret, optionally base64), RS*, PS*, ES* and EdDSA (PEM public key or certificate).
    Decoding happens locally.
  - **Bcrypt generator** – hashing with a selectable cost (4–18, i.e. 2^cost rounds), byte counter
    (72-byte limit), and checking a text against a hash.
- Light / dark theme, drag & drop, recent files, native application menu on all platforms.

### Keyboard shortcuts

| Shortcut | Action |
|---|---|
| `Ctrl/⌘+O` | Open file |
| `Ctrl/⌘+Shift+V` | Explore clipboard |
| `Ctrl/⌘+S` / `Ctrl/⌘+Shift+S` | Save / Save as |
| `Ctrl/⌘+F` | Search |
| `Ctrl/⌘+Shift+1…4` | Tools: JSON, XML, JWT, bcrypt |

## Building

Common requirements: **Go 1.22+** and **Node.js 18+** (npm). The scripts install the Wails CLI (`v2.10.1`)
if needed, run `go mod tidy` and the backend tests, then build the application. Output goes to `build/bin/`.

| Platform | Command | Additional requirements |
|---|---|---|
| macOS | `./scripts/build-macos.sh` (universal) · `arm64` · `amd64` · `--dmg` | Xcode CLT: `xcode-select --install` |
| Linux | `./scripts/build-linux.sh` · `--tar` (archive with a .desktop file) · `--deb` (Debian / Ubuntu / Mint package) | `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev` (or `-4.0-dev`) |
| Windows (on Windows) | `scripts\build-windows.bat` or `powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1 [-Arch arm64] [-Installer]` | NSIS (optional, for the installer) |
| Windows (from macOS/Linux) | `./scripts/build-windows.sh [amd64\|arm64] [--nsis]` | – (no CGO needed for Windows) |
| Everything | `./scripts/build-all.sh` – current OS + Windows, artifacts in `build/dist/` | |

On Linux systems that only ship WebKitGTK 4.1 (Ubuntu 24.04+) the scripts add the `webkit2_41` tag automatically.
The application can also be started with a file: `Treehemoth file.xml`.

### Running without building

A plain `go run .` does not work – Wails requires build tags.

- **Development mode (recommended):** `./scripts/dev.sh [file.json]` – frontend hot reload, backend rebuilds.
- **`go run` with the Vite dev server:** run `wails generate module` once, then `cd frontend && npm install && npm run dev`,
  and in a second terminal `go run -tags dev . -frontenddevserverurl http://localhost:5173`.
- **Production build without packaging:** `wails generate module && (cd frontend && npm install && npm run build)`, then
  `go run -tags desktop,production -ldflags "-w -s" .` (on macOS prefix with `CGO_LDFLAGS="-framework UniformTypeIdentifiers"`,
  on Linux with WebKitGTK 4.1 add the `webkit2_41` tag).

Backend tests: `go test ./internal/...`.

## Installing on Debian / Ubuntu / Linux Mint

Download `treehemoth_<version>_amd64.deb` from [Releases](https://github.com/arkwlcz/Treehemoth/releases) and double-click it,
or run `sudo apt install ./treehemoth_<version>_amd64.deb`. The app appears in the application menu and in *Open with* for
JSON / XML files. Uninstall with `sudo apt remove treehemoth`.

## Releases & CI

- **CI** (`.github/workflows/ci.yml`) – every push and pull request runs `go vet`, the backend tests and a full Linux build.
- **Release** (`.github/workflows/release.yml`) – publishing a new version:
  ```bash
  ./scripts/bump-version.sh 1.1.0      # updates wails.json, main.go, package.json, README titles
  git commit -am "Release v1.1.0"
  git push
  ```
  When the version in `wails.json` changes on `main` and tag `v1.1.0` does not exist yet, GitHub Actions builds
  macOS (universal `.dmg` + `.zip`), Windows (amd64 installer + portable amd64/arm64 `.exe`) and Linux (amd64/arm64
  `.deb` + `.tar.gz`), creates the tag and publishes a GitHub Release with the files and `SHA256SUMS.txt`.
  A version with a suffix (e.g. `1.2.0-beta.1`) is published as a pre-release.
  The workflow can also be started manually: *Actions → Release → Run workflow*.

## Architecture

```
main.go, app.go              – Wails layer: methods called from JS, dialogs, progress events
app_tools.go                 – clipboard, exploring pasted text, tool methods
menu.go                      – native application menu (labels from the language files)
internal/
  mmap/                      – memory-mapped files (unix / windows / fallback)
  format/format.go           – INTERFACES: Format, Document, Editor (+ format registry)
  format/jsonfmt/            – JSON / JSON Lines: structural scanner + editor
  format/xmlfmt/             – XML: tag scanner + editor + beautify/minify
  tree/                      – paged navigation with a checkpoint cache, Locate, paths
  query/                     – shared query engine (step AST) + XPath and JSONPath parsers
  search/                    – full-text search over bytes (chunked, cancellable)
  edit/                      – change (patch) queue and streaming save
  tools/                     – JSON/XML formatting and validation, bcrypt, JWT signature verification
frontend/
  index.html, src/*.js       – UI built with Bootstrap 5 + Bootstrap Icons (vanilla JS, Vite)
  src/tools.js               – tools window
  src/locales/en.json, pl.json – ALL user-facing strings (including the native menu and dialogs)
```

### Adding a new format (e.g. YAML)

1. Create a package `internal/format/yamlfmt` that implements `format.Format` and `format.Document`
   (optionally `format.Editor`). Nodes are identified by their byte range `Span{Start, End}`;
   the key methods are `ChildrenStart` and `NextChild` – lazy enumeration of direct children.
2. Call `format.Register(Format{})` in `init()`.
3. Add the import `_ "treehemoth/internal/format/yamlfmt"` to `app.go`.
4. Query language: reuse an existing one (`QueryLanguage()` → `"jsonpath"` or `"xpath"`) or register
   your own parser with `query.RegisterLanguage(name, parser)` – the query engine is shared.

### Adding a UI language

Copy `frontend/src/locales/en.json` to e.g. `de.json`, translate the values and register the language in
`LANGUAGES` and `bundles` in `frontend/src/i18n.js`. The backend contains no user-facing text – it returns error codes
(`errors.*` in the language files) and receives the labels for the native menu and dialogs from the frontend.

## Supported query syntax

**XPath (subset):** `/a/b`, `//b`, `*`, `[n]`, `[last()]`, `[last()-1]`, `[@a]`, `[@a='v']`, `[b>5]`,
`[b/c='x']`, `contains()`, `starts-with()`, `matches()`, `not()`, combined with `and`. Namespace prefixes are
tolerated (`//item` also matches `ns:item`).

**JSONPath (subset):** `$`, `.a`, `['a b']`, `[n]`, `[-1]`, `[*]`, `.*`, `..a`, `..*`,
filters `[?(@.a == 'x' && @.b.c > 3)]`, `[?(@.a)]`, `[?(!@.a)]`, `[?(@.name =~ /^abc/i)]`.

Fields to extract are relative paths: `name`, `supplier/country`, `@id`, `items/0/name`.

## Performance (indicative)

On a 166 MB test JSON with 2 million items: first page of children < 1 ms after opening the array,
counting all 2 million children ~0.3 s, jumping to the page with item #1,500,000 < 1 ms (once indexed).
Expanding an object that contains one gigantic field requires a one-time scan of that field
(a few hundred MB/s to about 1 GB/s depending on disk and CPU).

## Changelog

- **1.0.0** – tools (JSON, XML, JWT, bcrypt), exploring the clipboard and pasted text, native application menu
  on all platforms, documentation in English and Polish.
- **0.1.0** – first version: tree, preview, search, query builder, editing.
