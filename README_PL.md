# Treehemoth File Explorer 1.0.0

[English](README.md) · **Polski**

Desktopowa aplikacja (Go + Wails + Bootstrap 5) do przeglądania, przeszukiwania i edycji **ogromnych** plików XML i JSON
(także JSON Lines / NDJSON). Interfejs po polsku i angielsku.

## Najważniejsze cechy

- **Natychmiastowe otwieranie** – plik jest mapowany do pamięci (`mmap` na macOS/Linux, `MapViewOfFile` na Windows).
  Nic nie jest parsowane z góry; system operacyjny doczytuje tylko te strony pliku, których faktycznie dotykamy.
- **Leniwe drzewo** – rozwinięcie węzła skanuje wyłącznie jego zakres bajtów i zwraca pierwsze 200 dzieci.
  Nawigator zapamiętuje „punkty kontrolne” co 128 dzieci, więc skok do elementu nr 1 500 000 albo pokazanie
  w drzewie wyniku wyszukiwania to krótki skan od najbliższego punktu, a nie od początku pliku.
- **Eksploracja schowka** – JSON lub XML skopiowany z dowolnego miejsca można od razu eksplorować
  (przycisk ze schowkiem na belce, ekran startowy, menu *Plik → Eksploruj schowek*, `Ctrl/⌘+Shift+V`).
  Tekst trafia do pliku tymczasowego, który jest usuwany po zamknięciu; „Zapisz” pyta o docelową ścieżkę.
- **Wyszukiwarka pełnotekstowa** po surowych bajtach (wielkość liter, całe słowa, regex), z podglądem kontekstu
  i przejściem do węzła w drzewie.
- **Kreator zapytań** – ścieżkę XPath / JSONPath da się wyklikać (kroki, warunki, pozycje), „Użyj wybranego węzła”
  buduje zapytanie z zaznaczonego elementu, „Podpowiedz pola” proponuje pola do wyciągnięcia.
  Wynik: lista węzłów albo tabela wybranych pól → eksport CSV / JSON lub zapis dopasowanych węzłów jako nowy plik.
- **Edycja** – zmiana wartości, zmiana nazwy klucza/elementu, usunięcie, edycja źródła fragmentu (z walidacją),
  dodanie dziecka. Zmiany trafiają do kolejki („Zmiany”), oryginał nie jest ruszany aż do zapisu; zapis strumieniuje
  plik do pliku tymczasowego i atomowo podmienia oryginał.
- **Narzędzia** (menu *Narzędzia* na belce i w menu aplikacji):
  - **JSON** – formatowanie (2/4 spacje, tabulator), minifikacja, walidacja na żywo ze wskazaniem wiersza i kolumny
    błędu; duże liczby i kolejność kluczy pozostają nienaruszone; obsługa JSON Lines; „Eksploruj w drzewie”.
  - **XML** – formatowanie, minifikacja, walidacja poprawności (well-formed) ze wskazaniem miejsca błędu;
    „Eksploruj w drzewie”.
  - **Podgląd JWT** – rozbicie tokenu na nagłówek, dane i podpis, tabela claimów z opisami i datami
    (`exp`, `iat`, `nbf` – data lokalna i czas względny), status ważności, weryfikacja podpisu:
    HS256/384/512 (sekret, także base64), RS*, PS*, ES* i EdDSA (klucz publiczny lub certyfikat PEM).
    Dekodowanie odbywa się lokalnie.
  - **Generator bcrypt** – haszowanie z wyborem kosztu (4–18, czyli 2^koszt przebiegów), licznik bajtów
    (limit 72), sprawdzanie zgodności tekstu z hashem.
- Motyw jasny / ciemny, przeciąganie pliku na okno, ostatnio otwierane pliki, natywne menu aplikacji
  na wszystkich systemach.

### Skróty klawiszowe

| Skrót | Akcja |
|---|---|
| `Ctrl/⌘+O` | Otwórz plik |
| `Ctrl/⌘+Shift+V` | Eksploruj schowek |
| `Ctrl/⌘+S` / `Ctrl/⌘+Shift+S` | Zapisz / Zapisz jako |
| `Ctrl/⌘+F` | Wyszukiwanie |
| `Ctrl/⌘+Shift+1…4` | Narzędzia: JSON, XML, JWT, bcrypt |

