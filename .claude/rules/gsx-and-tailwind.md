---
paths:
  - "**/*.gsx"
  - "internal/tuigen/**"
  - "internal/tailwind/**"
  - "internal/formatter/**"
  - "internal/lsp/schema/**"
  - "cmd/tui/**"
  - "/class*.go"
---

# GSX Compiler & Tailwind Rules

## Compiler Pipeline (`internal/tuigen/`)

`token.go` → Lexer (`lexer*.go`) → Parser (`parser*.go`) → AST (`ast.go`) → Analyzer (`analyzer*.go`) → Generator (`generator*.go`) + `errors.go`.

- Generated `*_gsx.go` files are build outputs of `tui generate`; never edit them manually.
- Formatter (`internal/formatter/`) reprints `.gsx` AST nodes (`printer*.go`) and fixes imports via `imports.go` (`goimports`).

## Adding or Changing Elements, Attributes, or Tailwind Classes

Activate the `gsx-feature` skill (`.claude/skills/gsx-feature/SKILL.md`) for the full cross-package workflow covering runtime options, `internal/tailwind/`, `class.go`, `internal/tuigen/`, `internal/lsp/schema/`, `cmd/tui/testdata/`, `editor/`, and `docs/content/`.

## Non-Obvious `.gsx` Semantics

- **Expressions (`{expr}` vs `@expr`)**: `{expr}` renders text and must evaluate to `string`. `@expr` renders any `*tui.Element` or `tui.Component` value (struct fields, index expressions, loop variables); `Component` values are mounted via `MountInstance` (preserving `KeyMap`, `HandleMouse`, `Init`, watchers).
- **Static vs dynamic `class`**: Literal `class="..."` is validated at compile time and compiled directly to `tui.Option` calls. Expression `class={expr}` compiles to `tui.WithClass(expr)` (unknown classes are ignored at runtime; `Element.SetClass` restores properties mutated by the prior class string before applying the new string).
- **`hover:` variants**: Only color and text-style classes are allowed under `hover:` (`tui.WithHoverClass`). Layout-affecting classes (size, padding, borders on/off, `hidden`) are rejected because shifting layout under the cursor causes hover oscillation.
- **`key={expr}`**: Stable loop identity (unique among siblings of the innermost loop)—serves as mount cache key for components, `RefMap` key with `ref`, scope key on containers wrapping mounted components, and `tui.WithKey` on plain elements so hover tracks reordered items rather than indices.
- **`options={slice}`**: Appended after attribute-derived options so it can override them; slice type follows the tag (`[]tui.Option` for plain elements; `[]tui.ModalOption`, `[]tui.TextAreaOption`, `[]tui.InputOption`, `[]tui.MarkdownOption` for component tags).
- **Self-closing component tags**: `<textarea>` and `<markdown>` are self-closing. `<markdown>` uses distinct `source` (`string`) and `state` (`*State[string]`) attributes because the generator cannot type-discriminate arbitrary Go expressions.
