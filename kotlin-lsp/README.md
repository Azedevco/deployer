# kotlin-lsp (Go)

Go dilində yazılmış, xarici asılılığı olmayan (yalnız Go standart kitabxanası) Kotlin Language Server.
JVM, Gradle və ya Kotlin kompilyatoru tələb etmir: tək statik binary, millisaniyələrlə açılır.

Hədəf: **Kotlin 2.3** sintaksisi (2.0–2.2 daxil).

## Dəstəklənən Kotlin xüsusiyyətləri

| Xüsusiyyət | Versiya |
|---|---|
| Context parameters: `context(logger: Logger) fun f()` | 2.2 |
| Köhnə context receivers `context(Logger)` → deprecation xəbərdarlığı | 2.2 |
| `when` guard şərtləri: `is Circle if r > 0 ->` | 2.2 |
| Multi-dollar interpolasiya: `$$"""{"x": "$${value}", "price": "$10"}"""` | 2.2 |
| Non-local `break`/`continue` lambda daxilində | 2.2 |
| Explicit backing fields: `val city: StateFlow<String>` + `field = MutableStateFlow("")` | 2.3 |
| Nested type alias-lar | 2.3 |
| `data object`, `..<` (rangeUntil), `enum.entries` | 1.9 |
| Definitely non-nullable tiplər `T & Any`, `value class`, `fun interface`, `sealed interface` | 1.7+ |
| İç-içə blok şərhlər, raw string-lər, `` `backtick` `` identifikatorlar, unsigned literal-lar | — |

## LSP imkanları

- **Diaqnostika**: sintaksis xətaları, balanssız mötərizələr, istifadəsiz/təkrar import-lar,
  redeclaration / conflicting overloads, `'val' cannot be reassigned`, istifadəsiz lokal dəyişənlər
- **Hover**: siqnatura, çıxarılmış tip (`val v = Vm()` → `val v: Vm`), KDoc (`@param`, `@return` ...)
- **Completion**: lokal scope, üzvlər (`.`-dan sonra, irsiyyət + extension-lar + smart cast), stdlib,
  açar sözlər, snippet-lər, başqa paketlərdən **avtomatik import**, `import`/`package` yolları, annotasiyalar
- **Go to definition / declaration / type definition / implementation**
- **Find references**, **document highlight**, **rename** (string template-lərdə `$x` → `${newName}` daxil)
- **Signature help** (overload-lar, aktiv parametr)
- **Document / workspace symbols**, **folding ranges**, **semantic tokens**, **inlay hints** (çıxarılmış tiplər)
- **Formatting** (sənəd və aralıq; raw string məzmununa toxunmur)
- **Code actions**: istifadəsiz import-u sil, `val` → `var`, `Import 'pkg.Name'`, Organize imports, `_`-a ad dəyiş
- Incremental sənəd sinxronizasiyası (UTF-16 pozisiyalar), `.kt` və `.kts`

## Qurulum

```sh
cd kotlin-lsp
go build -o kotlin-lsp ./cmd/kotlin-lsp
# və ya
go install github.com/Azedevco/kotlin-lsp/cmd/kotlin-lsp@latest
```

## CLI

```sh
kotlin-lsp                 # stdio üzərindən LSP
kotlin-lsp check src/      # diaqnostika (CI üçün; xəta varsa exit 1)
kotlin-lsp fmt File.kt     # faylı yerində formatla
kotlin-lsp --version
kotlin-lsp --log /tmp/kls.log
```

## Editor konfiqurasiyası

**Neovim** (0.11+):
```lua
vim.lsp.config('kotlin_go', { cmd = { 'kotlin-lsp' }, filetypes = { 'kotlin' },
  root_markers = { 'settings.gradle.kts', 'settings.gradle', 'build.gradle.kts', '.git' } })
vim.lsp.enable('kotlin_go')
```

**Helix** (`languages.toml`):
```toml
[language-server.kotlin-go]
command = "kotlin-lsp"

[[language]]
name = "kotlin"
language-servers = ["kotlin-go"]
```

**Zed** (`settings.json`):
```json
{ "lsp": { "kotlin-go": { "binary": { "path": "kotlin-lsp" } } },
  "languages": { "Kotlin": { "language_servers": ["kotlin-go"] } } }
```

**VS Code**: istənilən generic LSP client extension-ı ilə (`command: kotlin-lsp`, `languageId: kotlin`).

## Arxitektura

```
cmd/kotlin-lsp      giriş nöqtəsi, CLI
internal/jsonrpc    Content-Length framing, JSON-RPC 2.0
internal/text       sənədlər, UTF-16 ↔ byte offset, incremental dəyişikliklər
internal/kotlin     lexer (string template rejimləri), dözümlü recursive-descent parser, AST
internal/analysis   workspace indeksi, scope-lara görə ad həlli, tip çıxarışı, stdlib stub-ları (builtins.kt)
internal/lsp        server, diaqnostika, completion, semantic tokens, formatter, code actions
```

Parser xətaya dözümlüdür: redaktə zamanı yarımçıq kod daim parse olunur. Test dəsti real faylın
**hər prefiksini** parse edir (panic/sonsuz dövr yoxdur). kotlinx.coroutines + kotlinx.serialization
(1727 fayl) üzərində 0 yalançı sintaksis xətası, ~1.4 saniyədə.

## Məhdudiyyətlər

Bu, tam tip yoxlayıcı (kotlinc/K2) deyil. Tip çıxarışı evristikdir (açıq tiplər, konstruktor çağırışları,
literal-lar, funksiyaların qaytarma tipləri, `is`/`as` smart cast-ları). JAR/Gradle asılılıqları indekslənmir:
xarici kitabxanalar üçün yalnız workspace-dəki mənbə və daxili stdlib stub-ları mövcuddur, ona görə
"unresolved reference" diaqnostikası verilmir (yalançı pozitiv olmasın deyə).

## Test

```sh
go test ./...
```
