# DESIGN.md — Keyway Design System & UI Protocol

> Single source of truth for Keyway's visual tokens, typography, spacing, state matrix, and accessibility baseline. Keep token values exclusively in `web/tokens/*.tokens.json` — never duplicate raw color or spacing literals across components.

---

## Core Design Context

| Field | Specification |
| --- | --- |
| `mode` | **Operate** — single-owner self-hosted reverse proxy console with Keep-Alive embedded workspaces |
| `audience` | Self-hosters and developers on desktop (`1440×900` / `1280×800`) and mobile PWA (`375×812` / `390×844`) who daily: (1) launch local/LAN services and check live health latency, (2) copy URLs or mint time-limited `/s/<token>` guest links, (3) manage routes, tokens, and security audit logs, and (4) inspect built-in optional native views (PM2, Shipit, Report Hub) when matching upstreams are mounted. |
| `token_source` | **W3C DTCG tokens**: [`web/tokens/base.tokens.json`](./web/tokens/base.tokens.json) and [`web/tokens/keyway.tokens.json`](./web/tokens/keyway.tokens.json), compiled to [`web/src/styles/tokens.css`](./web/src/styles/tokens.css) and synced with auth pages in [`internal/web/assets/tokens.css`](./internal/web/assets/tokens.css). Semantic variables: `--color-bg-{canvas,chrome,surface,subtle,hover,terminal}`, `--color-text-{primary,secondary,muted,on-accent}`, `--color-border-{subtle,control,strong}`, `--color-accent-{primary,primary-hover,primary-soft,danger,ok,warn}`, `--space-*`, `--font-size-*`, `--radius-*`, `--shadow-*`, `--duration-*`, `--z-*`. |
| `type_scale` | All text uses `--font-size-*`, `--font-weight-*`, and `--font-line-height-*`: visible text ≥ `--font-size-xs` (12px), body/tables/controls ≥ `--font-size-sm` (14px), mobile inputs ≥ `--font-size-base` (16px to prevent iOS zoom). Headings use `text-wrap: balance`, paragraphs `text-wrap: pretty`, and numeric latency/count columns use `tabular-nums`. |
| `spacing_density` | 4px base grid (`--space-1` to `--space-12`); group spacing ≥ 2× intra-group spacing; main container capped at `--size-container-max` and centered; mobile touch targets ≥ `--size-control-touch` (44×44px). |
| `radii_shadow` | Concentric radius ladder (`--radius-xs/sm/md/lg/full` = `8/12/18/24/9999px`) with three-tier surface contrast (cool-mist canvas → frosted rail/pill track → elevated card with specular top edge). Filter pill bars stay single-row without jagged wrapping. |
| `states` | Every async view follows one discriminated state model: populated / first-load skeleton (height-matched) / background refresh (keep stale data visible) / empty first-run (includes 3-step launchpad + local port scanner) / empty search filter (shows query + clear action) / recoverable error (inline server error + retry) / partial offline degradation / overflow truncation with expand. `:focus-visible` is always visible; transitions animate explicit properties and honor `prefers-reduced-motion`. |
| `direction` | **Swiss Instrument Panel × Optical Glass Jewels** — restrained cool-gray/white high-contrast console with a single cobalt primary action accent (`--color-accent-primary`). Four-layer optical glass vector service badges serve as the sole color focal point; custom accessible controls replace native `<select>`. |
| `data_assets` | Live state comes exclusively from SQLite `data/keyway.db` and `/api/services`, `/api/health`, `/api/stats`, `/api/audit`, `/api/system/ports`, `/api/system/qr`, and `/api/system/update-check`. Missing metrics render `—` or explicit empty states — never fake zeros or placeholder rows. |
| `invariants` | (1) Preserve the four-layer optical glass vector icon system; (2) honor all `AGENTS.md` architecture & security invariants (single `//go:embed`, zero external CDNs, mandatory 2FA, WebSocket auth, gateway cookie stripping, dial-time SSRF protection); (3) verify both light/dark themes and desktop + mobile viewports before shipping UI changes. |
