import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import {
  appShellRoutes,
  redirectToLogin,
  shellFor,
} from '../routing-table.mjs';
import { staticPublicRouteMeta } from './app-route-meta.mjs';

const redirectsText = readFileSync(new URL('../public/_redirects', import.meta.url), 'utf8');
const wrangler = readFileSync(new URL('../wrangler.jsonc', import.meta.url), 'utf8');
const robotsPolicy = readFileSync(
  new URL(
    '../../frontend/apps/gameboard-app/src/app/robots-policy.ts',
    import.meta.url,
  ),
  'utf8',
);

function parseRedirects(text) {
  const rules = [];
  for (const raw of text.split('\n')) {
    const line = raw.trim();
    if (!line || line.startsWith('#')) continue;
    const parts = line.split(/\s+/);
    assert.ok(parts.length >= 2, `redirect rule needs a destination: ${line}`);
    const code = parts.length >= 3 ? Number(parts[2]) : 302;
    assert.ok(Number.isInteger(code), `bad status in: ${line}`);
    rules.push({ source: parts[0], dest: parts[1], code, dynamic: /[:*]/.test(parts[0]) });
  }
  return rules;
}

function compile(source) {
  let out = '^';
  for (let i = 0; i < source.length; i++) {
    const c = source[i];
    if (c === '*') {
      out += '(.*)';
    } else if (c === ':') {
      let j = i + 1;
      while (j < source.length && /[A-Za-z0-9_]/.test(source[j])) j++;
      assert.ok(j > i + 1, `placeholder with no name in ${source}`);
      out += '([^/]+)';
      i = j - 1;
    } else if ('\\.+?^${}()|[]'.includes(c)) {
      out += `\\${c}`;
    } else {
      out += c;
    }
  }
  return new RegExp(`${out}$`);
}

function match(rules, path) {
  for (const rule of rules) {
    if (compile(rule.source).test(path)) return rule;
  }
  return null;
}

function samplePath(pattern) {
  return pattern.replace(/:[A-Za-z0-9_]+/g, 'sample');
}

function uncommentedPaths(relativePath) {
  const text = readFileSync(new URL(relativePath, import.meta.url), 'utf8');
  return text
    .split('\n')
    .filter((line) => !/^\s*\/\//.test(line))
    .join('\n')
    .match(/path:\s*'([^']*)'/g)
    .map((hit) => hit.match(/'([^']*)'/)[1]);
}

