### Changed

- Reuse unbounded natural layouts for fitting `Flowchart`/`State`/`ER`/`Class` diagrams, avoid throwaway stale-width reflows while streaming diagrams grow and throwaway width-0 layouts on fresh `TextView` diagram mounts, resolve one-shot diagram paints on the stack without compiling `compiledScene` slabs until repeated paints, write only active `core.DrawOp` fields in `formula.(*layout).drawBox`, and avoid value copies with early vertical pruning in `formula.nearestCaret` (by @houko).
