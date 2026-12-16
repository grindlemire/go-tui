---
name: gsx-feature
description: >-
  Add or modify a .gsx element tag, attribute, syntax construct, or Tailwind
  utility class in go-tui across the compiler, runtime, LSP schema, editor
  grammars, golden fixtures, and documentation. Use whenever introducing,
  extending, or changing .gsx tags, attributes, expressions, or Tailwind classes.
---

# Adding or Modifying `.gsx` Features & Tailwind Classes

Changes to `.gsx` tags, attributes, syntax, or Tailwind classes span both compile-time code generation (`internal/tuigen/`) and runtime execution (`tui` root package), plus the LSP and editor grammars. Follow the applicable steps below so no layer drifts out of sync.

## 1. Runtime API (`tui` root package)

1. **Element or widget options**: Add or update the public option function in `element_options.go` (or widget-specific `input_options.go`, `textarea_options.go`, `modal_options.go`, `markdown_options.go`) and any setter/getter in `element_accessors.go`.
2. **Runtime Tailwind class support** *(Tailwind changes only)*:
   - Define or extend the typed op in `internal/tailwind/ops.go` and parse/resolve the class in `internal/tailwind/tailwind.go`.
   - If the class is purely visual (color/text style, non-layout-shifting) and safe under `hover:`, register it in `internal/tailwind/hover.go`.
   - Apply the op in `class.go` (`WithClass` and `Element.SetClass`), ensuring `SetClass` records and restores the pre-class value when classes change dynamically via `class={expr}`.

## 2. `.gsx` Compiler & Formatter (`internal/tuigen/` & `internal/formatter/`)

1. **Syntax / AST changes** *(new syntax or tags only)*: Update `token.go`, `lexer*.go`, `parser*.go`, `ast.go`, and the AST pretty-printer in `internal/formatter/printer*.go`.
2. **Semantic validation**: Register new tags (`knownTags`, `voidElements`) or attribute validation rules in `internal/tuigen/analyzer.go`.
3. **Code generation**:
   - For element/component attributes: map attributes to option calls in `internal/tuigen/generator_element.go` (and `isComponentElement` / `componentConstructor` for mounted built-in component tags such as `<input>`, `<textarea>`, `<modal>`, `<markdown>`).
   - For Tailwind ops: emit the corresponding `tui.Option` Go source in `internal/tuigen/tailwind.go` and update validation/suggestions in `tailwind_validation.go` and `tailwind_autocomplete.go`.

## 3. Language Server (`internal/lsp/`)

1. Update tag/attribute definitions in `internal/lsp/schema/schema.go`, keywords in `keywords.go`, or Tailwind documentation/completion metadata in `internal/lsp/schema/tailwind.go`.
2. If virtual Go generation changed for Go expressions or bindings, verify `internal/lsp/gopls/generate*.go` and `SourceMap` translation in `internal/lsp/gopls/mapping.go`.

## 4. Golden Fixtures, Editor Grammars & Docs

1. **Generated fixtures and examples**: Add or update `.gsx` fixtures in `cmd/tui/testdata/`, then regenerate the committed `*_gsx.go` files there and in `examples/` with `go build -o tui ./cmd/tui && ./tui generate ./cmd/tui/testdata/... ./examples/...` (`/tui` is gitignored). No test compares these files with generator output, so stale ones are only caught by the regenerate-and-diff check in section 5.
2. **Editor grammars** *(when `.gsx` surface syntax, tags, or keywords change)*:
   - VS Code TextMate grammar: `editor/vscode/syntaxes/gsx.tmLanguage.json` and tests in `editor/vscode/test/`.
   - Tree-sitter & Neovim: `editor/tree-sitter-gsx/grammar.js`, `editor/tree-sitter-gsx/queries/`, and `editor/nvim/queries/`.
   - After editing `grammar.js`, add cases to `editor/tree-sitter-gsx/test/corpus/` and regenerate the committed parser (`src/parser.c`, `src/grammar.json`, `src/node-types.json`) with the Tree-sitter commands in section 5. No CI job covers this grammar.
3. **User documentation**: Update the relevant reference page in `docs/content/reference/` (`gsx-syntax.md`, `styling.md`, `element.md`, or `built-in-components.md`) and `docs/content/llm.md`.

## 5. Verification

Run all affected checks before finishing:

```bash
go test ./internal/tailwind/... ./internal/tuigen/... ./internal/formatter/... ./internal/lsp/... ./cmd/tui/... .
golangci-lint fmt
golangci-lint run
(cd editor/vscode && bun test)

# When .gsx syntax changed: regenerate and test the Tree-sitter parser
(cd editor/tree-sitter-gsx && npm ci && npm run build && npm test)

# Stage your changes first, then regenerate: any diff means committed output was stale
go build -o tui ./cmd/tui && ./tui generate ./cmd/tui/testdata/... ./examples/...
git diff --exit-code -- cmd/tui/testdata examples
```
