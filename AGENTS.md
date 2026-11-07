# CLAUDE.md — gameboard

Monorepo for **GameBoard.live**. Three stacks, one repo:

- `backend/`  — Go (dalgo → Firestore). **Not deployed from here** — it's a Go
  module imported by `sneat-co/sneat-go`, which builds & deploys it.
- `frontend/` — Nx + pnpm (Angular/Ionic `gameboard-app`)
- `landings/` — Astro marketing site (was the `sneat-co/gameboard-live` repo)

## Deployment — GitHub Actions deploys one root-mount worker on push to `main`

**A single Cloudflare Worker `gameboard-live` serves BOTH the `landings/` Astro
site and the `frontend/` Angular app on the whole `gameboard.live` zone**
(root-mount pattern, like `requoter`/`rsvp-express`). The Worker is **assets-only** (no script):
`landings/public/_redirects` rewrites `/` to the landing (`dist/landing.html`),
any path with a file is served as that file, and known app routes are 200
proxies to `dist/app-shell.html` or the noindex `dist/app-private.html`.
Every other path is a real 404 (`dist/404.html`,
`assets.not_found_handling = "404-page"`). Legacy `/app/*` 301s and the
COOP/Referrer-Policy headers (`public/_headers`) live in `landings/public/`.

Deployed by **`.github/workflows/deploy-landings.yml`** ("Deploy landing + app")
on push to `main` (paths `landings/**`, `frontend/apps/gameboard-app/**`,
`frontend/libs/**`) and via `workflow_dispatch`. It builds `landings/` + the app
(`nx build gameboard-app --base-href=/`), assembles the combined dist, deploys
the single worker, then runs a post-deploy smoke. Requires repo secret
`CLOUDFLARE_API_TOKEN` and var `CLOUDFLARE_ACCOUNT_ID`.

- `landings/` + `frontend/` → Worker `gameboard-live` → whole `gameboard.live` zone
- Firebase auth (`/__/*`) is served by the shared `sneat-firebase-auth-proxy` worker
- `backend/` is **not** deployed here — it's a Go module consumed by `sneat-co/sneat-go`

**Note:** the previous split setup (separate `gameboard-app` worker at
`gameboard.live/app/*`, plus Cloudflare's own Git-integration builds) has been
retired — the CF Workers Builds triggers were disconnected so GitHub Actions is
the single deploy path.

# AI agent guidance

This is a **Sneat extension**. Build it against the shared platform standards.

## Building UI (forms, pages, screens, modals, wizards)

Before and while writing UI components, work through the **screen-flow checklist**:
https://github.com/sneat-co/sneat-specs/blob/main/standards/frontend-ux/flows.md
(building-block docs — cards/buttons/lists/forms/modals/states/page-layout — live
alongside it). If the `ui-flow` skill is available, invoke it.

Key rules:
- A screen isn't done until its **entry** (what links here) and **exit** (where it
  sends the user) are wired to real screens. Map the flow before building.
- After a successful **create**, redirect to the new entity's **details** page
  (using the returned id, with `replaceUrl`) — unless explicitly told otherwise.
- Don't leave orphan pages, silent failures, or disconnected wizard steps.

## Extension standards

Backend wiring, frontend apps, and UX:
https://github.com/sneat-co/sneat-libs/blob/main/docs/extension-standards/README.md
