---
paths:
  - "internal/lsp/**"
---

# GSX Language Server (`internal/lsp/`) Rules

- **Detailed lifecycle**: Consult `internal/lsp/README.md` for the 6-phase request lifecycle diagrams (note: diagram boxes labeled `pkg/lsp/` refer to `internal/lsp/`).
- **Two-layer adapter architecture**:
  - `internal/lsp/` owns stdio JSON-RPC framing (`server.go`, `router.go`, `handler.go`), open `.gsx` document state and parse/analyze diagnostics (`document.go`), cursor AST resolution (`context.go`, `context_resolve.go`), workspace-wide component indexing (`index.go`), and bridges types via `provider_adapters.go`.
  - `internal/lsp/provider/` implements feature logic (`completion*.go`, `hover.go`, `definition*.go`, `references*.go`, `diagnostics.go`, `formatting.go`, `semantic*.go`, `symbols.go`) decoupled from JSON-RPC transport.
- **`gopls` virtual-Go proxy (`internal/lsp/gopls/`)**:
  - On document open/update, `generate*.go` emits virtual Go code + a bidirectional `SourceMap` (`mapping.go`) from the `.gsx` AST and syncs it to a background `gopls` subprocess (`proxy*.go`).
  - Position translation in `mapping.go` must remain exact on both UTF-16/column and line boundaries whenever virtual Go codegen changes.
- **Schema sync (`internal/lsp/schema/`)**: Keep `schema.go`, `keywords.go`, and `tailwind.go` aligned with `internal/tuigen/analyzer.go` and `internal/tailwind/`.
- **Stdio safety (`internal/lsp/log/`)**: `stdout` carries JSON-RPC messages—never print debug text to `stdout`; use structured logging in `internal/lsp/log/log.go` (`tui lsp --log FILE`).
