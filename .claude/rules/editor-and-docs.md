---
paths:
  - "editor/**"
  - "docs/**"
---

# Editor Tooling & Documentation Rules

## Editor Support (`editor/`)

- **`editor/vscode/`**: VS Code extension (`src/`) and TextMate grammar (`syntaxes/`). Run `bun install --frozen-lockfile && bun test` inside `editor/vscode` after any grammar or syntax change—enforced in CI by the `vscode-grammar` job in `.github/workflows/ci.yml`.
- **`editor/tree-sitter-gsx/`**: Tree-sitter grammar (`grammar.js`, `queries/`, `Makefile`, language bindings). Keep grammar tokens and AST rules aligned with `internal/tuigen/` whenever `.gsx` syntax changes. `src/parser.c`, `src/grammar.json`, and `src/node-types.json` are committed build outputs: after editing `grammar.js`, update `test/corpus/` and run `npm ci && npm run build && npm test` inside `editor/tree-sitter-gsx`, then commit the regenerated files. No CI job covers this grammar.
- **`editor/nvim/`**: Neovim filetype detection (`ftdetect/`), Lua plugin (`lua/`, `plugin/`), and Tree-sitter highlight/injection queries (`queries/`).

## User Documentation (`docs/content/`)

- **`docs/content/reference/`**: Canonical end-user reference for `App`, `Element`, `.gsx` syntax (`gsx-syntax.md`), Tailwind classes (`styling.md`), built-in widgets (`built-in-components.md`), events, focus, layout, state, refs, watchers, terminal, testing, and CLI.
- **`docs/content/guides/`**: Step-by-step guides paired with `examples/`.
- **`docs/content/llm.md`**: Single-file reference intended for external LLM users building applications *with* `go-tui`.
- When adding or modifying public APIs, `.gsx` tags/attributes, or Tailwind classes, update both the relevant `docs/content/reference/*.md` page and `docs/content/llm.md` (changes under `docs/content/**` on `main` trigger `.github/workflows/trigger-docs-deploy.yml`).
