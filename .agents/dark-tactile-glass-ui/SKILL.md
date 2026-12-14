---
name: dark-tactile-glass-ui
description: Design and build restrained, optical-grade dual-mode UI components, pages, and design systems using Frosted Solid Glass + Wafer Tactile Surfaces + Grazing Metallic Hairlines (Smoked Quartz dark mode & Frosted Silver light mode). Use when the user asks to design or code dark-mode or adaptive light/dark interfaces, macOS-style floating utilities, command palettes, dashboards, or desktop-grade web apps in CSS, Tailwind CSS, React, or HTML.
---

# Frosted Solid Glass & Wafer Tactile UI (v2)

Implement a restrained, optical-grade **Frosted Solid Glass** design language combining translucent frosted glass (`Optical Frost`), featherlight physical wafers (`Wafer Tactile Surface`), and grazing directional catchlights (`Subtle Metallic Hairlines`).

Unlike heavy neumorphism or loud neon glassmorphism, v2 prioritizes **airy optical diffusion, sub-pixel rim delicacy, and whisper-quiet shadows** across two adaptive material palettes:

- **Dark Mode (Smoked Quartz)**: Translucent smoked quartz glass (`62%` to `72%` alpha), deep backdrop saturation/blur, `0.5px` grazing top-left catchlights, and low-weight ambient shadows.
- **Light Mode (Frosted Silver)**: Translucent frosted borosilicate glass (`66%` to `76%` alpha) over a cool silver-mist chassis, paired with delicate hairline micro-seams and pure white inner specular rims.

## When to Use

- Building or styling dark-mode or adaptive light/dark web apps, macOS-style floating utilities, command palettes, developer tools, or precision dashboards.
- Creating dual-theme design tokens (`:root` + `.dark`), Tailwind CSS themes, CSS custom properties, or React/CVA component libraries with refined optical frost.
- Replacing heavy borders, muddy neumorphic shadows, or flat SaaS styling with restrained desktop-grade glass and wafer controls.

## Steps

### 1. Prioritize Optical Frost Over Opaque Blocks

Let glass feel genuinely distinct from solid cards through real background diffusion and an angled frost veil rather than opaque paint fills.

- **Canvas (`z-0`)**:
  - *Dark*: Deep cool obsidian (`hsl(225 18% 5%)`), never pure `#000000`.
  - *Light*: Soft silver-mist (`hsl(220 16% 94.5%)`), never pure `#FFFFFF` so frosted white glass and specular rims stay legible.
- **Primary Frosted Glass (`z-1`)**: Keep base alpha genuinely translucent (`0.64` to `0.72` in dark; `0.68` to `0.76` in light) paired with strong optical diffusion (`backdrop-filter: blur(40px) saturate(185%)`) and a `165deg` subtle frost veil gradient.
- **Elevated Popovers (`z-2`)**: Slightly denser frost (`0.74` to `0.80` alpha) with `blur(48px) saturate(195%)` to preserve text legibility over busy content.
- **Subtle Micro-Grain**: Keep SVG `feTurbulence` noise whisper-quiet (`0.018` to `0.022` opacity) solely to eliminate gradient banding without looking gritty.

### 2. Replace Heavy Borders with Grazing Metallic Hairlines

Never wrap every card and button in uniform `1px` solid borders, which make interfaces look boxed-in and heavy.

- **Floating Glass Panels (`170deg` Grazing Rim Mask)**: Use a `1px` `mask-composite: exclude` gradient border angled at `170deg` where only the top-left grazing edge catches light (`rgba(255,255,255,0.18)` dark / `rgba(255,255,255,0.88)` light), tapering rapidly to near-transparent (`0.03` dark / `0.06` slate seam in light).
- **Controls & Wafers (`0.5px` Sub-Pixel Catchlight)**: Omit solid outer borders on secondary controls, or keep outer seams ultra-faint (`rgba(255,255,255,0.045)` dark / `rgba(15,23,42,0.06)` light). Rely on an inner `0.5px` top highlight (`inset 0 0.5px 0`) for crispness.

### 3. Use Restrained Wafer Tactility (Anti-Neumorphism)

Avoid thick extruded keycaps, heavy dual drop shadows, or deep dark-rimmed wells. Physicality should feel like `0.4mm` anodized wafers resting on frosted glass.

- **Wafer Controls**: Elevate buttons and active pills using a translucent tint shift (`rgba(255,255,255,0.065)` in dark; `rgba(255,255,255,0.82)` in light), a `0.5px` top catchlight, and a single low-opacity contact shadow (`0 1px 2px rgba(0,0,0,0.22)` dark / `0 1px 2px rgba(15,23,42,0.04)` light).
- **Gentle Optical Wells**: Style search inputs and segmented tracks as low-contrast optical recesses (`rgba(0,0,0,0.22)` in dark; `rgba(15,23,42,0.045)` in light) with a whisper-soft inner shadow (`inset 0 1px 2px rgba(0,0,0,0.18)` dark / `rgba(15,23,42,0.04)` light) and zero heavy dark border.
- **Micro-Press Feedback**: On `:active`, shift down by just `0.5px` (`translateY(0.5px)`) over `120ms cubic-bezier(0.2, 0, 0, 1)` and attenuate the top catchlight.

