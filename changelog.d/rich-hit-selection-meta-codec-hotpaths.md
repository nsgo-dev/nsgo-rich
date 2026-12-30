### Changed

- Inline non-edge box and unrotated label hit-testing in `diagram.itemAt`, tighten `pathBoundsNear` and edge segment checks, and fix sub-benchmark goroutine ownership in `diagram/bench_test.go`.
- Compact `diagram.selectableLabel` by moving temporary reading-order sort keys onto the stack and sorting directly with Shell/insertion sort without `cmp.Compare` closure overhead.
- Defer `untie.Expr.Alt()` construction in `formula.(*Renderer).make` via a shared `cachedMeta` that releases the parsed `*untie.Expr` once both alt description and clipboard serialization complete.
- Prune vertical and horizontal caret search bounds in `formula.nearestCaret` once a zero-vertical-distance caret is found.
- Flatten `ItemNodes`, `ItemGlyphs`, and interned `FontIDs` arrays in `formula/boxcodec.go` to eliminate per-item JSON objects and duplicate font-ID string allocations on decode.
