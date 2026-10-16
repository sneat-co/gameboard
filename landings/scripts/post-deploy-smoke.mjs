// Post-deploy smoke test for the single gameboard.live origin. Asserts both
// halves of the routing model render: the static Astro LANDING at reserved
// public paths and the root-mounted Angular APP shell for application deep
// links, plus the legacy `/app/*` -> stripped-path 301 redirect. A broken deploy
// (blank page, 404, wrong half served, dead deploy, lost /app links) fails here
// before users see it. See landings/public/_redirects (mirrors rsvp.express / requoter).
//
// Usage: node scripts/post-deploy-smoke.mjs [baseUrl]
//   baseUrl defaults to https://gameboard.live

const base = (process.argv[2] || 'https://gameboard.live').replace(/\/$/, '');

async function get(path, redirect = 'follow') {
  const res = await fetch(base + path, { redirect });
  const body = res.status < 400 ? await res.text() : '';
  return { url: res.url, status: res.status, body, res };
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

  // --- Root-mounted app (application deep links) ---
  for (const path of ['/login', '/my', '/game-invites/rsvp/smoke-deeplink']) {
    const r = await get(path);
    check(r.status === 200, `GET ${path} → ${r.status}, want 200 (app shell)`);
    check(isAppShell(r.body), `GET ${path} should serve the <gameboard-root> app shell`);
  }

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
