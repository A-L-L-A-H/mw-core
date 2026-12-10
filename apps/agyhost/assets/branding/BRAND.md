# AGY Host Assistant — Brand System Specification

> This is the single source of truth for colours, marks, sizes, and usage rules.
> If you need a colour, size, or behaviour not listed here, propose a change to
> this file first. Do NOT introduce ad-hoc values.

---

## 1. Palette

| Role | Hex | Usage | Contrast notes |
|------|-----|-------|----------------|
| Brand navy | `#141b30` | Shield body, primary dark surfaces | 11.2:1 on white; 1.1:1 on `#0b1020` — **do not** use on dark without a light stroke |
| Brand cyan | `#9ecbff` | Outline stroke, crown band, ring, link accents | 6.9:1 on `#0b1020`; 1.6:1 on white — use only on dark or with dark outline |
| Brand green | `#7ee2a8` | Core / healthy state, success | 2.9:1 on white; 7.1:1 on `#0b1020` |
| Brand amber | `#ffd479` | Attention dot, warning, amber badge | 1.4:1 on white; 6.2:1 on `#0b1020` — accent only, ≤ 1 per asset |
| Text light | `#e8eefc` | Primary body text on dark | 12.1:1 on `#141b30`; 14.3:1 on `#0b1020` |
| Text muted | `#a4b2d4` | Secondary / tagline text | 6.2:1 on `#141b30`; 7.4:1 on `#0b1020` |
| Win blue | `#0078d4` | "for Windows" badge only | Microsoft brand colour; do not extend |

Light-mode overrides live in `internal/webhost/assets/app.css` `@media (prefers-color-scheme: light)`. The branding SVGs are designed for dark backgrounds; on light backgrounds the shield silhouette (`#141b30`) carries the shape.

### Runtime tray colours (NOT brand tokens — documented for accuracy)

The GDI-drawn tray icon uses its own Material-hue set in `internal/tray/app_windows.go` (`statusColors`). These are **intentionally separate** from the brand palette because they must read as *state*, not as brand. Do **not** "fix" them to brand colours without a coordinated change to the tray silhouette tests (`internal/tray/icon_shape_test.go`).

| Tray state | Fill (BGR `COLORREF`) | Hex |
|------------|----------------------|-----|
| healthy | `0x2E7D32` | `#327D2E` (BGR) ≈ Material Green 800 |
| approval pending | `0xF9A825` | `#25A8F9` (BGR) ≈ Amber 800 |
| degraded | `0xEF6C00` | `#006CEF` (BGR) ≈ Orange 800 |
| kill switch | `0xC62828` | `#2828C6` (BGR) ≈ Red 800 |
| busy | `0x1565C0` | `#C06515` (BGR) ≈ Blue 800 |

### Rules
- **No new colours.** If a design needs a colour not in this table, propose it here first.
- **No gradients, no filters, no drop-shadows** in any SVG asset. Flat fills and strokes only.
- The amber dot (`#ffd479`) is an *accent*, not a primary. Use sparingly (≤ 1 instance per asset).

---

## 2. Typography

| Level | Size (at 1200 px canvas) | Weight | Usage |
|-------|--------------------------|--------|-------|
| H1 / product name | 44 px | 700 | Banner wordmark |
| H2 / tagline | 20 px | 400 | Banner value proposition |
| Body / label | 18 px minimum | 400 | Any text that must survive 640 px render |
| Badge | 14 px | 600 | "for Windows" pill (banner only) |

Font stack: `Segoe UI, system-ui, sans-serif`. No web-fonts; no external font files.

At GitHub's ~640 px render width, 18 px at 1200 px canvas ≈ 9.6 px on screen — the minimum for legibility. Never go below 18 px at 1200 px canvas.

---

## 3. The Mark (logo.svg)

**Geometry:** A pointed-bottom shield (guardian) containing:
- A cyan crown band across the top (the watch)
- A green core circle ringed in cyan (the healthy host inside the loopback boundary)

**Canvas:** `viewBox="0 0 64 64"`. Stroke-based, max 3 strokes, flat fills.

**Minimum sizes:**
| Context | Minimum |
|---------|---------|
| Favicon / tray-size reference | 16 × 16 px |
| UI element / list icon | 24 × 24 px |
| Docs / README inline | 32 × 32 px |
| Hero / banner | 64 × 64 px+ |

At 16 px only three shapes resolve: shield silhouette, crown band, green core. That is intentional and sufficient for recognition.

**Light / dark behaviour:** The shield body is always `#141b30`. On dark backgrounds the `#9ecbff` outline and crown band are load-bearing (~6.9:1 contrast vs `#0b1020`). On light backgrounds the dark silhouette defines the shape. The mark is identical on both — no variant swap needed.