## Budowanie

Wymagania wspólne: **Go 1.22+**, **Node.js 18+** (npm). Skrypty same instalują Wails CLI (`v2.10.1`),
wykonują `go mod tidy`, uruchamiają testy backendu i budują aplikację. Wynik trafia do `build/bin/`.

| System | Polecenie | Dodatkowe wymagania |
|---|---|---|
| macOS | `./scripts/build-macos.sh` (universal) · `arm64` · `amd64` · `--dmg` | Xcode CLT: `xcode-select --install` |
| Linux | `./scripts/build-linux.sh` · `--tar` (archiwum z plikiem .desktop) · `--deb` (paczka Debian / Ubuntu / Mint) | `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev` (lub `-4.0-dev`) |
| Windows (na Windows) | `scripts\build-windows.bat` lub `powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1 [-Arch arm64] [-Installer]` | opcjonalnie NSIS dla instalatora |
| Windows (z macOS/Linux) | `./scripts/build-windows.sh [amd64\|arm64] [--nsis]` | – (Windows nie wymaga CGO) |
| Wszystko naraz | `./scripts/build-all.sh` – bieżący system + Windows, artefakty w `build/dist/` | |

Na Linuksie z samym WebKitGTK 4.1 (Ubuntu 24.04+) skrypty automatycznie dodają tag `webkit2_41`.
Aplikację można też uruchomić z plikiem: `Treehemoth plik.xml`.

### Uruchamianie bez budowania

Zwykłe `go run .` nie zadziała – Wails wymaga tagów kompilacji.

- **Tryb deweloperski (zalecany):** `./scripts/dev.sh [plik.json]` – hot-reload frontendu, przebudowa backendu.
- **`go run` z serwerem Vite:** jednorazowo `wails generate module`, potem `cd frontend && npm install && npm run dev`
  i w drugim terminalu `go run -tags dev . -frontenddevserverurl http://localhost:5173`.
- **Wersja produkcyjna bez pakowania:** `wails generate module && (cd frontend && npm install && npm run build)`, potem
  `go run -tags desktop,production -ldflags "-w -s" .` (na macOS z `CGO_LDFLAGS="-framework UniformTypeIdentifiers"`,
  na Linuksie z WebKitGTK 4.1 z dodatkowym tagiem `webkit2_41`).

Testy backendu: `go test ./internal/...`.

## Instalacja na Debianie / Ubuntu / Linux Mint

