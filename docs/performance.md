# Performance

Absolute floors, because no pure-Go engine does this to compare against. Measured with `testing.B -benchmem` on a bench-class run on 5 December 2026, for 1.0.0, and not repeated since (the whole machine, load 1.9 before and at most 2.4 during), after a correctness run of the same tree: AMD Ryzen 9 7950X3D (16 cores, 32 threads, `GOMAXPROCS` 24), 124 GB, go1.26.8 linux/amd64, `-count 3`; the ranges are the three runs.

| Row | Floor | Result |
|---|---|---|
| 1,000-node UI, hover restyle, text change, or subtree relayout, with display-list update (frame loop) | ≤ 1 ms, 0 B | 341–367 µs, 0 B, 0 allocs |
| The same on the layout tree alone (hover / text / subtree) | ≤ 1 ms, 0 B | 37 / 25 / 38–39 µs, 0 B |
| The same through an onehtml document edit (hover / text / subtree) | ≤ 1 ms | 114–118 / 64–65 / 108–117 µs (bytes are onehtml's snapshot copy: 98–120 KB) |
| 1,000 elements animating transform and opacity, one frame | ≤ 1.5 ms, 0 B | 832–845 µs, 0 B |
| 1,000-node UI: load and full layout | ≤ 20 ms | 6.2–6.4 ms |
| 1,000-node UI to pixels, 1280×800, one `render.HTML` call | ≤ 20 ms | 9.5–10.5 ms (rasterizing alone 3.7–4.2 ms) |
| Event dispatch to one listener | ≤ 1 µs | 328–344 ns |
| 50-page report: paginate | ≤ 100 ms | 8.6–9.4 ms |
| 10,000-row table: load and layout | ≤ 1.5 s | 0.55–0.58 s |
| 10,000-row table: one-cell edit relayout | ≤ 10 ms | 5.6–5.9 ms |

PDF output, for information (no floor): an invoice page 4.4–5.0 ms; a 50-page report 130–134 ms; a 10,000-row table 0.90–0.91 s.