---

## 4. Monochrome Mark (logo-mono.svg)

All geometry stroked in `currentColor`. No hardcoded fills. Inherits the CSS `color` of its embedding context. Use for:
- Favicon via `mask-image`
- Single-colour print / engraving
- Footer marks where the full-colour mark would clash

Minimum size: 16 × 16 px.

---

## 5. Favicon Mark (favicon.svg)

Square-format cut of the Guardian shield tuned for browser favicons.

- **Canvas:** `viewBox="0 0 64 64"`, transparent background.
- **Differs from `logo.svg`:** 4-unit outline instead of 3, and a slightly narrower shield so the three shapes still separate when a browser downscales to 16 CSS px.
- **Usage:** `<link rel="icon" href="/assets/favicon.svg" type="image/svg+xml">` in the webhost HTML, or a copied copy under `internal/webhost/assets/`.
- **Minimum size:** 16 × 16 px (the only size it is designed for).

---

## 6. Wordmark (wordmark.svg)

Horizontal lockup: guardian mark (left) + "AGY Host Assistant" text (right).

- **Canvas:** `viewBox="0 0 340 64"`.
- **Text fill:** `currentColor` — adapts to light or dark docs.
- **Background:** transparent.
- **Usage:** docs headers, README sub-hero, slide decks.
- **Minimum width:** 170 px (half of natural size).
- **Clear space:** ≥ 8 px on all sides at natural size; scale proportionally.

Do NOT stack the wordmark vertically. Do NOT add a background rectangle. Do NOT change the text.

---

## 7. Banner (banner.svg)

README hero image.

- **Canvas:** 1200 × 300 (`viewBox="0 0 1200 300"`).
- **Budget:** ≤ 6 KB (currently ~4 KB).
- **Content:** mark, product name (44 px bold), one-line value proposition (20 px), "for Windows" badge, geometric shield echo motif at 18% opacity.
- **Legibility floor:** all text ≥ 18 px at 1200 px canvas.
- **Do NOT** add screenshots, photos, or raster images to the banner.

---

## 8. Social Preview (social-preview.svg)

Source vector for the GitHub social-preview card. The committed raster
(`.github/social-preview.png`) is produced from this file.

- **Canvas:** 1280 × 640 (`viewBox="0 0 1280 640"`) — GitHub's exact requirement.
- **Budget:** ≤ 6 KB (currently ~3.9 KB).
- **Background:** `#0b1020` with a 10 px `#9ecbff` left accent rail.
- **Content:** guardian shield (left, 3.4× scale), product name (78 px / 700), value proposition (36 px), supporting line (28 px), three trust markers (28 px / 600), "for Windows" badge (28 px).
- **Legibility floor:** **every** `<text>` is ≥ 28 px at 1280 px canvas. GitHub renders link previews as small as ~600 × 300, so 28 px ≈ 13 px on screen.
- **Layout rule:** text column starts at `x=384`; the geometric motif is confined to the top-right corner (circles centred near `cx=1190, cy=115`) so it never sits under text. Do not widen the supporting line past `x=960`.
- **Copy is fixed.** These four lines are the approved strings — do not rewrite them ad hoc:
  - Product name: `AGY Host Assistant`
  - Value proposition: `Local-first host stewardship for Windows`
  - Supporting line: `Safe, auditable AI-driven PC care, fully local`
  - Trust markers: `Loopback only` · `Typed approval gate` · `Open source`
  - Badge: `for Windows`

### Rasterising to PNG

The PNG is owned by the release slice, not by `assets/branding/`. Rasterise
this source at exactly 1280 × 640 (a headless Chromium `Page.captureScreenshot`
at `deviceScaleFactor: 1`, or any SVG renderer that honours the intrinsic
`width`/`height`). Do NOT resize a 2× render down — that softens the 28 px
text. No ImageMagick / rsvg / Inkscape is required on the build box.

---

## 9. App Icon (icon.ico)

Multi-size ICO for the **installer** and **desktop shortcut**.

| Frame | Encoding | Purpose |
|-------|----------|---------|
| 16 × 16 | 32 bpp DIB | Taskbar small, favicon fallback |
| 24 × 24 | 32 bpp DIB | Taskbar |
| 32 × 32 | 32 bpp DIB | Desktop shortcut |
| 48 × 48 | 32 bpp DIB | Explorer list |
| 64 × 64 | 32 bpp DIB | Explorer tile |
| 256 × 256 | PNG-in-ICO | High-DPI / installer wizard |

**File size budget:** ≤ 100 KB (currently ~36 KB).

