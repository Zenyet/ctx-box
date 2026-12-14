# Design Tokens & Component Recipes (v2: Smoked Quartz & Frosted Silver)

Reference CSS custom properties, optical frost utilities, and React + Tailwind + CVA component patterns for **Frosted Solid Glass v2**.

## 1. Dual-Mode Optical Tokens (`globals.css`)

`:root` defines **Frosted Silver** (Light Mode). `.dark` defines **Smoked Quartz** (Dark Mode). Notice the translucent alpha channels, ultra-light hairline seams, and whisper-soft wafer shadows.

```css
:root {
  /* Chassis & Translucent Frost Layers (Light - Frosted Silver) */
  --bg-canvas: 220 16% 94.5%;                 /* #EEF0F4 - Soft silver-mist chassis (not pure #FFF) */
  --glass-panel-bg: rgba(255, 255, 255, 0.68);
  --glass-popover-bg: rgba(255, 255, 255, 0.78);
  --glass-veil: linear-gradient(
    165deg,
    rgba(255, 255, 255, 0.62) 0%,
    rgba(255, 255, 255, 0.18) 55%,
    rgba(240, 244, 250, 0.28) 100%
  );

  /* Wafer & Gentle Optical Well Surfaces */
  --bg-well: rgba(15, 23, 42, 0.042);         /* Featherlight recessed tint */
  --bg-wafer: rgba(255, 255, 255, 0.76);      /* Raised 0.4mm ceramic wafer */
  --bg-wafer-hover: rgba(255, 255, 255, 0.92);
  --bg-wafer-active: rgba(255, 255, 255, 0.88);
  --bg-card: rgba(255, 255, 255, 0.82);       /* Settings card surface; no accent wash */
  --bg-ghost-hover: rgba(15, 23, 42, 0.038);

  /* Etched Typography (Light) */
  --fg-primary: 222 26% 12%;                  /* #171C26 */
  --fg-secondary: 220 11% 42%;                /* #5F6777 */
  --fg-muted: 220 9% 58%;                     /* #8A92A1 */

  /* Grazing Hairlines & Sub-Pixel Catchlights (Light) */
  --rim-hairline: rgba(15, 23, 42, 0.055);
  --rim-hairline-hover: rgba(15, 23, 42, 0.09);
  --rim-well: rgba(15, 23, 42, 0.05);
  --rim-grazing-gradient: linear-gradient(
    170deg,
    rgba(255, 255, 255, 0.92) 0%,
    rgba(15, 23, 42, 0.05) 48%,
    rgba(15, 23, 42, 0.08) 100%
  );

  /* Accent Indicator */
  --accent-led: 215 86% 52%;                  /* #1D74EC */
  --grain-opacity: 0.018;

  /* Restrained Shadow Stack (Anti-Neumorphic) */
  --shadow-frost-panel:
    inset 0 0.5px 0 0 rgba(255, 255, 255, 0.9),
    0 1px 2px rgba(15, 23, 42, 0.03),
    0 18px 42px -12px rgba(15, 23, 42, 0.08);

  --shadow-wafer:
    inset 0 0.5px 0 0 rgba(255, 255, 255, 0.95),
    0 1px 2px rgba(15, 23, 42, 0.045);

  --shadow-wafer-pressed:
    inset 0 1px 1.5px rgba(15, 23, 42, 0.06);

  --shadow-optical-well:
    inset 0 1px 2px rgba(15, 23, 42, 0.045),
    0 0.5px 0 rgba(255, 255, 255, 0.75);
}

.dark,
[data-theme="dark"] {
  /* Chassis & Translucent Frost Layers (Dark - Smoked Quartz) */
  --bg-canvas: 225 18% 5%;                    /* #0A0C10 - Deep obsidian base */
  --glass-panel-bg: rgba(18, 21, 28, 0.64);   /* True translucent smoked frost */
  --glass-popover-bg: rgba(22, 26, 35, 0.74);
  --glass-veil: linear-gradient(
    165deg,
    rgba(255, 255, 255, 0.065) 0%,
    rgba(255, 255, 255, 0.015) 48%,
    rgba(255, 255, 255, 0.00) 100%
  );

  /* Wafer & Gentle Optical Well Surfaces */
  --bg-well: rgba(0, 0, 0, 0.24);             /* Soft smoked recess, never pitch black */
  --bg-wafer: rgba(255, 255, 255, 0.06);      /* Featherlight translucent wafer */
  --bg-wafer-hover: rgba(255, 255, 255, 0.095);
  --bg-wafer-active: rgba(255, 255, 255, 0.08);
  --bg-card: rgba(18, 21, 28, 0.64);          /* Settings card surface; neutral frost, never accent-tinted */
  --bg-ghost-hover: rgba(255, 255, 255, 0.04);

  /* Etched Typography (Dark) */
  --fg-primary: 220 20% 94.5%;                /* #EEF1F6 */
  --fg-secondary: 220 10% 63%;                /* #969DAA */
  --fg-muted: 220 9% 44%;                     /* #666C7A */

  /* Grazing Hairlines & Sub-Pixel Catchlights (Dark) */
  --rim-hairline: rgba(255, 255, 255, 0.048);
  --rim-hairline-hover: rgba(255, 255, 255, 0.085);
  --rim-well: rgba(255, 255, 255, 0.035);
  --rim-grazing-gradient: linear-gradient(
    170deg,
    rgba(255, 255, 255, 0.18) 0%,
    rgba(255, 255, 255, 0.05) 38%,
    rgba(255, 255, 255, 0.015) 100%
  );

  /* Accent Indicator */
  --accent-led: 215 92% 64%;                  /* #4F93F9 */
  --grain-opacity: 0.02;

  /* Restrained Shadow Stack (Dark) */
  --shadow-frost-panel:
    inset 0 0.5px 0 0 rgba(255, 255, 255, 0.12),
    0 2px 6px rgba(0, 0, 0, 0.24),
    0 22px 48px -12px rgba(0, 0, 0, 0.48);

  --shadow-wafer:
    inset 0 0.5px 0 0 rgba(255, 255, 255, 0.11),
    0 1px 2px rgba(0, 0, 0, 0.22);

  --shadow-wafer-pressed:
    inset 0 1px 2px rgba(0, 0, 0, 0.28);

  --shadow-optical-well:
    inset 0 1px 2px rgba(0, 0, 0, 0.22),
    0 0.5px 0 rgba(255, 255, 255, 0.04);
}
```

