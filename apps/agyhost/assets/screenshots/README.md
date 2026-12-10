# AGY Host Assistant — Real WebHost Page Captures

This directory contains **real, live-rendered screenshots** of the AGY Host Assistant WebHost pages, captured from a running loopback server via headless Chrome and the Chrome DevTools Protocol (CDP). No mocks, no fabrications.

---

## Capture Specification

| Attribute | Value |
|-----------|-------|
| **Source** | `Z:\RZ\repository\ecosystem\A-L-L-A-H\mw-agyhost` (commit `5ee392b`) |
| **Server** | `internal/daemon.NewServer` + `internal/webhost.New` (same binary path as production) |
| **Base URL** | `http://127.0.0.1:61411` (ephemeral loopback port) |
| **Browser** | Chrome `158.0.8127.108` (headless=new) |
| **CDP Port** | `9333` (auto-selected free loopback port) |
| **Viewport** | `1280 × 800 @ DPR 1` |
| **Theme** | Dark (`prefers-color-scheme: dark`) |
| **Extra Modes** | Forced-colors (`/chat`, `/integrations`), Reduced-motion (`/chat`) |
| **Capture Tool** | Zero-dependency Node 26 CDP driver (`shots.mjs`) + keyboard accessibility driver (`keyboard.mjs`) |

---

## Pages Captured

| File | Route | Description |
|------|-------|-------------|
| `index.png` | `/` | Landing page with navigation cards |
| `chat.png` | `/chat` | Chat interface with model picker, input, send/new buttons |
| `integrations.png` | `/integrations` | Discovered services, reload/refresh, Start Observatory |
| `approvals.png` | `/approvals` | Pending approval inbox (empty state shown) |
| `report.png` | `/report` | Daily report viewer with copy/download/expand controls |
| `settings.png` | `/settings` | Kill switch, theme, chat backend, quiet hours, autostart, update channel |
| `mesh.png` | `/mesh` | TaskOS mesh status |
| `doctor.png` | `/doctor` | Doctor diagnostics |

---

## Accessibility Audit Summary

The capture pipeline includes a **real keyboard Tab audit** (16 page/theme combinations) that presses actual `Tab`/`Shift+Tab` keys via CDP `Input.dispatchKeyEvent` and verifies:

1. **Focus visible** — every focused element matches `:focus-visible` and shows a visible outline/ring.
2. **Tab order** — natural DOM order (no positive `tabindex`), no focus traps.
3. **Skip link** — currently **missing** on all pages (moderate severity, 8 unique findings).
4. **Contrast** — measured against effective ancestor backgrounds (128 samples, min 5.62:1, max 21:1).
   - Light theme: muted text `#55617d` on `#f7f9fc` = **5.87:1** (passes WCAG AA for large text, marginal for body).
   - Dark theme: text `#e8eefc` on `#0b1020` = **15+:1** (AAA).
5. **Target size** — 9 minor findings: nav links on `/` are 19px tall (< 24×24), several settings inputs are 13px tall.
6. **Disabled-but-visible controls** — Settings page honestly marks 3 controls `disabled` with inline explanations ("not yet enforced", "set by installer", "auto-updater not shipped") — **report-only, not a defect**.
7. **Autocomplete** — 4 minor findings on settings URL/model inputs.

### Keyboard Tab Audit (Ground Truth)

| Page | Unique Tab Stops | All `:focus-visible`? |
|------|------------------|----------------------|
| `/` | 12 | ✅ Yes |
| `/chat` | 11 | ✅ Yes |
| `/integrations` | 10 | ✅ Yes |
| `/approvals` | 7 | ✅ Yes |
| `/report` | 13 | ✅ Yes |
| `/settings` | 11 | ✅ Yes |
| `/mesh` | 7 | ✅ Yes |
| `/doctor` | 7 | ✅ Yes |

**0 serious focus-visible failures** across all 16 captures. The earlier programmatic `.focus()` audit produced false positives because `:focus-visible` only matches on real keyboard focus.

### Live Bugs Discovered

| Severity | Location | Finding |
|----------|----------|---------|
| **Critical** | `/integrations` | `/api/discovery` returns `services` as a **name-keyed object** (`{"magpie":…,"taskos":…}`), but `app.js:574` calls `services.forEach(...)` → **TypeError**, page never renders service list. |
| **Moderate** | All pages | **No skip-to-content link** — first Tab stop is a nav link, not a skip link. |
| **Minor** | `/` + `/settings` | **Target size < 24×24** — nav links 19px tall; checkbox/radio inputs 13px tall. |
| **Minor** | `/settings` | **Missing `autocomplete`** on 4 URL/model inputs. |
| **Minor** | `/settings` | 3 controls `disabled` with honest labels — not a defect, documented policy. |

---

## Files in This Directory

```
assets/screenshots/
├── index.png           # Landing page
├── chat.png            # Chat interface
├── integrations.png    # Integrations (shows empty state due to live bug)
├── approvals.png       # Approvals inbox
├── report.png          # Report viewer
├── settings.png        # Settings panel
├── mesh.png            # Mesh status
├── doctor.png          # Doctor diagnostics
└── README.md           # This file
```

---

## Reproduction

```powershell
# From repo root
cd tools/shotsrv        # (or the scratch harness equivalent)
go build -o shotsrv.exe .
shotsrv.exe <dataDir> <urlOutFile>
# Server prints: UI: http://127.0.0.1:<port>

# Then run the capture driver (requires Node 26+, Chrome):
node shots.mjs <baseUrl> <outDir> modes.json
node keyboard.mjs <baseUrl> <outDir> modes.json
```

---

**Captured by**: `ux-designer` agent in the native Antigravity swarm  
**Date**: 2026-12-07  
**Repo commit**: `5ee392b` (HEAD at capture time)