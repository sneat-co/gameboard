import assert from 'node:assert/strict';
import test from 'node:test';
import { shellHtml } from './assemble-app.mjs';

const indexHtml = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <title>gameboard-app</title>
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
});

test('refuses to inject a second robots meta', () => {
  const already = indexHtml.replace(
    '<head>',
    '<head><meta name="robots" content="noindex" />',
  );
  assert.throws(() => shellHtml(already, { noindex: true }), /robots meta/);
});