## 2. Optical Frost & Grazing Hairline Utilities

```css
/* 1. Primary Frosted Solid Glass Panel */
.surface-frosted-glass {
  position: relative;
  background-color: var(--glass-panel-bg);
  background-image: var(--glass-veil);
  backdrop-filter: blur(40px) saturate(185%);
  -webkit-backdrop-filter: blur(40px) saturate(185%);
  box-shadow: var(--shadow-frost-panel);
}

/* 2. Whisper-Thin 170deg Grazing Metallic Rim (No solid 1px box border) */
.grazing-rim {
  position: relative;
}
.grazing-rim::before {
  content: "";
  position: absolute;
  inset: 0;
  border-radius: inherit;
  padding: 1px;
  background: var(--rim-grazing-gradient);
  -webkit-mask:
    linear-gradient(#000 0 0) content-box,
    linear-gradient(#000 0 0);
  -webkit-mask-composite: xor;
  mask-composite: exclude;
  pointer-events: none;
}

/* 3. Subtle Optical Grain (Anti-banding only) */
.optical-grain::after {
  content: "";
  position: absolute;
  inset: 0;
  border-radius: inherit;
  opacity: var(--grain-opacity);
  mix-blend-mode: overlay;
  pointer-events: none;
  background-image: url("data:image/svg+xml,%3Csvg viewBox='0 0 200 200' xmlns='http://www.w3.org/2000/svg'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.85' numOctaves='3' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E");
}

/* 4. Gentle Optical Well (Search bars, Segmented tracks) */
.surface-optical-well {
  background-color: var(--bg-well);
  border: 1px solid var(--rim-well);
  box-shadow: var(--shadow-optical-well);
}

/* 5. Settings Card (the standard bordered box) */
.surface-card {
  background-color: var(--bg-card);
  background-image: var(--glass-veil);
  border-radius: 12px;
  box-shadow: var(--shadow-wafer);
}

/* 6. Icon Tile Selector (settings choices, view filters, sidebar rail) */
.tile-selector {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
}
.tile-selector--rail {
  flex-direction: column;
  flex-wrap: nowrap;
}
.tile {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  inline-size: 2.625rem; /* 42px: settings; use 2.75rem (44px) for a rail */
  block-size: 2.625rem;
  border-radius: calc(2.625rem / 4);
  border: 1px solid transparent;
  background: color-mix(in srgb, var(--bg-wafer) 50%, transparent);
  transition: background-color 120ms cubic-bezier(0.2, 0, 0, 1),
    border-color 120ms cubic-bezier(0.2, 0, 0, 1);
  cursor: pointer;
}
.tile:hover {
  background: var(--bg-ghost-hover);
  border-color: var(--rim-hairline);
}
.tile[aria-pressed="true"],
.tile[aria-selected="true"] {
  background: var(--bg-wafer-active);
  border-color: var(--rim-hairline);
  box-shadow: inset 0 0.5px 0 rgba(255, 255, 255, 0.12);
}
.tile > img,
.tile > svg {
  inline-size: 58%;
  block-size: 58%;
}
.tile--sm {
  inline-size: 1.75rem; /* 28px: filter bars */
  block-size: 1.75rem;
}
```

