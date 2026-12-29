### Changed

- Cache Arial-measured SVG export layouts with single-pass font-variable replacement, pre-grow drawing op buffers and avoid save/restore around unrotated haloed labels in diagram painting, slab-allocate multi-line selectable labels, trim static view mount overhead, and migrate the formula Web Worker wire codec from hand-rolled binary serialization to `github.com/segmentio/encoding/json` (by @houko).
