// Merge the Angular app build into the landing `dist/` to produce the single
// distribution Cloudflare static assets serve (no Worker script).
//
// The landing home Astro wrote as `dist/index.html` moves to `dist/landing.html`.
// public/_redirects rewrites exactly `/` to `/landing`. There is no root
// index.html after assembly: unknown paths must 404, not fall through to an
// SPA shell. Known app routes proxy to one of two shells:
//   dist/app-shell.html    public app routes (indexable)
//   dist/app-private.html  login, account, and other non-public app routes
//                          (same document plus `<meta name="robots" content="noindex">`)
// Angular's hashed JS/CSS and `assets/` do not collide with Astro's `_astro/`.
//
// Run AFTER `astro build` (writes dist/) and the app build (writes browser/).
// gameboard's Nx workspace lives under `frontend/` (not the repo root), so the
// app build lands in ../frontend/dist/apps/gameboard-app/browser.
import { access, cp, readFile, rename, writeFile } from 'node:fs/promises';
import { realpathSync } from 'node:fs';
import { sep } from 'node:path';
import { pathToFileURL } from 'node:url';

const BROWSER = '../frontend/dist/apps/gameboard-app/browser';
const DIST = './dist';

const ROBOTS_META = '<meta name="robots" content="noindex" />';

/** Copy of the built app index, with noindex injected for the private shell. */
export function shellHtml(indexHtml, { noindex }) {
  if (/<meta\s+[^>]*name=["']robots["']/i.test(indexHtml)) {
    throw new Error(
      'app index.html already has a robots meta; refuse to double it',
    );
  }
  if (!noindex) return indexHtml;
  if (!indexHtml.includes('<head>')) {
    throw new Error('app index.html has no <head>');
  }
  return indexHtml.replace('<head>', `<head>\n    ${ROBOTS_META}`);
}

async function main() {
  try {
    await access(`${BROWSER}/index.html`);
  } catch {
    throw new Error(
      `App build not found at ${BROWSER}/index.html — run the app build first ` +
        `(pnpm run build:app).`,
    );
  }

  // Assemble exactly once per astro build: a second run would not find the
  // landing home at dist/index.html.
  let home;
  try {
    home = await readFile(`${DIST}/index.html`, 'utf8');
  } catch {
    throw new Error(
      `Landing home not found at ${DIST}/index.html — run astro build first.`,
    );
  }
  const appIndex = await readFile(`${BROWSER}/index.html`, 'utf8');
  if (home === appIndex) {
    throw new Error(
      `${DIST}/index.html is already the app shell — rerun astro build first.`,
    );
  }
  if (home.includes('<gameboard-root>')) {
    throw new Error(
      `${DIST}/index.html looks like the app shell — rerun astro build first.`,
    );
  }

  // The landing home leaves the root index.html unused. `landing.html` is
  // served at `/landing` (html_handling), the `/` rewrite target in
  // public/_redirects; its canonical URL stays `/`.
  await rename(`${DIST}/index.html`, `${DIST}/landing.html`);

  // Copy the app build into dist without any index.html (a nested one could
  // shadow a landing page). Do not put the app shell back at dist/index.html:
  // that file is what `not_found_handling: single-page-application` would
  // serve for every unknown URL. Shells live at extensionless /app-shell and
  // /app-private, which only the explicit _redirects rules target.
  await cp(BROWSER, DIST, {
    recursive: true,
    force: true,
    filter: (src) => !src.endsWith(`${sep}index.html`),
  });
  await writeFile(`${DIST}/app-shell.html`, shellHtml(appIndex, { noindex: false }));
  await writeFile(
    `${DIST}/app-private.html`,
    shellHtml(appIndex, { noindex: true }),
  );

  console.log(
    'Assembled Angular app into landing dist (public shell: dist/app-shell.html, ' +
      'private noindex shell: dist/app-private.html, landing home: dist/landing.html).',
  );
}

const entry = process.argv[1]
  ? pathToFileURL(realpathSync(process.argv[1])).href
  : '';
if (import.meta.url === entry) {
  await main();
}