The Settings card is the one surface for every bordered card/box: prompts, message cards, and section cards. It uses a neutral `165deg` frost-veil gradient and a grazing rim (`.grazing-rim`), never an accent tint. Inputs, segmented tracks, pills, and buttons keep their own well/wafer materials.

The icon tile is the recurring choice control: app icons in Settings, line glyphs in filter bars, and agent logos in the sidebar rail. Give every tile a `title` tooltip and an `aria-label`—the icon carries the meaning, so the label never shows as text.

## 3. React + Tailwind CSS + CVA Component Patterns

### Wafer Button (`wafer-button.tsx`)

Featherlight wafer button with `0.5px` top catchlight, ultra-subtle hairline, and crisp `0.5px` press compression.

```tsx
import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";

export const waferButtonVariants = cva(
  [
    "relative inline-flex items-center justify-center gap-2 select-none",
    "font-medium tracking-[-0.01em] tabular-nums",
    "transition-[transform,background-color,box-shadow,border-color] duration-120 ease-[cubic-bezier(0.2,0,0,1)]",
    "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[hsl(var(--accent-led)/0.25)]",
    "disabled:opacity-40 disabled:pointer-events-none",
    "active:translate-y-[0.5px]",
  ].join(" "),
  {
    variants: {
      variant: {
        wafer: [
          "text-[hsl(var(--fg-primary))]",
          "bg-[color:var(--bg-wafer)] hover:bg-[color:var(--bg-wafer-hover)]",
          "border border-[color:var(--rim-hairline)] hover:border-[color:var(--rim-hairline-hover)]",
          "shadow-[var(--shadow-wafer)] active:shadow-[var(--shadow-wafer-pressed)]",
        ].join(" "),
        primaryTint: [
          "text-white",
          "bg-[hsl(var(--accent-led)/0.88)] hover:bg-[hsl(var(--accent-led)/0.96)]",
          "border border-white/15",
          "shadow-[inset_0_0.5px_0_rgba(255,255,255,0.35),0_2px_8px_-2px_hsl(var(--accent-led)/0.32)]",
          "active:shadow-[inset_0_1px_2px_rgba(0,0,0,0.25)]",
        ].join(" "),
        ghost: [
          "text-[hsl(var(--fg-secondary))] hover:text-[hsl(var(--fg-primary))]",
          "bg-transparent hover:bg-[color:var(--bg-ghost-hover)]",
          "border border-transparent",
        ].join(" "),
      },
      size: {
        sm: "h-7.5 px-2.5 text-xs rounded-[8px]",
        md: "h-8.5 px-3.5 text-[13px] rounded-[9px]",
        lg: "h-10 px-4.5 text-sm rounded-[11px]",
      },
    },
    defaultVariants: {
      variant: "wafer",
      size: "md",
    },
  }
);
```

### Stripe-Free Command / Navigation Row (`command-row.tsx`)

Zero `border-l-2` or accent bars. Selection is communicated strictly via translucent wafer fill and `0.5px` top catchlight.

```tsx
export function CommandRow({
  active,
  children,
  shortcut,
}: {
  active?: boolean;
  children: React.ReactNode;
  shortcut?: string;
}) {
  return (
    <button
      type="button"
      data-active={active || undefined}
      className={[
        "flex w-full items-center justify-between gap-3 rounded-[9px] px-3 py-2 text-[13px] transition-colors duration-120",
        active
          ? "bg-[color:var(--bg-wafer-active)] text-[hsl(var(--fg-primary))] font-medium border border-[color:var(--rim-hairline)] shadow-[var(--shadow-wafer)]"
          : "border border-transparent text-[hsl(var(--fg-secondary))] hover:text-[hsl(var(--fg-primary))] hover:bg-[color:var(--bg-ghost-hover)]",
      ].join(" ")}
    >
      <span className="truncate">{children}</span>
      {shortcut && (
        <kbd className="inline-flex h-5 min-w-[20px] items-center justify-center rounded-[5px] bg-[color:var(--bg-wafer)] px-1.5 font-mono text-[11px] text-[hsl(var(--fg-muted))] border border-[color:var(--rim-hairline)] shadow-[inset_0_0.5px_0_rgba(255,255,255,0.1)] tabular-nums">
          {shortcut}
        </kbd>
      )}
    </button>
  );
}
```

### Concentric Wafer Segmented Control

- **Outer Well (`10px` radius, `3px` padding)**: `p-[3px] rounded-[10px] surface-optical-well inline-flex items-center gap-0.5`
- **Active Wafer Pill (`7px` concentric radius)**: `rounded-[7px] bg-[color:var(--bg-wafer-active)] text-[hsl(var(--fg-primary))] border border-[color:var(--rim-hairline)] shadow-[var(--shadow-wafer)]`
- **Inactive Item**: `rounded-[7px] border border-transparent text-[hsl(var(--fg-secondary))] hover:text-[hsl(var(--fg-primary))]`
