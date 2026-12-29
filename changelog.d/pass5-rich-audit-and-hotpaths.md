### Changed

- Precompile formula glyph paths and diagram scene paths into flat `core.DrawOp` slabs with pre-grown drawing buffers and direct path emission, replace reflection-based IR walks in formula system-text fallback with a zero-allocation `maxNodeID` scan, cache rendered light/dark SVG exports per layout and theme, trim static diagram view mount overhead with lazy measurer initialization, and migrate the watchOS memory probe from `encoding/json` to `github.com/segmentio/encoding/json` (by @houko).
