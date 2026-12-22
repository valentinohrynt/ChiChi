# ChiChi brand identity assets

**Connect conversations. Simplify workflows.**

ChiChi is a self-hosted messaging integration platform that connects conversations and simplifies workflows through secure APIs and webhooks.

This directory is the canonical home of the ChiChi visual identity. It contains production-ready SVG lockups, colour and typography guidance, app/favicon/social assets, and the semantic implementation notes used by the application.

## Assets

- **Logo variants:** `chichi-horizontal*.svg`, `chichi-stacked*.svg`, `chichi-symbol*.svg` — full colour, dark-surface, and monochrome ink/white versions.
- **Small-size marks:** `chichi-symbol-small*.svg` and `chichi-favicon.svg` — thicker rings without the central node for use below 48 px.
- **App and social:** `chichi-app-icon.svg`, `chichi-social-preview.svg`, `chichi-social-preview.png` (1280 × 640).
- **Palette:** `brand-palette.svg` and [brand-colors.md](brand-colors.md).
- **Usage rules:** [logo-usage.md](logo-usage.md).

## Design summary

- **Symbol:** two linked C forms facing each other, with a central connection node — not a speech bubble or mascot.
- **Palette:** ChiChi Teal `#00A896`, Deep Ink `#0A1A2F`, Signal Lime `#B8F35C`, Link Cobalt `#2557D6`, with verified light/dark semantic surfaces and status colours.
- **Typography:** Montserrat Variable for display, headings and wordmark; Inter Variable for body, UI, navigation, buttons, labels and metadata. Both are bundled locally.
- **Shape:** 8 px controls, 12 px cards, 20 px panels; 4 px spacing base; 2 px icon stroke on a 24 px grid with one teal detail per icon.

## Runtime deployment

The application serves generated copies from `public/`:

| Public path | Source / purpose |
|---|---|
| `/favicon.svg`, `/favicon.ico` | Small-size favicon from `chichi-favicon.svg` |
| `/apple-touch-icon.png`, `/icons/icon-192.png`, `/icons/icon-512.png`, `/icons/icon-maskable-512.png` | Raster app icons rendered from `chichi-app-icon.svg` |
| `/manifest.json` | PWA metadata and icon set |
| `/brand/chichi-social-preview.png` | Open Graph / Twitter preview image |
| `/brand/chichi-icon.svg`, `/brand/chichi-app-icon.svg` | Deep Ink app icon tile |
| `/brand/chichi-horizontal*.svg`, `/brand/chichi-symbol*.svg` | Runtime SVG copies used by static pages and documentation |

The Inertia layout loads metadata from `resources/views/app.html` and the React brand component lives at `resources/js/components/Brand.tsx`. Semantic tokens are defined in `resources/css/app.css`; see [brand-colors.md](brand-colors.md) for the full token map.

## Source fidelity

Geometry, colour values, type hierarchy, corner radii, icon treatment and application examples follow the official **ChiChi Brand Identity** guidelines. The wordmark and preview text are outlined from Montserrat and Inter so the assets render identically without requiring local fonts.
