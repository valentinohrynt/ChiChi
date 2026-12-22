# ChiChi brand colours

**Tagline:** Connect conversations. Simplify workflows.

**Product description:** ChiChi is a self-hosted messaging integration platform that connects conversations and simplifies workflows through secure APIs and webhooks.

## Core palette

| Colour | Hex | Role | Usage |
|---|---|---|---|
| ChiChi Teal | `#00A896` | Primary brand | Symbol left C, primary buttons, active indicators, selected accents, focus highlights on brand graphics |
| Deep Ink | `#0A1A2F` | Secondary brand, dark surfaces | Symbol right C on light surfaces, navigation panel, headings, primary text, dark panels |
| Signal Lime | `#B8F35C` | Accent, highlights | Connection node, active highlight, progress/success highlight, selection background |
| Link Cobalt | `#2557D6` | Links, information | Focus rings, informational accents, pending/info chart segments |
| Main background | `#F4F7F9` | Application background | Page and shell background on light surfaces |
| Surface | `#FFFFFF` | Cards and controls | Cards, panels, inputs, primary surface on light |
| Surface alt | `#E8EEF2` | Secondary surface | Nested surfaces, table headers, code blocks, inactive tracks |
| Border | `#D5DEE6` | Structural borders | Card borders, dividers, table rules on light surfaces |
| Text secondary | `#4A5B6E` | Secondary text | Helper text, metadata, labels, captions on light surfaces |
| Text primary | `#0A1A2F` | Primary text | Body copy, headings, values on light surfaces |
| Success | `#0B7A3E` | Positive status | Delivered/sent/complete states, paired with text or an icon |
| Warning | `#9A5B00` | Caution status | Pending/retrying states, paired with text or an icon |
| Error | `#D92D20` | Error status | Failed/rejected states, paired with text or an icon |
| Deep Teal | `#00756B` | Text links on light | Inline links and teal icon details on light surfaces |

## Contrast and accessibility

- **Primary buttons:** ChiChi Teal `#00A896` background with Deep Ink `#0A1A2F` text and icons (5.86:1). Do **not** set white text on ChiChi Teal; it only reaches 2.98:1.
- **Dark surfaces:** White or `#F4F7F9` text on Deep Ink `#0A1A2F` reaches 17.5:1. Secondary text `#D5DEE6` reaches 12.8:1.
- **Signal Lime:** Use with Deep Ink text (13.33:1) or as a fill/highlight only. Never use Signal Lime for small body text on white or on light surfaces.
- **Teal text on light:** Use Deep Teal `#00756B` for text and inline links on white/light backgrounds (5.59:1 on white, 5.20:1 on `#F4F7F9`). Reserve `#00A896` for fills, marks and larger accents.
- **Cobalt:** Link Cobalt `#2557D6` passes 6.15:1 with white or on white and is used for focus rings and information accents.
- **Status colours:** Always pair colour with a text label, icon or pattern. Never communicate status by colour alone.
- **Control boundaries:** The official `#D5DEE6` border is for card and layout separation. For form field and secondary control outlines, the app derives a darker semantic token (`--cc-input-border`, `#7B8EA1` in light mode) to maintain at least 3:1 non-text contrast. This is an accessibility derivative, not a new brand colour.
- **Dark mode:** The same palette is expressed as Deep Ink panels with lifted blue-ink surfaces (`#0D2036`, `#10263E`, `#16304C`) and lighter derived borders for legibility. Teal remains `#00A896`; lime remains `#B8F35C`.

## Semantic tokens

All interface colour is consumed through CSS custom properties in `resources/css/app.css`. Use these tokens instead of hard-coded hex values.

| Semantic token | Light | Dark |
|---|---|---|
| `--cc-bg` | `#F4F7F9` | `#07121F` |
| `--cc-panel` | `#FFFFFF` | `#0A1A2F` |
| `--cc-card` | `#FFFFFF` | `#0D2036` |
| `--cc-surface` | `#FFFFFF` | `#10263E` |
| `--cc-surface-2` | `#E8EEF2` | `#16304C` |
| `--cc-border` / `--cc-card-border` | `#D5DEE6` | `#213A55` / `#1D3551` |
| `--cc-input-border` / `--cc-border-strong` | `#7B8EA1` | `#6F8AA5` |
| `--cc-text` | `#0A1A2F` | `#F4F7F9` |
| `--cc-text-soft` | `#253B53` | `#D5DEE6` |
| `--cc-muted` | `#4A5B6E` | `#9FB0C2` |
| `--cc-accent` / `--cc-accent-text` | `#00A896` / `#0A1A2F` | `#00A896` / `#0A1A2F` |
| `--cc-link` | `#00756B` | `#6FE3D3` |
| `--cc-focus` | `#2557D6` | `#8AB4FF` |
| `--cc-pill-good-*` | `#E6F4EC` / `#0B7A3E` | `#0C3625` / `#7BE0A4` |
| `--cc-pill-wait-*` | `#FFF4E0` / `#9A5B00` | `#3D2E10` / `#F6C96B` |
| `--cc-pill-bad-*` | `#FFF7F6` / `#D92D20` | `#3E1719` / `#FF9C93` |
| `--cc-sidebar-bg` | `#0A1A2F` | `#0A1A2F` |
| `--cc-sidebar-active` | `#123A4A` | `#153D4F` |

### Brand tokens

```css
--cc-brand-teal: #00a896;
--cc-brand-ink: #0a1a2f;
--cc-brand-lime: #b8f35c;
--cc-brand-cobalt: #2557d6;
--cc-brand-deep-teal: #00756b;
```

Use `var(--cc-brand-teal)`, `var(--cc-brand-ink)`, `var(--cc-brand-lime)` and related tokens for brand marks. The `BrandLogo` component maps these to logotype fills automatically; use `tone="on-dark"` on dark surfaces, `tone="mono-ink"` / `tone="mono-white"` for single-colour production.

## Derived neutral scale

When an official neutral is not specified for UI borders/states, derive it from Deep Ink and the official palette:

- Light control border: `#7B8EA1` (3.37:1 on white)
- Light input/placeholder text: `#4A5B6E` (6.97:1 on white)
- Dark control border: `#6F8AA5` (4.58:1 on `#0D2036`)
- Dark secondary text: `#9FB0C2` (7.41:1 on `#0D2036`)
- Dark surface steps: `#07121F` → `#0A1A2F` → `#0D2036` → `#10263E` → `#16304C`

## Type and spacing

- **Display / headings / wordmark:** Montserrat Variable, weights 600–700. Page headings use 700; card and section headings use 600.
- **Body / UI / navigation / buttons / labels / metadata:** Inter Variable, weights 400, 500 and 600.
- **Radii:** 8 px controls, 12 px cards, 20 px panels; status pills and avatars stay fully rounded.
- **Spacing:** 4 px base — use 8, 16, 24, 32 and 48 px steps; group tightly, separate generously.
- **Icons:** 24 px grid, 2 px stroke, rounded caps and joins, one teal detail per icon.

The font families are bundled locally through `@fontsource-variable/montserrat` and `@fontsource-variable/inter`; no external font request is made at runtime.
