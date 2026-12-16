# go-tui Agent Guidelines

Declarative terminal UI framework for Go (pure Go, no CGO). `.gsx` templates compile via `tui generate` into type-safe Go (`*_gsx.go`), rendered through a flexbox layout engine, reactive `State[T]`, double-buffered cell grid, and ANSI terminal output.

## Commands

```bash
# Build CLI & compile .gsx templates (never hand-edit generated *_gsx.go files)
go build -o tui ./cmd/tui
# Paths are only searched recursively with a /... suffix; no path means the current directory only
./tui generate ./...                 # Compile .gsx files to *_gsx.go
./tui check ./...                    # Validate .gsx without writing files
./tui fmt ./...                      # Format .gsx files (--check to verify)

# Go formatting, modernization & linting
golangci-lint fmt                    # Format Go files (gofumpt)
go fix ./...                         # Apply modern Go idioms
golangci-lint run                    # Run govet, errcheck, staticcheck, unused, ineffassign

# Tests
go test ./...                        # Run all Go tests
go test -race ./...                  # Run with race detector
go test -run TestName ./path/...     # Run targeted package/test
cd editor/vscode && bun test         # Run VS Code TextMate grammar tests (after bun install --frozen-lockfile)
```

## Commits & Pull Requests

- **Conventional Commits** are mandatory for all commit messages and PR titles (`<type>[(<scope>)][!]: <description>`). Allowed types: `feat`, `fix`, `perf`, `refactor`, `docs`, `test`, `chore`, `ci`, `build`, `revert` (append `!` or `BREAKING CHANGE:` body for breaking changes). Driven by `release-please` and enforced by `.github/workflows/pr-title.yml`.
- **Version bumps**: `release-please` derives the next version from the commit type:

  | Commit | Bump | Example |
  | :--- | :--- | :--- |
  | `feat:` | minor | 0.1.0 → 0.2.0 |
  | Any other allowed type | patch | 0.1.0 → 0.1.1 |
  | `!` after any type, or `BREAKING CHANGE:` in the body | **major** | 0.1.0 → 1.0.0 |

  A breaking marker takes the project out of 0.x (`bump-minor-pre-major` is not set), so confirm with the maintainer before using one.
- **Commit Signing**: Commits on `main` are cryptographically signed (GPG or SSH via `commit.gpgsign` / `git commit -S`). If a local `gcommit` signing wrapper exists in `PATH`, prefer it; otherwise use standard signed `git commit`. Keep machine-specific commit wrappers in `CLAUDE.local.md` or `AGENTS.local.md`.
- **CI Gates (`.github/workflows/ci.yml`)**: Every PR must pass four jobs—`test` (`go test ./...` on Linux, macOS, Windows), `lint` (`golangci-lint`), `coverage` (`go test -coverprofile=coverage.out -covermode=atomic ./...` + Codecov), and `vscode-grammar` (`bun test` in `editor/vscode`)—plus `pr-title.yml`.

## Architecture & Package Boundaries

```text
.gsx templates ──► tui generate (internal/tuigen) ──► *_gsx.go
     ──► Widget Tree + Flexbox (tui + internal/layout) ──► Buffer (2D diff) ──► Terminal (ANSI)
```

- **Root package `tui` (`/*.go`)**: All public API types (`App`, `Element`, `Buffer`, `Cell`, `Style`, `Color`, `Gradient`, `State[T]`, `Events[T]`, `Ref`/`RefList`/`RefMap[K]`, `KeyMap`, `FocusManager`, `Modal`, `Markdown`, `TextArea`, `Input`, `Terminal`). Keep external dependencies minimal (`golang.org/x/{sys,tools,mod,sync}`).
- **`cmd/tui/`**: CLI (`generate`, `check`, `fmt`, `lsp`) and golden codegen fixtures in `cmd/tui/testdata/`.
- **`internal/layout/`**: Pure-Go CSS flexbox engine (`Calculate`, 6-phase `layoutChildren`, float-precision rects). Leaf package—**must not import `tui`**.
- **`internal/tailwind/`**: Shared Tailwind class registry and typed ops, used at compile time by `internal/tuigen` and at runtime by `class.go` (`WithClass`/`SetClass`).
- **`internal/tuigen/`**: `.gsx` compiler pipeline (`Lexer → Parser → AST → Analyzer → Generator`).
- **`internal/formatter/`**: `.gsx` AST formatter and `goimports` integration.
- **`internal/lsp/`**: `.gsx` language server over stdio (`provider/`, `gopls/` virtual-Go proxy + `SourceMap`, `schema/`, `log/`).
- **`internal/markdown/` & `internal/highlight/`**: Zero-dependency Markdown parser and syntax tokenizer (Go, JSON, Bash, JS/TS). Leaf packages—**must not import `tui`**.
- **`internal/debug/`**: Opt-in file debug logger (`debug.Log`).
- **`editor/`**: `vscode/` (VS Code extension & TextMate grammar), `tree-sitter-gsx/` (Tree-sitter grammar), `nvim/` (Neovim plugin).
- **`docs/content/`**: Public site content (`guides/`, `reference/`, and `llm.md` single-file user reference).
- **`examples/`**: Numbered runnable example apps (`01-getting-started` through `25-hover`, `ai-chat`, `docs-example`).

## Testing Conventions

- Use table-driven tests when covering multiple cases of the same behavior, defining `type tc struct` separately before `tests := map[string]tc{...}` and iterating with `t.Run(name, ...)`.
- Use plain linear tests when there is no case dimension (sequential lifecycle/state transitions, goroutine coordination, single-scenario assertions)—do not force one-row tables.
- Use `MockTerminal` (`mock_terminal.go`) and `MockEventReader` (`mock_reader.go`) for headless rendering and input tests.

## Scoped Subsystem Rules & Reference Docs

Claude Code and Antigravity load the scoped rules below automatically when touching matching paths. Other agents should read the relevant file before modifying that subsystem:

| Subsystem | Scoped Rule File | When to Read |
| :--- | :--- | :--- |
| `.gsx` compiler & Tailwind | `.claude/rules/gsx-and-tailwind.md` | Editing `*.gsx`, `internal/tuigen/`, `internal/tailwind/`, `internal/formatter/`, `internal/lsp/schema/`, `cmd/tui/`, or `class.go` |
| Root `tui` runtime & layout | `.claude/rules/runtime-ui.md` | Editing root `/*.go`, `internal/layout/`, `internal/markdown/`, or `internal/highlight/` |
| Language server (LSP) | `.claude/rules/lsp.md` | Editing `internal/lsp/` (also see `internal/lsp/README.md`) |
| Editor plugins & user docs | `.claude/rules/editor-and-docs.md` | Editing `editor/` or `docs/` |

For adding or modifying `.gsx` tags, attributes, syntax, or Tailwind classes across packages, use the `gsx-feature` skill (`.claude/skills/gsx-feature/SKILL.md`). For exhaustive consumer syntax, attribute, and Tailwind class tables, read `docs/content/reference/` (`gsx-syntax.md`, `styling.md`, `element.md`, `built-in-components.md`, `events.md`, `interfaces.md`, `layout.md`) rather than duplicating reference docs into agent rules.
