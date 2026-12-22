# ChiChi logo usage

## The mark

The ChiChi symbol is two linked **C** forms facing each other, joined where they meet by a central connection node. The node represents a message passing through a connection. The mark is diagrammatic: it is **not** a speech bubble, mascot or letter inside a chat icon.

- The left C is ChiChi Teal `#00A896`; the right C is Deep Ink `#0A1A2F` on light surfaces or white `#FFFFFF` on dark surfaces; the node is Signal Lime `#B8F35C`.
- The wordmark is **ChiChi** in Montserrat Bold (700), converted to outlines so no font substitution or retyping can occur.
- Canonical symbol aspect ratio is `164.73 : 120` (about `1.37 : 1`).
- Below **48 px** (favicon, compact icon, small avatar), use the **small-size symbol**: the rings thicken and the central node is removed so the linked C forms stay legible at 16–32 px.

## Clear space

Keep a margin equal to **half the symbol's height** on every side of the logo lockup. Nothing — text, nearby icons, borders, or card edges — enters that space. The SVG assets are cropped tightly to the artwork to keep their viewBox clean, so implement clear space in the layout (padding, gap or container margin).

## Minimum sizes

| Lockup | Minimum width | Notes |
|---|---|---|
| Symbol | 16 px | Use the small-size symbol below 48 px |
| Horizontal logo | 96 px wide | Symbol + wordmark in one line |
| Stacked logo | 72 px wide | Symbol above wordmark |
| Small-size symbol | 16 px | Thicker rings, no central node |

## Choosing a variant

| Background | Symbol / lockup |
|---|---|
| White `#FFFFFF`, background `#F4F7F9`, light surfaces | `chichi-*` full colour (`#00A896` + `#0A1A2F` + `#B8F35C`) |
| Deep Ink `#0A1A2F` and dark UI surfaces | `chichi-*-on-dark` (teal + white + lime) |
| Single-colour print or one-colour UI on light | `chichi-*-mono-ink` (all Deep Ink) |
| Single-colour print or one-colour UI on dark | `chichi-*-mono-white` (all white) |

Full-colour logos work on white, `#F4F7F9` and Deep Ink surfaces when the correct light/dark variant is used. On photography or low-contrast backgrounds, place the logo on a solid surface or use a monochrome variant that meets contrast requirements. Never place low-contrast colours together (for example white on ChiChi Teal or Signal Lime on white).

## Asset map (`assets/branding/`)

| File | Description |
|---|---|
| `chichi-horizontal.svg` | Full-colour horizontal logo for light surfaces |
| `chichi-horizontal-on-dark.svg` | Full-colour horizontal logo for dark surfaces |
| `chichi-horizontal-mono-ink.svg` | One-colour Deep Ink horizontal logo |
| `chichi-horizontal-mono-white.svg` | One-colour white horizontal logo |
| `chichi-stacked.svg` | Full-colour stacked logo for light surfaces |
| `chichi-stacked-on-dark.svg` | Full-colour stacked logo for dark surfaces |
| `chichi-stacked-mono-ink.svg` | One-colour Deep Ink stacked logo |
| `chichi-stacked-mono-white.svg` | One-colour white stacked logo |
| `chichi-symbol.svg` | Full-colour symbol for light surfaces |
| `chichi-symbol-on-dark.svg` | Full-colour symbol for dark surfaces |
| `chichi-symbol-mono-ink.svg` | One-colour Deep Ink symbol |
| `chichi-symbol-mono-white.svg` | One-colour white symbol |
| `chichi-symbol-small.svg` | Small-size symbol, light surfaces (below 48 px) |
| `chichi-symbol-small-on-dark.svg` | Small-size symbol, dark surfaces |
| `chichi-symbol-small-mono-ink.svg` | Small-size one-colour Deep Ink symbol |
| `chichi-symbol-small-mono-white.svg` | Small-size one-colour white symbol |
| `chichi-favicon.svg` | Transparent small-size favicon; right C adapts to browser dark mode |
| `chichi-app-icon.svg` | Full-bleed Deep Ink app icon tile with dark-surface symbol |
| `chichi-social-preview.svg` / `.png` | 1280 × 640 social/repository preview |
| `brand-palette.svg` | Visual colour reference |
| `brand-colors.md` | Palette, contrast and semantic token reference |
| `logo-usage.md` | This usage guide |

Runtime copies used by the application live under `public/`: `/favicon.svg`, `/favicon.ico`, `/apple-touch-icon.png`, `/icons/icon-192.png`, `/icons/icon-512.png`, `/icons/icon-maskable-512.png`, `/manifest.json`, and `/brand/*`.

## In-app usage

The React component `resources/js/components/Brand.tsx` renders the exact same geometry and outlined wordmark as the SVG files, so app chrome never depends on an image request or font loading:

```tsx
import { BrandLogo } from '../components/Brand';

<BrandLogo variant="horizontal" tone="on-dark" />   // sidebar
<BrandLogo variant="symbol" small tone="auto" />    // mobile header / compact mark
<BrandLogo variant="stacked" />                     // setup and error screens
```

- `tone="auto"` resolves to Deep Ink/Signal Lime on light surfaces and white/Signal Lime on dark surfaces.
- `tone="on-dark"` is for marks placed on Deep Ink (for example the persistent dark sidebar), regardless of the page theme.
- `small` renders the thicker rings without the node.
- Use `decorative` when an adjacent visible text label already names ChiChi; otherwise the component supplies an accessible `ChiChi` label.

## Do and do not

**Do**

- Use the supplied SVG assets or the `BrandLogo` component at their native proportions.
- Give the mark half a symbol height of clear space on all sides.
- Use the small-size symbol below 48 px and the full-colour symbol for app icon tiles.
- Pair Signal Lime / ChiChi Teal with Deep Ink text and keep status indicators labelled.

**Do not**

- Stretch, squash, rotate, outline, shadow, or add gradients/effects to the mark or wordmark.
- Retype the wordmark in a different font, change its casing, or replace it with plain text inside a lockup.
- Use low-contrast colour combinations, such as white text on ChiChi Teal, teal text on white at small sizes, or lime text on light surfaces.
- Use a speech bubble, robot, mascot or chat-bubble cliché in place of the linked-C symbol.
- Use Signal Lime as a large background or general body text colour.
- Claim affiliation with WhatsApp, Meta, Instagram, Telegram or other third-party messaging providers in ChiChi brand materials. Channel logos remain third-party marks and are not part of the ChiChi identity.