Pobierz `treehemoth_<wersja>_amd64.deb` z [Releases](https://github.com/arkwlcz/Treehemoth/releases) i kliknij go dwukrotnie
albo wykonaj `sudo apt install ./treehemoth_<wersja>_amd64.deb`. Aplikacja pojawi się w menu aplikacji oraz w *Otwórz za pomocą*
dla plików JSON / XML. Odinstalowanie: `sudo apt remove treehemoth`.

## Wydania i CI

- **CI** (`.github/workflows/ci.yml`) – każdy push i pull request uruchamia `go vet`, testy backendu i pełny build pod Linuksa.
- **Release** (`.github/workflows/release.yml`) – wydanie nowej wersji:
  ```bash
  ./scripts/bump-version.sh 1.1.0      # aktualizuje wails.json, main.go, package.json i tytuły README
  git commit -am "Release v1.1.0"
  git push
  ```
  Gdy na `main` zmieni się wersja w `wails.json`, a tag `v1.1.0` jeszcze nie istnieje, GitHub Actions buduje
  macOS (universal `.dmg` + `.zip`), Windows (instalator amd64 + przenośne `.exe` amd64/arm64) i Linux
  (`.deb` + `.tar.gz` amd64/arm64), zakłada tag i publikuje GitHub Release z plikami oraz `SHA256SUMS.txt`.
  Wersja z sufiksem (np. `1.2.0-beta.1`) jest publikowana jako pre-release.
  Workflow można też uruchomić ręcznie: *Actions → Release → Run workflow*.

## Architektura

```
main.go, app.go              – warstwa Wails: metody wywoływane z JS, dialogi, zdarzenia postępu
app_tools.go                 – schowek, eksploracja wklejonego tekstu, metody narzędzi
menu.go                      – natywne menu aplikacji (etykiety z plików językowych)
internal/
  mmap/                      – mapowanie pliku do pamięci (unix / windows / fallback)
  format/format.go           – INTERFEJSY: Format, Document, Editor (+ rejestr formatów)
  format/jsonfmt/            – JSON / JSON Lines: skaner struktury + edytor
  format/xmlfmt/             – XML: skaner znaczników + edytor + formatowanie/minifikacja
  tree/                      – stronicowana nawigacja z cache punktów kontrolnych, Locate, ścieżki
  query/                     – wspólny silnik zapytań (AST kroków) + parsery XPath i JSONPath
  search/                    – wyszukiwanie pełnotekstowe po bajtach (porcjami, z anulowaniem)
  edit/                      – kolejka zmian (patchy) i strumieniowy zapis
  tools/                     – formatowanie/walidacja JSON i XML, bcrypt, weryfikacja podpisów JWT
frontend/
  index.html, src/*.js       – UI na Bootstrap 5 + Bootstrap Icons (vanilla JS, Vite)
  src/tools.js               – okno narzędzi
  src/locales/en.json, pl.json – WSZYSTKIE teksty interfejsu (również natywnego menu i dialogów)
```

### Dodanie nowego formatu (np. YAML)

1. Utwórz pakiet `internal/format/yamlfmt` implementujący `format.Format` i `format.Document`
   (opcjonalnie `format.Editor`). Węzły identyfikowane są zakresem bajtów `Span{Start, End}`;
   kluczowe metody to `ChildrenStart` i `NextChild` – leniwe wyliczanie bezpośrednich dzieci.
2. W `init()` wywołaj `format.Register(Format{})`.
3. Dodaj import `_ "treehemoth/internal/format/yamlfmt"` w `app.go`.
4. Język zapytań: użyj istniejącego (`QueryLanguage()` → `"jsonpath"` albo `"xpath"`) lub zarejestruj
   własny parser przez `query.RegisterLanguage(nazwa, parser)` – silnik zapytań jest wspólny.

### Dodanie języka interfejsu

Skopiuj `frontend/src/locales/en.json` jako np. `de.json`, przetłumacz wartości i dopisz język w `LANGUAGES`
oraz `bundles` w `frontend/src/i18n.js`. Backend nie zawiera tekstów dla użytkownika – zwraca kody błędów
(`errors.*` w plikach językowych), a etykiety natywnego menu i dialogów dostaje z frontendu.

## Obsługiwana składnia zapytań

**XPath (podzbiór):** `/a/b`, `//b`, `*`, `[n]`, `[last()]`, `[last()-1]`, `[@a]`, `[@a='v']`, `[b>5]`,
`[b/c='x']`, `contains()`, `starts-with()`, `matches()`, `not()`, łączenie `and`. Prefiksy przestrzeni nazw są
tolerowane (`//item` znajdzie też `ns:item`).

**JSONPath (podzbiór):** `$`, `.a`, `['a b']`, `[n]`, `[-1]`, `[*]`, `.*`, `..a`, `..*`,
filtry `[?(@.a == 'x' && @.b.c > 3)]`, `[?(@.a)]`, `[?(!@.a)]`, `[?(@.name =~ /^abc/i)]`.

Pola do ekstrakcji to ścieżki względne: `name`, `supplier/country`, `@id`, `items/0/name`.

## Wydajność (orientacyjnie)

Na testowym 166 MB JSON-ie z 2 mln elementów: pierwsza strona dzieci < 1 ms po otwarciu tablicy,
policzenie wszystkich 2 mln dzieci ~0,3 s, skok do strony z elementem 1 500 000 < 1 ms (po indeksowaniu).
Rozwinięcie obiektu, który zawiera gigantyczne pole, wymaga jednorazowego przeskanowania tego pola
(rzędu kilkuset MB/s – 1 GB/s zależnie od dysku i CPU).

## Historia wersji

- **1.0.0** – narzędzia (JSON, XML, JWT, bcrypt), eksploracja schowka i wklejonego tekstu, natywne menu
  aplikacji na wszystkich systemach, dokumentacja po angielsku i polsku.
- **0.1.0** – pierwsza wersja: drzewo, podgląd, wyszukiwarka, kreator zapytań, edycja.
