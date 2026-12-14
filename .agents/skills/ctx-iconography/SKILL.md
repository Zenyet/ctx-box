---
name: ctx-iconography
description: Draw, add, or replace icons and agent logos in ctx-box. Use for any UI work that needs an icon, hover motion, or brand mark; keeps the 16×16 line set, currentColor SVGs, and the 140 ms hover grammar consistent with the Frosted Solid Glass design language.
---

# ctx-box iconography

All icons are native `ui.SVG` values parsed once, tinted with `currentColor`, and drawn with `ui.Icon`. Views must not inline SVG or use emoji, icon fonts, or text glyphs as a substitute.

## Where icons live

- `icons.go` — the single registry:
  - `iconSearch`, `iconClose`, `iconChevron`, … are the 16×16 line icons.
  - `brandIcons` loads `resources/brand/*.svg` through `//go:embed`.
  - `agentLogo(kind)` returns an agent's brand mark, or nil for a monogram fallback.
  - `hoverProgress(e, key, on)` is the shared 140 ms hover amount.
- `theme.go` — `agentColor(kind)` holds the theme-tuned brand color, and `badge(c, s, kind, small)` places the mark or monogram on the wafer plate.
- `resources/brand/` — one SVG per agent. Keep the native viewBox; monochrome marks use `currentColor` and are tinted by `agentColor`; a multicolor mark such as OMP's π keeps its own gradient.

To add an icon, add a `var` in `icons.go`; never construct the same SVG twice in a view.

## Drawing rules

- Canvas: `16×16` for line icons; a filled special mark such as the Phosphor refresh or OMP's π keeps its native viewBox and fill. Brand marks may be larger than 16.
- Stroke: `currentColor`, width `1.3` (quiet) or `1.4` (ui marks), `stroke-linecap="round"`, `stroke-linejoin="round"`.
- Fill: `none` for line icons. Filled special marks and brand logos are the only filled glyphs.
- Geometry: snap to a 1px optical grid; leave at least `1.5` units of padding; use one shape for one meaning.
- At 12–15 px, remove detail rather than shrinking it: these are drawn on a 2× retina raster.
- Status is a `6 px` LED dot (`led`), never a colored line icon. Brand marks are the only icons with their own color; accent stays for focus and prompt identity.

## Hover grammar

- Use `hoverProgress` on the element that owns the hover state; apply the returned 0–1 value to `Scale`, tint, or rotation. Never animate layout.
- Icon buttons: scale `1 + 0.10p`, tint `textSoft → text`.
- Agent logos: scale `1 + 0.06p` in rows, `1 + 0.04p` in the header.
- Refresh: `spinProgress`, one full 360° turn over 420 ms with `EaseInOut`, plus a slight scale. It is an affordance, not a loader; do not loop it.
- Duration is fixed by `hoverProgress` (140 ms, `EaseOut`); `spinProgress` is the one deliberate exception at 420 ms. Do not add bounce, glow, or looping animation.
- Stable identity is mandatory: pass a key that does not change between frames (`"nav/"+kind`, `"session/"+id`, `"icon/"+key`). A key built from hover state or frame data restarts the animation.

## Adding or replacing an agent logo

1. Put a normalized SVG in `resources/brand/<kind>.svg`. Monochrome marks use `currentColor`; multicolor marks keep their own fills and gradients. Remove backgrounds and hard-coded plate colors.
2. Register the file name in `loadBrandIcons`, add the `Agent*` kind to `agentLogo`, and give it a readable dark/light pair in `agentColor`.
3. Use `badge(c, s, kind, small)` wherever an agent is identified. Do not branch on the agent in a view.
4. Render both themes and the scan dialog, and check the mark still reads at 13 px.

## Accessibility and verification

- Every icon-only control needs `.Label(tip)` and `.Tooltip(tip)`, as `iconButton` does.
- Verify by rendering the actual surface: `ui.NewTesterWith(a.view, …)`, then write `tt.Image()` to a temporary PNG and inspect it. Run `go test ./...` and `go tool mygo vet .` after changing shared geometry.
- A brand mark is identification, not decoration: use its registered color, do not frame it with an accent stripe, and do not animate it continuously.
