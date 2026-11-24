import assert from 'node:assert/strict';
import test from 'node:test';
import {
  publicRouteShellHtml,
  shellHtml,
} from './assemble-app.mjs';
import {
  DEFAULT_DESCRIPTION,
  DEFAULT_TITLE,
  staticPublicRouteMeta,
} from './app-route-meta.mjs';

const indexHtml = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <title>Online basketball scoreboard — GameBoard.live</title>
    <meta
      name="description"
      content="An online basketball scoreboard you run from a phone, show on a gym screen, and share with spectators at clubs, schools and community games."
    />
    <base href="/" />
  </head>
  <body>
    <gameboard-root></gameboard-root>
  </body>
</html>
`;

test('public shell is the app document without a robots meta', () => {
  const html = shellHtml(indexHtml, { noindex: false });
  assert.equal(html, indexHtml);
  assert.doesNotMatch(html, /name="robots"/);
  assert.match(html, /<gameboard-root>/);
});

test('private shell adds a noindex robots meta in the head', () => {
  const html = shellHtml(indexHtml, { noindex: true });
  assert.match(html, /<head>\s*<meta name="robots" content="noindex" \/>/);
  assert.match(html, /<gameboard-root>/);
  assert.equal(html.match(/name="robots"/g)?.length, 1);
  assert.match(html, /<title>Online basketball scoreboard — GameBoard\.live<\/title>/);
});

test('refuses to inject a second robots meta', () => {
  const already = indexHtml.replace(
    '<head>',
    '<head><meta name="robots" content="noindex" />',
  );
  assert.throws(() => shellHtml(already, { noindex: true }), /robots meta/);
});

test('shared public shell can keep the default title and description', () => {
  const html = shellHtml(indexHtml, {
    noindex: false,
    title: DEFAULT_TITLE,
    description: DEFAULT_DESCRIPTION,
  });
  assert.match(html, new RegExp(`<title>${DEFAULT_TITLE}</title>`));
  assert.match(html, /name="description"/);
  assert.doesNotMatch(html, /rel="canonical"/);
  assert.doesNotMatch(html, /gameboard-app/);
});

test('each fixed public route gets a unique title, description and self-canonical', () => {
  const titles = new Set();
  const descriptions = new Set();
  const canonicals = new Set();
  for (const route of staticPublicRouteMeta) {
    const html = publicRouteShellHtml(indexHtml, route);
    assert.match(html, /<gameboard-root>/);
    assert.doesNotMatch(html, /name="robots"/);
    assert.doesNotMatch(html, /gameboard-app/);
    assert.match(html, new RegExp(`<title>${route.title.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}</title>`));
    assert.match(
      html,
      new RegExp(`name="description" content="${route.description.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}"`),
    );
    assert.match(
      html,
      new RegExp(`rel="canonical" href="https://gameboard.live${route.path}"`),
    );
    titles.add(route.title);
    descriptions.add(route.description);
    canonicals.add(route.path);
  }
  assert.equal(titles.size, staticPublicRouteMeta.length);
  assert.equal(descriptions.size, staticPublicRouteMeta.length);
  assert.equal(canonicals.size, staticPublicRouteMeta.length);
});

test('assemble-time titles include the target keywords for the main public routes', () => {
  const byPath = Object.fromEntries(
    staticPublicRouteMeta.map((route) => [route.path, route]),
  );
  assert.match(byPath['/game-invites/new'].title, /organize a basketball game/i);
  assert.match(byPath['/game-invites/new'].description, /basketball game invite/i);
  assert.match(byPath['/new-game'].title, /new basketball scoreboard/i);
  assert.match(byPath['/new-game'].description, /start a live scoreboard/i);
});