> **The shipped tray icon is NOT this file.** The tray icon is drawn at runtime
> with GDI (`internal/tray/app_windows.go` — `CreateSolidBrush`, `CreateFontIndirectW`,
> etc.) and reflects the live badge state (healthy / approval-pending / degraded /
> kill-switch / busy). The `.ico` is exclusively for the installer wizard, the
> desktop shortcut, and the taskbar button of the main window.

### Regenerating icon.ico

```powershell
# 1. Ensure Go is installed (go version)
# 2. Run the throwaway generator (lives in $env:TEMP, not in the repo):
cd $env:TEMP\genico
go build -o genico.exe .
.\genico.exe "Z:\RZ\repository\ecosystem\A-L-L-A-H\mw-agyhost\assets\branding\icon.ico"
# 3. Verify frames:
powershell -ExecutionPolicy Bypass -File "$env:TEMP\genico\parse-ico.ps1" `
  -Path "Z:\RZ\repository\ecosystem\A-L-L-A-H\mw-agyhost\assets\branding\icon.ico"
```

The generator source is `main.go` in the same temp directory. It renders the shield glyph programmatically (same geometry as `logo.svg`) — no raster source file is needed.

---

## 10. Tray Icon Rules

- The tray icon is **drawn at runtime** by `internal/tray/` using Win32 GDI.
- Five badge states exist (see `internal/tray/badge.go`): healthy (filled disc), approval-pending (ring + centre dot), degraded (triangle), kill-switch (square + bar), busy (hollow ring).
- Colours are applied at runtime from the palette above.
- **Do NOT ship a static tray icon bitmap.** The runtime drawing is what allows per-state silhouettes without colour (accessibility).
- The `.ico` in this folder is for the installer and shortcut only.

---

## 11. Asset Manifest

| Path | Purpose | Where used | One-line copy |
|------|---------|------------|---------------|
| `assets/branding/logo.svg` | Primary product mark | README badge, docs inline, any 64 px context | "Guardian shield — the host under watch" |
| `assets/branding/logo-mono.svg` | Single-colour mark | Favicon (mask-image), print, engraving | Same glyph, context colour |
| `assets/branding/favicon.svg` | Favicon-tuned mark | `<link rel="icon">` in webhost HTML | Same glyph, thicker outline |
| `assets/branding/wordmark.svg` | Horizontal lockup | Docs headers, slide decks, README sub-hero | "AGY Host Assistant" |
| `assets/branding/banner.svg` | README hero | Top of README.md (1200×300) | "Local-first PC stewardship for Windows" |
| `assets/branding/social-preview.svg` | Social-preview **source vector** | Rasterised to `.github/social-preview.png` (1280×640) | "Local-first host stewardship for Windows" |
| `assets/branding/icon.ico` | Installer + shortcut icon | Inno Setup wizard, desktop shortcut, taskbar | Shield glyph, 6 frames |
| `assets/branding/BRAND.md` | This file | Reference for all contributors | — |
| `.github/social-preview.png` | GitHub social card (raster) | Repo settings → Social preview (1280×640) | Owned by release-hardener, NOT this folder; rasterise `assets/branding/social-preview.svg` |

### Screenshots
`assets/screenshots/` — reserved for **real captures** of the running webhost UI (`/chat`, `/integrations`, `/approvals`, `/report`, `/settings`, `/doctor`). Do NOT fabricate or mock screenshots. Capture only from a live loopback server after the app starts successfully. If no real captures exist yet, the folder should not exist.

---

## 12. Do / Don't

| ✅ Do | ❌ Don't |
|-------|----------|
| Use the palette table above | Introduce new colours without updating this file |
| Keep SVGs flat (no gradients/filters) | Use `<filter>`, `<feGaussianBlur>`, gradients |
| Validate every SVG with `[xml]` cast before committing | Ship malformed XML |
| Keep banner ≤ 6 KB | Embed raster images in SVG |
| Use `currentColor` for mono contexts | Hardcode fills in logo-mono.svg |
| Use `favicon.svg` for browser icons (thicker outline) | Use `logo.svg` at 16 CSS px in a favicon |
| Regenerate icon.ico from the Go generator | Hand-edit the .ico binary |
| Draw the tray icon at runtime (GDI) | Ship a static tray bitmap |
| Keep text ≥ 18 px at 1200 px canvas | Use tiny text that vanishes at 640 px |
| Keep text ≥ 28 px in social-preview.svg at 1280 px canvas | Drop text below 28 px, or let it run into the motif column |
| Credit the mark as "AGY Host Assistant" | Rename or re-brand without a proposal |

---

*Last updated: 2026-12-07 · Maintained by the brand-builder role. Propose changes via PR to this file.*
