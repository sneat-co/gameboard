// Edge router for the single gameboard.live origin.
//
//   /app or /app/* (legacy)  -> 301 to the same path without the `/app` prefix
//   reserved public path      -> landing (static asset, or its own 404)
//   everything else           -> root-mounted Angular SPA (index.app.html shell)
//
// The landing owns `/` (index.html); the Angular app is mounted at the root and
// its SPA shell is stored as index.app.html so the two never collide. Mirrors
// rsvp.express / requoter.app (see rsvp-express landings/worker.js).
//
// Why one worker for the whole zone: a Workers-static-assets worker cannot be
// routed on a URL with a path component (Cloudflare rejects `gameboard.live/app/*`),
// and `/*` would collide with the landing on the apex. So a single worker serves
// the whole `gameboard.live/*` zone and splits landing vs the root-mounted app here.
//
// Legacy `/app/*` links: the app used to live under the `/app/` prefix (served by
// the separate `gameboard-app` worker). Already-shared invite links like
// `/app/game-invites/rsvp/<token>` are permanently redirected here to their
// root-mounted equivalent so they keep working after the fold.
//
// Canonical reserved-path contract: @sneat/core reserved-public-path.ts. Inlined
// here to keep this Worker dependency-free — KEEP IN SYNC with that source.

// Locale codes whose /{locale}/* subtree is landing content. gameboard.live's
// landing is single-locale (pages live at the root: /), so this is empty; kept
// for parity with the shared contract and easy future localization.
const RESERVED_LOCALES = [];

// App shell headers. COOP `same-origin-allow-popups` lets Firebase
// `signInWithPopup` postMessage its result back to the opener (MUST NOT be
// `same-origin`); Referrer-Policy matches the old gameboard-app worker. Kept
// defensively so the folded worker preserves the app's auth/security posture.
const APP_SHELL_HEADERS = {
  'Cross-Origin-Opener-Policy': 'same-origin-allow-popups',
  'Referrer-Policy': 'strict-origin',
};

const LEGACY_APP_PREFIX = '/app';

function isReservedPublicPath(pathname) {
  let p = pathname || '/';
  if (p.length > 1 && p.endsWith('/')) p = p.replace(/\/+$/, '') || '/';
  if (p === '/') return true;
  if (RESERVED_LOCALES.includes(p.split('/')[1])) return true;
  // Landing static files / well-known paths that live at the root.
  if (p === '/static' || p.startsWith('/static/')) return true;
  if (p === '/.well-known' || p.startsWith('/.well-known/')) return true;
  if (p === '/robots.txt') return true;
  if (/^\/sitemap[-\w]*\.xml$/.test(p)) return true;
  if (p === '/favicon.ico' || p === '/favicon.svg') return true;
  if (p === '/manifest.webmanifest') return true;
  return false;
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    const p = url.pathname;

    // Legacy `/app` prefix -> permanent redirect to the root-mounted path. Runs
    // FIRST so old shared links (e.g. /app/game-invites/rsvp/<token>) survive as
    // their prefix-stripped equivalent (/game-invites/rsvp/<token>).
    if (p === LEGACY_APP_PREFIX || p.startsWith(LEGACY_APP_PREFIX + '/')) {
      const stripped = p.slice(LEGACY_APP_PREFIX.length) || '/';
      const dest = new URL(url.toString());
      dest.pathname = stripped;
      return Response.redirect(dest.toString(), 301);
    }

    // Serve a matching static asset: landing pages + the app's JS/CSS/assets.
    const res = await env.ASSETS.fetch(request);
    if (res.status !== 404) return res;

    // Asset miss. Reserved public space never falls back to the app shell — a
    // missing landing page or static file 404s as itself.
    if (isReservedPublicPath(p)) return res;

    // Application deep link (e.g. /login, /my, /game-invites/...) -> serve the
    // Angular SPA shell so the client router can take over. Fetch the shell and
    // return it as 200 under the REQUESTED url — following any html_handling
    // redirect (Cloudflare Assets rewrites `/index.app.html` -> `/index.app`) so
    // the deep link keeps its URL instead of bouncing to the shell path.
    const shellUrl = new URL('/index.app.html', url.origin);
    let shell = await env.ASSETS.fetch(new Request(shellUrl, request));
    if (shell.status >= 301 && shell.status <= 308) {
      const loc = shell.headers.get('location');
      if (loc) {
        shell = await env.ASSETS.fetch(
          new Request(new URL(loc, url.origin), request),
        );
      }
    }
    const headers = new Headers(shell.headers);
    for (const [name, value] of Object.entries(APP_SHELL_HEADERS)) {
      headers.set(name, value);
    }
    return new Response(shell.body, { status: 200, headers });
  },
};