### 4. Reuse the Settings Card for Every Bordered Box

- **One Card Material**: Every bordered card/box uses the Settings card surface — a neutral `165deg` frost-veil gradient (`--glass-veil`) over translucent glass, `12px` radius, `14px` padding, a `170deg` grazing rim, and a `0.5px` top catchlight.
- **No Accent Washes**: Do not mix the accent into a card fill or put a blue/violet gradient across repeated prompt/message cards; at timeline scale it reads as a color cast. Accent stays on ticks, focus rings, and `5px` to `6px` status pips.
- **Controls Keep Their Material**: Inputs, segmented tracks, pills, and buttons keep their well/wafer materials; only card-like containers use the Settings card.

### 5. Strictly No Active Accent Stripes

Express selection through translucent wafer elevation and typography—never painted SaaS indicator bars.

- **Zero Accent Stripes**: NEVER add `border-l-2`, vertical colored pills, bottom underlines, or glowing neon borders on active sidebar items, command palette rows, or tabs.
- **Clean Wafer Selection**: Highlight active rows and tabs with a full-pill translucent wafer surface (`--bg-wafer-active`), `0.5px` top catchlight, concentric border radius (`outer_radius = inner_radius + padding`), and primary etched text (`--fg-primary`).

### 6. Typography & Restrained Indicator Pips

- **Etched Contrast**: Use `#EEF1F6` primary text in dark mode and `#161B26` in light mode; enforce `tabular-nums` on all counters, metrics, and `<kbd>` shortcuts.
- **Minimal Status Pips**: Keep 95% of the UI neutral. Limit accent colors to `5px` to `6px` status dots or subtle focus rings (`ring-2` at `20%` alpha).

### 7. Use Icon Tiles for Choices (Settings, Filters, Rails)

Selecting a value or a view is a row of icon tiles, never a name-on-its-own-row dropdown or a text-only tab row.

- **Tile**: one icon-only choice, a square from `28px` (filter bars) to `42–44px` (settings, sidebar), radius ≈ 25%, centering a brand/app image or a line glyph.
  - Resting: `--bg-wafer` at ~50% alpha with a transparent border.
  - Hover: `--bg-ghost-hover` + `--rim-hairline`.
  - Selected: `--bg-wafer-active` + `--rim-hairline` + `0.5px` inset catchlight; the glyph goes to `--fg-primary`, while an app mark keeps its own colors.
- **No visible labels**: the name lives in the tooltip and the accessibility label; the icon carries the meaning. App icons keep their own colors; line glyphs use `--fg-secondary`.
- **Layouts**: a horizontal `Wrap` for Settings choices and view filters; a vertical rail (`44px` tiles in a ~`72px` column) for the sidebar.

### 8. Load Recipes & Validate Output

Read `references/design-tokens-and-recipes.md` before writing CSS variables, Tailwind utilities, or React/CVA components.

Verify every implementation against this checklist:

1. Glass containers use true translucent frost (`0.62` to `0.78` alpha + `blur(36px+)` + `saturate(180%+)`), not opaque `0.92` solid blocks.
2. Borders never look heavy or wireframed: grazing gradient masks on panels, `0.5px` inset catchlights and `<= 0.06` alpha hairlines on controls.
3. Zero heavy neumorphism: no puffy multi-layer drop shadows or deep black-bordered sunken trenches.
4. Zero active accent stripes (`border-l-2`, side pills, or colored tab bars) anywhere in the UI.
5. Card-like bordered boxes share the Settings card material (neutral frost-veil gradient + grazing rim); no accent-tinted card fills.
6. Choices are icon tiles with a tooltip and an accessible label; no name-on-its-own-row dropdown, no text-only tab row.

## Gotchas

- **Over-Opaque Glass Trap**: Pushing alpha above `0.85` turns frosted glass into ordinary flat grey/white cards. Keep alpha in the `0.62` to `0.76` sweet spot and let high `backdrop-filter: blur(40px) saturate(185%)` maintain text legibility.
- **Heavy Neumorphic Shadows**: Never stack dark `0.7` opacity drop shadows or `inset 0 3px 6px` deep trenches on buttons and inputs. If a shadow draws attention to itself, cut its opacity in half.
- **Accent-Washed Timeline Trap**: Tinting every prompt card with the accent—even at 5%—turns a long dark timeline blue/violet and makes the gradient visible. Keep card fills on the neutral Settings card material and accents on marks, not fields.
- **1px Solid White Borders**: Even `1px solid rgba(255,255,255,0.14)` all around feels chalky and heavy when repeated across nested items. Let grazing top-left light (`170deg`) do the work and let bottom/right edges fade away.

## Icons

For icon SVG geometry, agent logos, and hover motion in this project, read `.agents/skills/ctx-iconography/SKILL.md` and add marks through `icons.go` rather than inline SVG.