function publicPatternsFromPolicy() {
  const start = robotsPolicy.indexOf('const PUBLIC_PATTERNS');
  const end = robotsPolicy.indexOf('];', start);
  assert.ok(start >= 0 && end > start, 'PUBLIC_PATTERNS not found');
  const body = robotsPolicy.slice(start, end);
  const literals = [...body.matchAll(/\/\^\\\/[\s\S]*?\$\//g)].map((m) => m[0]);
  assert.ok(literals.length > 0, 'no public regex literals');
  return literals.map((literal) => new RegExp(literal.slice(1, -1).replace(/\\\//g, '/')));
}

const rules = parseRedirects(redirectsText);

test('unknown URLs are not rewritten to a shell', () => {
  for (const path of [
    '/this-is-not-a-page',
    '/llms.txt',
    '/features',
    '/about/tech-stack',
    '/og.png',
    '/g/sample/unknown',
    '/chess/unknown',
    '/space/sample/sample/unknown',
    '/app-shell',
    '/app-private',
  ]) {
    assert.equal(match(rules, path), null, `${path} should not match a redirect`);
  }
});

test('landing, sitemap alias, and legacy /app prefix', () => {
  assert.deepEqual(
    { dest: match(rules, '/').dest, code: match(rules, '/').code },
    { dest: '/landing', code: 200 },
  );
  assert.deepEqual(
    { dest: match(rules, '/landing').dest, code: match(rules, '/landing').code },
    { dest: '/', code: 301 },
  );
  assert.equal(match(rules, '/sitemap.xml').dest, '/sitemap-index.xml');
  assert.equal(match(rules, '/sitemap.xml').code, 301);
  assert.equal(match(rules, '/app').dest, '/');
  assert.equal(match(rules, '/app').code, 301);
  assert.equal(match(rules, '/app/login').dest, '/:splat');
  assert.equal(match(rules, '/app/login').code, 301);
});

function shellDest(route) {
  const fixed = staticPublicRouteMeta.find((entry) => entry.path === route.pattern);
  return fixed ? fixed.shell : shellFor[route.shell];
}

test('every shell route is proxied, and a trailing slash 301s back to it', () => {
  for (const route of appShellRoutes) {
    const path = samplePath(route.pattern);
    const hit = match(rules, path);
    assert.ok(hit, `no redirect for ${path}`);
    assert.equal(hit.source, route.pattern, `${path} matched ${hit.source}`);
    assert.equal(hit.dest, shellDest(route));
    assert.equal(hit.code, 200);

    const slash = match(rules, `${path}/`);
    assert.ok(slash, `no trailing-slash redirect for ${path}/`);
    assert.equal(slash.code, 301);
    assert.equal(slash.dest, route.pattern);
  }
});

test('literal app segments win over the parameterized rules', () => {
  assert.equal(match(rules, '/game-invites/new').source, '/game-invites/new');
  assert.equal(match(rules, '/game-invites/new').dest, '/app-shell-game-invites-new');
  assert.equal(match(rules, '/chess/games').source, '/chess/games');
  assert.equal(match(rules, '/chess/games').dest, '/app-shell-chess-games');
  assert.equal(match(rules, '/my/games').source, '/my/games');
  assert.equal(match(rules, '/game-invites/rsvp/sample').source, '/game-invites/rsvp/:token');
  assert.equal(match(rules, '/g/sample/recap').dest, '/app-shell');
  assert.equal(match(rules, '/g/sample/console').dest, '/app-private');
  assert.equal(match(rules, '/g/sample').dest, '/app-shell');
});

test('signed-out redirects to login instead of a second shell', () => {
  for (const path of redirectToLogin) {
    const hit = match(rules, path);
    assert.equal(hit.dest, '/login');
    assert.equal(hit.code, 301);
    assert.equal(match(rules, `${path}/`).code, 301);
  }
});

test('static redirect rules are listed before dynamic ones, and there is no catch-all', () => {
  const firstDynamic = rules.findIndex((rule) => rule.dynamic);
  assert.ok(firstDynamic > 0);
  assert.ok(rules.slice(0, firstDynamic).every((rule) => !rule.dynamic));
  assert.ok(rules.slice(firstDynamic).every((rule) => rule.dynamic));
  assert.equal(rules.some((rule) => rule.source === '/*' || rule.source === '*'), false);
  const dynamicCount = rules.filter((rule) => rule.dynamic).length;
  assert.ok(dynamicCount <= 100, `${dynamicCount} dynamic redirects exceeds Cloudflare's limit`);
});

test('worker 404s unknown paths instead of serving the SPA shell', () => {
  assert.match(wrangler, /"not_found_handling": "404-page"/);
  assert.doesNotMatch(wrangler, /single-page-application/);
});

test('Angular route table is fully classified', () => {
  const classified = new Set([
    ...appShellRoutes.map((route) => route.pattern.slice(1)),
    ...redirectToLogin.map((path) => path.slice(1)),
  ]);
  const appPaths = uncommentedPaths(
    '../../frontend/apps/gameboard-app/src/app/app.routes.ts',
  );
  const missing = appPaths.filter((path) => path !== '' && !classified.has(path));
  assert.deepEqual(missing, [], `unclassified app routes: ${missing.join(', ')}`);

  const spaceChildren = uncommentedPaths(
    '../../frontend/libs/extensions/gameboard/runtime/src/lib/gameboard-routing.ts',
  ).filter((path) => path !== '');
  const spaceMissing = spaceChildren.filter(
    (path) => !classified.has(`space/:spaceType/:spaceID/${path}`),
  );
  assert.deepEqual(spaceMissing, [], `unclassified space routes: ${spaceMissing.join(', ')}`);
});

test('client noindex policy matches the public shell routes', () => {
  const patterns = publicPatternsFromPolicy();
  const isPublic = (path) => patterns.some((pattern) => pattern.test(path));
  for (const route of appShellRoutes) {
    const path = samplePath(route.pattern);
    assert.equal(
      isPublic(path),
      route.shell === 'public',
      `${path} policy public=${isPublic(path)} but shell is ${route.shell}`,
    );
  }
  for (const path of redirectToLogin) {
    assert.equal(isPublic(path), false, `${path} should be noindex`);
  }
  assert.equal(isPublic('/this-is-not-a-page'), false);
});

test('fixed public routes rewrite to a unique per-route shell, not the shared /app-shell', () => {
  assert.ok(staticPublicRouteMeta.length >= 4);
  for (const route of staticPublicRouteMeta) {
    const hit = match(rules, route.path);
    assert.ok(hit, `no redirect for ${route.path}`);
    assert.equal(hit.code, 200);
    assert.equal(hit.dest, route.shell);
    assert.notEqual(route.shell, '/app-shell');
    assert.equal(match(rules, route.shell), null, `${route.shell} should be a real file, not a rewrite`);
  }
});
