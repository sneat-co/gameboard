// Post-deploy smoke test for the single gameboard.live origin. Asserts both
// halves of the routing model render: the static Astro LANDING at reserved
// public paths and the root-mounted Angular APP shell for known application
// routes, plus the legacy `/app/*` -> stripped-path 301 redirect. Unknown URLs
// and missing assets must be real 404s (not the app shell). A broken deploy
// (blank page, soft 404, wrong half served, dead deploy, lost /app links) fails
// here before users see it. See landings/public/_redirects.
//
// Usage: node scripts/post-deploy-smoke.mjs [baseUrl]
//   baseUrl defaults to https://gameboard.live

const base = (process.argv[2] || 'https://gameboard.live').replace(/\/$/, '');

async function get(path, redirect = 'follow') {
  const res = await fetch(base + path, { redirect });
  const buf = Buffer.from(await res.arrayBuffer());
  return { url: res.url, status: res.status, body: buf.toString('utf8'), buf, res };
}

// The app's root selector (apps/gameboard-app/src/index.html) is the definitive
// app-shell discriminator; the landing home carries "GameBoard.live".
const isAppShell = (b) => /<gameboard-root>/.test(b);
const isLanding = (b) => /GameBoard\.live/i.test(b) && !isAppShell(b);

async function runChecks() {
  const failures = [];
  const check = (cond, msg) => {
    if (!cond) failures.push(msg);
  };

  // --- Landing (reserved public paths) ---
  const home = await get('/');
  check(home.status === 200, `GET / → ${home.status}, want 200`);
  check(isLanding(home.body), 'GET / should render the landing (GameBoard.live home)');

  // --- Root-mounted app (known routes only) ---
  for (const path of ['/login', '/my', '/game-invites/rsvp/smoke-deeplink']) {
    const r = await get(path);
    check(r.status === 200, `GET ${path} → ${r.status}, want 200 (app shell)`);
    check(isAppShell(r.body), `GET ${path} should serve the <gameboard-root> app shell`);
    check(
      /name="robots"[^>]*content="noindex"|content="noindex"[^>]*name="robots"/.test(r.body),
      `GET ${path} should send a noindex robots meta`,
    );
  }

  const organize = await get('/game-invites/new');
  check(organize.status === 200, `GET /game-invites/new → ${organize.status}, want 200`);
  check(isAppShell(organize.body), 'GET /game-invites/new should serve the app shell');
  check(
    !/content="noindex"/.test(organize.body),
    'GET /game-invites/new should stay indexable (no noindex meta)',
  );
  check(
    /<title>Organize a basketball game — GameBoard\.live<\/title>/.test(organize.body),
    'GET /game-invites/new should use a unique title, not gameboard-app',
  );
  check(
    /name="description"[^>]*basketball game invite|basketball game invite[^>]*name="description"/.test(
      organize.body,
    ),
    'GET /game-invites/new should have a meta description',
  );
  check(
    /rel="canonical" href="https:\/\/gameboard\.live\/game-invites\/new"/.test(organize.body),
    'GET /game-invites/new should have a self-referencing canonical',
  );

  const scoreboard = await get('/g/smoke-game');
  check(scoreboard.status === 200, `GET /g/smoke-game → ${scoreboard.status}, want 200`);
  check(isAppShell(scoreboard.body), 'GET /g/smoke-game should serve the app shell');
  check(!/content="noindex"/.test(scoreboard.body), 'GET /g/smoke-game should stay indexable');

  // --- Real 404s (not the Angular shell) ---
  for (const path of ['/this-page-is-not-real', '/this-asset-is-not-real.png']) {
    const missing = await get(path);
    check(missing.status === 404, `GET ${path} → ${missing.status}, want 404`);
    check(!isAppShell(missing.body), `GET ${path} should not serve the app shell`);
  }

  const llms = await get('/llms.txt');
  check(llms.status === 200, `GET /llms.txt → ${llms.status}, want 200`);
  check(
    llms.body.includes('Phone-controlled sports scoreboards'),
    'GET /llms.txt should be the plain-text product file',
  );
  check(!isAppShell(llms.body), 'GET /llms.txt should not be the app shell');

  const og = await get('/og.png');
  check(og.status === 200, `GET /og.png → ${og.status}, want 200`);
  check(
    og.buf.length >= 8 && og.buf[0] === 0x89 && og.buf[1] === 0x50,
    'GET /og.png should be a PNG',
  );

  const sitemap = await get('/sitemap.xml', 'manual');
  check(sitemap.status === 301, `GET /sitemap.xml → ${sitemap.status}, want 301`);
  const sitemapLoc = sitemap.res.headers.get('location') || '';
  const sitemapPath = sitemapLoc ? new URL(sitemapLoc, base).pathname : '';
  check(
    sitemapPath === '/sitemap-index.xml',
    `GET /sitemap.xml 301 should target /sitemap-index.xml, got "${sitemapLoc}"`,
  );

  // --- Legacy /app prefix ---
  // Final state: this worker 301-redirects /app/login -> /login (see
  // public/_redirects). DURING the transition the legacy `gameboard.live/app/*` route
  // still shadows this worker and points at the old `gameboard-app` worker,
  // which serves the app shell (200) with the /app prefix stripped. Both keep
  // old invite links working, so accept EITHER: a 301 to /login (post-teardown)
  // or a 200 app shell (transition). After the /app routes are deleted this
  // tightens to a strict 301. (The worker's own 301 is verified directly on the
  // *.workers.dev URL, which no zone route shadows.)
  const legacy = await get('/app/login', 'manual');
  if (legacy.status === 301) {
    const loc = legacy.res.headers.get('location') || '';
    const locPath = loc ? new URL(loc, base).pathname : '';
    check(
      locPath === '/login',
      `GET /app/login 301 should target /login, got location "${loc}"`,
    );
  } else {
    const shell = await get('/app/login');
    check(
      shell.status === 200 && isAppShell(shell.body),
      `GET /app/login → ${legacy.status} — want 301→/login (final) or 200 app ` +
        `shell (transition, legacy route still shadowing)`,
    );
  }

  return failures;
}

// Retry: a fresh deploy's assets/version take a few seconds to propagate across
// the edge, so an immediate probe can 404 a just-uploaded asset. Retry the whole
// suite before declaring failure.
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const MAX_ATTEMPTS = 6;
const DELAY_MS = 10_000;

console.log(`Smoke: ${base}`);
let failures = [];
for (let attempt = 1; attempt <= MAX_ATTEMPTS; attempt++) {
  failures = await runChecks();
  if (!failures.length) break;
  if (attempt < MAX_ATTEMPTS) {
    console.log(
      `Attempt ${attempt}/${MAX_ATTEMPTS} failed (${failures.length}) — ` +
        `retrying in ${DELAY_MS / 1000}s (edge propagation)…`,
    );
    await sleep(DELAY_MS);
  }
}

if (failures.length) {
  console.error(`\nSMOKE FAILED (${failures.length}):`);
  for (const f of failures) console.error(`  ✗ ${f}`);
  process.exit(1);
}
console.log('Smoke OK: landing + root-mounted app + legacy /app redirect all serve correctly.');
