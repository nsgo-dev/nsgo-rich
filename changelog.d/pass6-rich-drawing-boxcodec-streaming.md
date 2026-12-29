### Changed

- Cache immutable per-theme diagram `core.Drawing` recordings in `compiledScene` after repeated paints (replayed via `Drawing.AppendDrawing` without re-allocating line dashes or re-running the painter, while avoiding extra allocations on one-shot streaming paints), use `locales.Diagram(cx)` for untitled static diagrams, reuse parsed `*untie.Expr` across lazy formula clipboard builds, slab-allocate system-text runs, skip unused worker/local allocations in `formula/text.go`, and compact `formula/boxcodec.go` JSON wire DTOs with pooled scratch buffers (by @houko).
