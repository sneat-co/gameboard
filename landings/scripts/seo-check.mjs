// Asserts the Astro marketing build (before assemble-app.mjs). Run after
// `pnpm run build:landing`. Checks unique titles (max 60 chars, home includes
// "basketball scoreboard"), unique descriptions, matching og/twitter titles,
// self-canonicals, one <h1> per page, every built page listed, /guides in
// the sitemap, llms.txt, robots.txt, the sitemap alias, JSON-LD on the
// home page, and that the social image is a real 1200×630 PNG.
import { readFileSync, existsSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const dist = join(root, 'dist');
const site = 'https://gameboard.live';

const failures = [];
const fail = (message) => failures.push(message);

function read(path) {
  if (!existsSync(path)) {
    fail(`missing ${path}`);
    return '';
  }
  return readFileSync(path, 'utf8');
}

function decode(value) {
  return value
    .replace(/&amp;/g, '&')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'");
}

function attr(tag, name) {
  const quoted = tag.match(new RegExp(`\\s${name}\\s*=\\s*("([^"]*)"|'([^']*)')`, 'i'));
  if (quoted) return decode(quoted[2] ?? quoted[3] ?? '');
  const bare = tag.match(new RegExp(`\\s${name}\\s*=\\s*([^\\s>]+)`, 'i'));
  return bare ? decode(bare[1]) : null;
}

function tags(html, name) {
  return html.match(new RegExp(`<${name}\\b[^>]*>`, 'gi')) ?? [];
}

function metaContent(html, key, value) {
  const found = [];
  for (const tag of tags(html, 'meta')) {
    if (attr(tag, key) === value) found.push(attr(tag, 'content'));
  }
  return found;
}

/** Visible text of an HTML fragment. Skips tags without a replace that can reassemble them. */
function textContent(fragment) {
  let out = '';
  for (let i = 0; i < fragment.length; i += 1) {
    if (fragment[i] !== '<') {
      out += fragment[i];
      continue;
    }
    const end = fragment.indexOf('>', i + 1);
    if (end < 0) break;
    i = end;
  }
  return out.replace(/\s+/g, ' ').trim();
}

function pngSize(buf) {
  const sig = '89504e470d0a1a0a';
  if (buf.subarray(0, 8).toString('hex') !== sig) return null;
  if (buf.subarray(12, 16).toString('ascii') !== 'IHDR') return null;
  return { width: buf.readUInt32BE(16), height: buf.readUInt32BE(20) };
}

const pages = [
  {
    file: 'index.html',
    path: '/',
    indexable: true,
    jsonLd: ['Organization', 'WebSite', 'SoftwareApplication', 'FAQPage'],
    titleIncludes: 'online basketball scoreboard',
    descriptionIncludes: 'online basketball scoreboard',
  },
  {
    file: 'features.html',
    path: '/features',
    indexable: true,
    jsonLd: ['WebPage', 'BreadcrumbList'],
    titleIncludes: 'phone-controlled scoreboard',
    descriptionIncludes: 'phone-controlled scoreboard',
  },
  {
    file: 'about.html',
    path: '/about',
    indexable: true,
    jsonLd: ['AboutPage', 'Organization', 'BreadcrumbList'],
    titleIncludes: 'basketball scoreboard for clubs',
    descriptionIncludes: 'basketball scoreboard for clubs',
  },
  {
    file: 'about/tech-stack.html',
    path: '/about/tech-stack',
    indexable: true,
    jsonLd: ['AboutPage', 'BreadcrumbList'],
    titleIncludes: 'basketball scoreboard tech stack',
    descriptionIncludes: 'basketball scoreboard',
  },
  {
    file: 'pricing.html',
    path: '/pricing',
    indexable: true,
    jsonLd: ['WebPage', 'BreadcrumbList'],
    titleIncludes: 'basketball scoreboard',
    descriptionIncludes: 'basketball scoreboard for schools',
  },
  {
    file: 'contact.html',
    path: '/contact',
    indexable: true,
    jsonLd: ['ContactPage', 'BreadcrumbList'],
    titleIncludes: 'basketball scoreboard',
    descriptionIncludes: 'phone-controlled scoreboard',
  },
  {
    file: 'basketball-scoreboard.html',
    path: '/basketball-scoreboard',
    indexable: true,
    jsonLd: ['WebPage', 'BreadcrumbList'],
    titleIncludes: 'basketball scoreboard',
    descriptionIncludes: 'basketball scoreboard',
  },
  {
    file: 'online-scoreboard.html',
    path: '/online-scoreboard',
    indexable: true,
    jsonLd: ['WebPage', 'BreadcrumbList'],
    titleIncludes: 'online scoreboard',
    descriptionIncludes: 'online scoreboard',
  },
  {
    file: 'guides.html',
    path: '/guides',
    indexable: true,
    jsonLd: ['CollectionPage', 'BreadcrumbList'],
    titleIncludes: 'basketball scoreboard',
    descriptionIncludes: 'basketball scoreboard',
  },
  {
    file: 'guides/how-to-keep-score-basketball.html',
    path: '/guides/how-to-keep-score-basketball',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList'],
    titleIncludes: 'basketball scorekeeping',
    descriptionIncludes: 'basketball scorekeeping',
  },
  {
    file: 'guides/how-to-run-a-basketball-scoreboard.html',
    path: '/guides/how-to-run-a-basketball-scoreboard',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList', 'FAQPage'],
    titleIncludes: 'how to run a basketball scoreboard',
    descriptionIncludes: 'how to run a basketball scoreboard',
  },
  {
    file: 'guides/game-clock-vs-shot-clock.html',
    path: '/guides/game-clock-vs-shot-clock',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList'],
    titleIncludes: 'game clock vs shot clock',
    descriptionIncludes: 'game clock vs shot clock',
  },
  {
    file: 'guides/basketball-shot-clock.html',
    path: '/guides/basketball-shot-clock',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList', 'FAQPage'],
    titleIncludes: 'shot clock',
    descriptionIncludes: 'basketball shot clock',
  },
  {
    file: 'guides/basketball-clock-rules.html',
    path: '/guides/basketball-clock-rules',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList', 'FAQPage'],
    titleIncludes: 'when does the basketball clock stop',
    descriptionIncludes: 'when does the basketball clock stop',
  },
  {
    file: 'guides/how-to-read-a-basketball-scoreboard.html',
    path: '/guides/how-to-read-a-basketball-scoreboard',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList'],
    titleIncludes: 'how to read a basketball scoreboard',
    descriptionIncludes: 'basketball scoreboard',
  },
  {
    file: 'resources.html',
    path: '/resources',
    indexable: true,
    jsonLd: ['CollectionPage', 'BreadcrumbList'],
    titleIncludes: 'basketball scorekeeper',
    descriptionIncludes: 'basketball scorekeeper',
  },
  {
    file: 'resources/scorekeeper-checklist.html',
    path: '/resources/scorekeeper-checklist',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList'],
    titleIncludes: 'basketball scorekeeper checklist',
    descriptionIncludes: 'basketball scorekeeper checklist',
  },
  {
    file: 'resources/basketball-score-sheet.html',
    path: '/resources/basketball-score-sheet',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList'],
    titleIncludes: 'basketball score sheet',
    descriptionIncludes: 'basketball score sheet',
  },
  {
    file: 'for/schools.html',
    path: '/for/schools',
    indexable: true,
    jsonLd: ['WebPage', 'BreadcrumbList', 'FAQPage'],
    titleIncludes: 'classroom scoreboard',
    descriptionIncludes: 'classroom scoreboard',
  },
  {
    file: 'guides/phone-controlled-scoreboard.html',
    path: '/guides/phone-controlled-scoreboard',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList'],
    titleIncludes: 'scoreboard controller',
    descriptionIncludes: 'scoreboard controller',
  },
  {
    file: 'guides/share-live-scores.html',
    path: '/guides/share-live-scores',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList'],
    titleIncludes: 'live basketball score link',
    descriptionIncludes: 'share live basketball score',
  },
  {
    file: 'guides/scoreboard-without-hardware.html',
    path: '/guides/scoreboard-without-hardware',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList'],
    titleIncludes: 'scoreboard website',
    descriptionIncludes: 'scoreboard website',
  },
  {
    file: 'guides/tv-projector-scoreboard.html',
    path: '/guides/tv-projector-scoreboard',
    indexable: true,
    jsonLd: ['Article', 'BreadcrumbList'],
    titleIncludes: 'basketball scoreboard on tv',
    descriptionIncludes: 'basketball scoreboard on tv',
  },
  {
    file: 'compare/keepthescore.html',
    path: '/compare/keepthescore',
    indexable: true,
    jsonLd: ['WebPage', 'BreadcrumbList', 'FAQPage'],
    titleIncludes: 'gameboard.live vs keepthescore',
    descriptionIncludes: 'online basketball scoreboard',
  },
  {
    file: '404.html',
    path: '/404',
    indexable: false,
    titleIncludes: 'basketball scoreboard',
    descriptionIncludes: 'online basketball scoreboard',
  },
];

if (!existsSync(dist)) {
  fail(`no ${dist} — run pnpm run build:landing first`);
} else if (existsSync(join(dist, 'index.html')) && readFileSync(join(dist, 'index.html'), 'utf8').includes('<gameboard-root>')) {
  fail('dist/index.html is the app shell. Run SEO checks on the Astro build, before assemble-app.mjs.');
}

// Every page in the Astro build must be listed above, so a new guide cannot
// ship without its title, description, canonical, h1 and sitemap checks.
function htmlFiles(dir, prefix = '') {
  if (!existsSync(dir)) return [];
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const rel = prefix ? `${prefix}/${entry.name}` : entry.name;
    if (entry.isDirectory()) return entry.name === '_astro' ? [] : htmlFiles(join(dir, entry.name), rel);
    return entry.name.endsWith('.html') ? [rel] : [];
  });
}
const listed = new Set(pages.map((page) => page.file));
for (const file of htmlFiles(dist)) {
  if (!listed.has(file)) fail(`dist/${file} is not listed in scripts/seo-check.mjs pages`);
}

const titles = new Map();
const descriptions = new Map();

const liveFeatures = [
  'Live scoreboard controlled from a phone',
  'Big-screen display for a TV or projector',
  'Score and key game events recorded from a phone',
  'Team names when creating a game',
  'Shareable spectator link',
  'Public post-game recap',
  'Organizer console (sign-in required)',
  'Basketball game invites and parent RSVP',
  'Chess board (pass-and-play, computer, over-the-board clock)',
];

const siteUrlKeys = new Set(['url', 'item', '@id', 'mainEntityOfPage', 'image', 'logo']);

function graphNode(data, type) {
  return (data?.['@graph'] ?? []).find((node) => node['@type'] === type);
}

/** Organization nodes name Sneat Co., and on-site URLs stay canonical and extensionless. */
function assertJsonLdLocations(label, value) {
  if (Array.isArray(value)) {
    for (const item of value) assertJsonLdLocations(label, item);
    return;
  }
  if (!value || typeof value !== 'object') return;
  if (value['@type'] === 'Organization') {
    if (value.name !== 'Sneat Co.') {
      fail(`${label} Organization name should be Sneat Co., got ${value.name ?? 'none'}`);
    }
    if (value['@id'] !== `${site}/#organization`) {
      fail(`${label} Organization @id should be ${site}/#organization, got ${value['@id'] ?? 'none'}`);
    }
  }
  for (const [key, child] of Object.entries(value)) {
    if ((key === 'publisher' || key === 'author') && child && typeof child === 'object' && !Array.isArray(child)) {
      if (child['@id'] !== `${site}/#organization`) {
        fail(`${label} JSON-LD ${key} should reference ${site}/#organization`);
      }
    }
    if (siteUrlKeys.has(key) && typeof child === 'string') {
      if (!child.startsWith(`${site}/`) && child !== site) {
        fail(`${label} JSON-LD ${key} should stay on ${site}, got ${child}`);
      }
      if (child.includes('.html')) {
        fail(`${label} JSON-LD ${key} should be extensionless, got ${child}`);
      }
    } else {
      assertJsonLdLocations(label, child);
    }
  }
}

const marketingCrumbs = {
  '/features': 'Features',
  '/about': 'About',
  '/pricing': 'Pricing',
  '/contact': 'Contact',
};

for (const page of pages) {
  const html = read(join(dist, page.file));
  if (!html) continue;
  const label = page.path;

  const title = (html.match(/<title>([^<]*)<\/title>/i) ?? [])[1]?.trim() ?? '';
  if (!title) fail(`${label} is missing a title`);
  else if (titles.has(title)) fail(`${label} title duplicates ${titles.get(title)}: ${title}`);
  else titles.set(title, label);
  const titleLength = [...title].length;
  if (title && titleLength > 60) {
    fail(`${label} title is ${titleLength} chars (max 60): ${title}`);
  }
  if (page.titleIncludes && !title.toLowerCase().includes(page.titleIncludes)) {
    fail(`${label} title should include ${JSON.stringify(page.titleIncludes)}: ${title}`);
  }
  if (page.path === '/' && !title.toLowerCase().includes('basketball scoreboard')) {
    fail(`${label} title should include "basketball scoreboard": ${title}`);
  }
  if (page.path === '/basketball-scoreboard' && !title.includes('Basketball scoreboard')) {
    fail(`${label} title should contain "Basketball scoreboard": ${title}`);
  }
  if (page.path === '/basketball-scoreboard' && title.toLowerCase().includes('online')) {
    fail(`${label} title should target "basketball scoreboard", not the online variant: ${title}`);
  }

  const description = metaContent(html, 'name', 'description');
  if (description.length !== 1) fail(`${label} has ${description.length} meta descriptions`);
  const text = description[0] ?? '';
  const length = [...text].length;
  if (length < 120 || length > 160) {
    fail(`${label} description is ${length} chars (need 120–160): ${text}`);
  }
  if (text && descriptions.has(text)) {
    fail(`${label} description duplicates ${descriptions.get(text)}`);
  } else if (text) descriptions.set(text, label);
  if (page.descriptionIncludes && !text.toLowerCase().includes(page.descriptionIncludes)) {
    fail(`${label} description should include ${JSON.stringify(page.descriptionIncludes)}`);
  }

  const ogTitle = metaContent(html, 'property', 'og:title');
  if (ogTitle.length !== 1 || ogTitle[0] !== title) {
    fail(`${label} og:title should match the title, got ${ogTitle.join(', ') || 'none'}`);
  }
  const twitterTitle = metaContent(html, 'name', 'twitter:title');
  if (twitterTitle.length !== 1 || twitterTitle[0] !== title) {
    fail(`${label} twitter:title should match the title, got ${twitterTitle.join(', ') || 'none'}`);
  }

  const canonicals = tags(html, 'link')
    .filter((tag) => attr(tag, 'rel') === 'canonical')
    .map((tag) => attr(tag, 'href'));
  // Home matches sitemap trailingSlash: "never" (`https://gameboard.live`).
  const expected = page.path === '/' ? site : new URL(page.path, site).href;
  if (canonicals.length !== 1) fail(`${label} has ${canonicals.length} canonicals`);
  else if (canonicals[0] !== expected) {
    fail(`${label} canonical ${canonicals[0]} should be ${expected}`);
  }

  const image = metaContent(html, 'property', 'og:image');
  if (image.length !== 1 || image[0] !== `${site}/og.png`) {
    fail(`${label} og:image should be ${site}/og.png, got ${image.join(', ') || 'none'}`);
  }
  const imageAlt = metaContent(html, 'property', 'og:image:alt');
  if (imageAlt.length !== 1 || !imageAlt[0]) fail(`${label} is missing og:image:alt`);

  const robots = metaContent(html, 'name', 'robots');
  if (page.indexable) {
    if (robots.some((value) => /noindex/i.test(value ?? ''))) {
      fail(`${label} is indexable but sends noindex`);
    }
  } else if (!robots.some((value) => /noindex/i.test(value ?? ''))) {
    fail(`${label} should send noindex`);
  }

  const h1s = html.match(/<h1\b/gi) ?? [];
  if (h1s.length !== 1) fail(`${label} should have exactly one <h1>, found ${h1s.length}`);

  if (page.path === '/guides' && !html.includes('href="/guides/basketball-shot-clock"')) {
    fail(`${label} should list /guides/basketball-shot-clock`);
  }
  if (page.path === '/guides' && !html.includes('href="/guides/basketball-clock-rules"')) {
    fail(`${label} should list /guides/basketball-clock-rules`);
  }
  if (page.path === '/guides' && !html.includes('href="/guides/how-to-read-a-basketball-scoreboard"')) {
    fail(`${label} should list /guides/how-to-read-a-basketball-scoreboard`);
  }
  if (page.path === '/guides' && !html.includes('href="/guides/how-to-run-a-basketball-scoreboard"')) {
    fail(`${label} should list /guides/how-to-run-a-basketball-scoreboard`);
  }
  if (page.path === '/guides' && !html.includes('>how to run a basketball scoreboard</a>')) {
    fail(`${label} should link the run-scoreboard guide with anchor "how to run a basketball scoreboard"`);
  }
  if (
    page.path === '/basketball-scoreboard' &&
    !html.includes('href="/guides/how-to-read-a-basketball-scoreboard"')
  ) {
    fail(`${label} should link how to read a basketball scoreboard`);
  }
  if (
    page.path === '/basketball-scoreboard' &&
    !/<a href="\/">\s*online basketball scoreboard\s*<\/a>/i.test(html)
  ) {
    fail(`${label} should link to the homepage with anchor "online basketball scoreboard"`);
  }
  if (
    (page.path === '/guides/game-clock-vs-shot-clock' || page.path === '/guides/basketball-shot-clock') &&
    !html.includes('href="/guides/how-to-read-a-basketball-scoreboard"')
  ) {
    fail(`${label} should link /guides/how-to-read-a-basketball-scoreboard`);
  }
  if (
    page.path === '/guides/basketball-shot-clock' &&
    !html.toLowerCase().includes('basketball shot clock')
  ) {
    fail(`${label} should contain the basketball shot clock keyword`);
  }
  if (page.path === '/guides') {
    if (!html.includes('>Shot clock rules</a>')) {
      fail(`${label} should link the shot clock guide with anchor "Shot clock rules"`);
    }
  }
  if (
    page.path === '/' ||
    page.path === '/guides' ||
    page.path === '/guides/tv-projector-scoreboard' ||
    page.path === '/guides/scoreboard-without-hardware'
  ) {
    if (!html.includes('href="/for/schools"')) fail(`${label} should link /for/schools`);
    if (!html.toLowerCase().includes('scoreboard for schools and classrooms')) {
      fail(`${label} should link /for/schools with anchor "scoreboard for schools and classrooms"`);
    }
  }
  if (page.path === '/for/schools') {
    const schoolsCanonical = `${site}/for/schools`;
    if (canonicals.length !== 1 || canonicals[0] !== schoolsCanonical) {
      fail(`${label} canonical should stay ${schoolsCanonical}, got ${canonicals.join(', ') || 'none'}`);
    }
    if (!title.toLowerCase().includes('school basketball')) {
      fail(`${label} title should keep the school basketball focus: ${title}`);
    }
    if (!text.toLowerCase().includes('school basketball scoreboard')) {
      fail(`${label} description should include "school basketball scoreboard"`);
    }
    if (!text.toLowerCase().includes('interactive scoreboard')) {
      fail(`${label} description should include "interactive scoreboard"`);
    }
    if (!/\bPE\b/.test(text)) {
      fail(`${label} description should keep the PE focus: ${text}`);
    }
    for (const snippet of [
      'A school scoreboard is',
      'also called an interactive scoreboard',
      'A live scoreboard is',
      'The organizer console is',
      'The big-screen view is',
      'physical education (PE)',
      'television (TV)',
      'id="classroom-scoreboard"',
      'Home FT',
      'Away +2',
      'not what the console records',
      'href="/basketball-scoreboard"',
      'href="/guides/tv-projector-scoreboard"',
      'href="/features"',
      'Can I use GameBoard as a classroom scoreboard on an interactive whiteboard?',
    ]) {
      if (!html.includes(snippet)) fail(`${label} should include ${JSON.stringify(snippet)}`);
    }
  }
  if (page.path === '/') {
    if (!title.startsWith('Online basketball scoreboard')) {
      fail(`${label} title should start with "Online basketball scoreboard": ${title}`);
    }
    if (!/phone/i.test(title)) {
      fail(`${label} title should say the scoreboard runs from a phone: ${title}`);
    }
    for (const snippet of ['gym screen', 'share with spectators', 'community games']) {
      if (!text.toLowerCase().includes(snippet)) {
        fail(`${label} description should include ${JSON.stringify(snippet)}: ${text}`);
      }
    }
    if (/\bfree\b/i.test(`${title} ${text}`) || /\bpricing\b/i.test(text)) {
      fail(`${label} title or description should not mention price or free`);
    }
    if (canonicals.length !== 1 || canonicals[0] !== site) {
      fail(`${label} canonical should stay ${site}, got ${canonicals.join(', ') || 'none'}`);
    }
    const h1Html = (html.match(/<h1[^>]*>([\s\S]*?)<\/h1>/i) ?? [])[1] ?? '';
    const h1 = textContent(h1Html);
    if (h1 !== 'Online basketball scoreboard') {
      fail(`${label} h1 should stay "Online basketball scoreboard", got ${h1 || 'none'}`);
    }
    const afterH1 = html.slice(html.search(/<\/h1>/i));
    const firstP = afterH1.match(/<p\b[^>]*>([\s\S]*?)<\/p>/i)?.[1] ?? '';
    const firstText = textContent(firstP);
    for (const snippet of [
      'An online basketball scoreboard is a live score you run from a phone',
      'show on a gym screen, and share with spectators',
      'href="/features"',
      'href="/about"',
      'href="/for/schools"',
      'what a basketball scoreboard shows',
      'controlling the scoreboard from your phone',
      'covers game day step by step',
      'online basketball scoreboard in a web browser',
      'basketball scoreboard website',
      'instead of on dedicated hardware',
      'The organizer console is the phone screen the scorekeeper uses',
      'The big-screen view is the scoreboard shown on a',
      'television (TV)',
      'A spectator link is the public web address',
      'href="/basketball-scoreboard"',
      'href="/guides/scoreboard-without-hardware"',
      'href="/guides/tv-projector-scoreboard"',
      'href="/guides/share-live-scores"',
    ]) {
      const haystack = snippet.startsWith('href=') ? firstP : firstText;
      if (!haystack.includes(snippet)) {
        fail(`${label} first paragraph should include ${JSON.stringify(snippet)}`);
      }
    }
    if (/\bTV\b/.test(firstText) && !firstText.includes('television (TV)')) {
      fail(`${label} first paragraph should expand TV as television (TV)`);
    }
    if (!/<a\b[^>]*href="\/online-scoreboard"[^>]*>\s*online scoreboard\s*<\/a>/i.test(html)) {
      fail(`${label} should link /online-scoreboard with anchor "online scoreboard"`);
    }
    for (const question of [
      'What is an online basketball scoreboard?',
      'Do I need scoreboard hardware?',
      'Can I show the scoreboard on a TV or projector?',
      'Can spectators follow the score online?',
    ]) {
      if (!html.includes(question)) fail(`${label} should include FAQ ${JSON.stringify(question)}`);
    }
    for (const phrase of [
      'basketball scoreboard online',
      'online scoreboard',
      'basketball scoreboard website',
    ]) {
      if (!html.toLowerCase().includes(phrase)) {
        fail(`${label} should include ${JSON.stringify(phrase)}`);
      }
    }
  }
  if (page.path === '/guides/how-to-keep-score-basketball') {
    if (!title.toLowerCase().startsWith('basketball scorekeeping')) {
      fail(`${label} title should start with "Basketball scorekeeping": ${title}`);
    }
    if (!title.toLowerCase().includes('scorebook')) {
      fail(`${label} title should include "scorebook": ${title}`);
    }
    const scorebookCanonical = `${site}/guides/how-to-keep-score-basketball`;
    if (canonicals.length !== 1 || canonicals[0] !== scorebookCanonical) {
      fail(`${label} canonical should stay ${scorebookCanonical}, got ${canonicals.join(', ') || 'none'}`);
    }
    if (
      !text.toLowerCase().includes('basketball scorekeeping') ||
      !text.toLowerCase().includes('scorebook')
    ) {
      fail(`${label} description should include "basketball scorekeeping" and "scorebook": ${text}`);
    }
    if (!html.includes('id="how-to-fill-out-a-basketball-scorebook"')) {
      fail(`${label} should include the scorebook walkthrough section`);
    }
    const h1Html = (html.match(/<h1[^>]*>([\s\S]*?)<\/h1>/i) ?? [])[1] ?? '';
    const h1 = textContent(h1Html);
    if (!/^Basketball scorekeeping\b/.test(h1)) {
      fail(`${label} h1 should start with "Basketball scorekeeping", got ${h1 || 'none'}`);
    }
    const pageText = textContent(html);
    for (const snippet of [
      'Basketball scorekeeping means',
      'scorekeeper, also called the official scorer',
      'The scorebook is the official record',
      'score sheet',
      'The running score is',
      'A personal foul is',
      'A team foul is',
      'A timeout, written',
      'A period is',
      'International Basketball Federation',
      'National Federation of State High School Associations',
    ]) {
      if (!pageText.includes(snippet)) {
        fail(`${label} should include ${JSON.stringify(snippet)}`);
      }
    }
    for (const href of [
      'href="/resources/basketball-score-sheet"',
      'href="/resources/scorekeeper-checklist"',
      'href="/guides/how-to-read-a-basketball-scoreboard"',
      'href="/guides/game-clock-vs-shot-clock"',
      'href="/guides/how-to-run-a-basketball-scoreboard"',
      'href="https://togethered.app/en/activities/basketball/"',
    ]) {
      if (!html.includes(href)) {
        fail(`${label} should include ${href}`);
      }
    }
    if (!html.includes('Basketball scorekeeping basics')) {
      fail(`${label} should include the Basketball scorekeeping basics section`);
    }
    if (!html.includes('>ToGethered</a>')) {
      fail(`${label} should include the ToGethered basketball cross-link`);
    }
  }
  if (page.path === '/guides' && !html.includes('>Basketball scorekeeping</a>')) {
    fail(`${label} should link the keep-score guide with basketball scorekeeping anchor text`);
  }
  if (page.path === '/resources' && !html.includes('>Basketball scorekeeping</a>')) {
    fail(`${label} should link the keep-score guide with basketball scorekeeping anchor text`);
  }

  const ld = [...html.matchAll(/<script\b[^>]*type=["']application\/ld\+json["'][^>]*>([\s\S]*?)<\/script>/gi)]
    .map((match) => match[1]);
  if (page.jsonLd) {
    if (ld.length !== 1) fail(`${label} should have one JSON-LD script, found ${ld.length}`);
    else {
      let data;
      try {
        data = JSON.parse(ld[0]);
      } catch (error) {
        fail(`${label} JSON-LD is not valid JSON: ${error.message}`);
      }
      const types = (data?.['@graph'] ?? []).map((node) => node['@type']);
      for (const type of page.jsonLd) {
        if (!types.includes(type)) fail(`${label} JSON-LD is missing ${type}`);
      }
      if (data && JSON.stringify(data).includes('Alexander')) {
        fail(`${label} JSON-LD must not use a personal name for the organization`);
      }
      if (data) assertJsonLdLocations(label, data);
      if (page.path === '/') {
        const org = graphNode(data, 'Organization');
        if (org?.name !== 'Sneat Co.') fail(`${label} Organization name should be Sneat Co., got ${org?.name ?? 'none'}`);
        if (org?.email !== 'hello@gameboard.live') fail(`${label} Organization email is missing`);
        if (org?.url !== `${site}/`) fail(`${label} Organization url is missing`);
        const website = graphNode(data, 'WebSite');
        if (website?.name !== 'GameBoard.live') fail(`${label} WebSite name should stay GameBoard.live`);
        const app = graphNode(data, 'SoftwareApplication');
        if (app?.name !== 'GameBoard.live') {
          fail(`${label} SoftwareApplication name should stay GameBoard.live`);
        }
        const offer = app?.offers;
        const offerKeys = offer && !Array.isArray(offer) ? Object.keys(offer).sort() : [];
        if (
          Array.isArray(offer) ||
          offer?.['@type'] !== 'Offer' ||
          offer?.price !== '0' ||
          offer?.priceCurrency !== 'USD' ||
          offerKeys.join(',') !== '@type,price,priceCurrency'
        ) {
          fail(`${label} SoftwareApplication should offer only the live free tier at 0 USD`);
        }
        const listed = Array.isArray(app?.featureList) ? app.featureList : [];
        if (
          listed.length !== liveFeatures.length ||
          liveFeatures.some((feature, index) => listed[index] !== feature)
        ) {
          fail(`${label} SoftwareApplication featureList should stay the live features`);
        }
        const faq = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'FAQPage');
        const questions = faq?.mainEntity ?? [];
        const requiredQuestions = [
          'What is an online basketball scoreboard?',
          'Do I need scoreboard hardware?',
          'Can I show the scoreboard on a TV or projector?',
          'Can spectators follow the score online?',
        ];
        const names = questions.map((question) => question.name);
        for (const question of requiredQuestions) {
          if (!names.includes(question)) {
            fail(`${label} FAQ JSON-LD is missing ${JSON.stringify(question)}`);
          }
        }
        if (faq?.['@id'] !== `${site}/#faq`) {
          fail(`${label} FAQ JSON-LD @id should be ${site}/#faq, got ${faq?.['@id'] ?? 'none'}`);
        }
        for (const question of questions) {
          const answer = question.acceptedAnswer;
          if (
            question['@type'] !== 'Question' ||
            answer?.['@type'] !== 'Answer' ||
            typeof answer.text !== 'string' ||
            !answer.text.trim()
          ) {
            fail(`${label} FAQ JSON-LD answer is missing for ${question.name ?? 'an entry'}`);
            continue;
          }
          if (/\bfree\b/i.test(answer.text) || /\bpricing\b/i.test(answer.text) || /\$\d/.test(answer.text)) {
            fail(`${label} FAQ JSON-LD answer should not mention price or free: ${question.name}`);
          }
        }
        const what = questions.find((question) => question.name === requiredQuestions[0]);
        if (what && !what.acceptedAnswer?.text?.includes('web browser')) {
          fail(`${label} FAQ JSON-LD should define an online basketball scoreboard as a browser board`);
        }
        if (what && /is a basketball scoreboard that runs/i.test(what.acceptedAnswer?.text ?? '')) {
          fail(`${label} FAQ JSON-LD should not redefine the homepage as a bare basketball scoreboard`);
        }
        if (what && !what.acceptedAnswer?.text?.includes('basketball scoreboard online')) {
          fail(`${label} FAQ JSON-LD should keep "basketball scoreboard online"`);
        }
        const hardware = questions.find((question) => question.name === requiredQuestions[1]);
        if (hardware && !hardware.acceptedAnswer?.text?.includes('dedicated scoreboard hardware')) {
          fail(`${label} hardware FAQ should describe dedicated scoreboard hardware`);
        }
        if (hardware && !/shot clock/i.test(hardware.acceptedAnswer?.text ?? '')) {
          fail(`${label} hardware FAQ should say there is no shot clock`);
        }
        const display = questions.find((question) => question.name === requiredQuestions[2]);
        if (display && !display.acceptedAnswer?.text?.includes('?display=big')) {
          fail(`${label} TV FAQ should describe the big-screen view`);
        }
        const spectators = questions.find((question) => question.name === requiredQuestions[3]);
        if (spectators && !spectators.acceptedAnswer?.text?.includes('public page')) {
          fail(`${label} spectator FAQ should say the link opens the public page`);
        }
        if (spectators && !/without signing in/i.test(spectators.acceptedAnswer?.text ?? '')) {
          fail(`${label} spectator FAQ should say the link opens without signing in`);
        }
      }
      if (marketingCrumbs[page.path]) {
        const pageType = page.path === '/about' ? 'AboutPage' : page.path === '/contact' ? 'ContactPage' : 'WebPage';
        const node = graphNode(data, pageType);
        const pageUrl = `${site}${page.path}`;
        if (node?.url !== pageUrl) {
          fail(`${label} JSON-LD ${pageType} url should be ${pageUrl}, got ${node?.url ?? 'none'}`);
        }
        if (node?.name !== title) fail(`${label} JSON-LD ${pageType} name should match the title`);
        if (node?.['@id'] !== `${pageUrl}#webpage`) {
          fail(`${label} JSON-LD ${pageType} @id should be ${pageUrl}#webpage`);
        }
        if (node?.isPartOf?.['@id'] !== `${site}/#website`) {
          fail(`${label} JSON-LD should belong to ${site}/#website`);
        }
        const crumbs = graphNode(data, 'BreadcrumbList')?.itemListElement ?? [];
        const expectedCrumbs = [
          { name: 'Home', item: `${site}/` },
          { name: marketingCrumbs[page.path], item: pageUrl },
        ];
        if (crumbs.length !== expectedCrumbs.length) {
          fail(`${label} BreadcrumbList should have ${expectedCrumbs.length} items, found ${crumbs.length}`);
        } else {
          expectedCrumbs.forEach((crumb, index) => {
            const item = crumbs[index];
            if (
              item?.['@type'] !== 'ListItem' ||
              item.position !== index + 1 ||
              item.name !== crumb.name ||
              item.item !== crumb.item
            ) {
              fail(`${label} breadcrumb ${index + 1} should be ${crumb.name} → ${crumb.item}`);
            }
          });
        }
        if (page.path !== '/about' && types.includes('FAQPage')) {
          fail(`${label} should not add FAQPage without a visible FAQ`);
        }
        if (page.path === '/pricing' && types.includes('Offer')) {
          fail(`${label} JSON-LD must not invent offers for unfinished tiers`);
        }
        if (page.path === '/about') {
          const aboutOrg = graphNode(data, 'Organization');
          if (
            aboutOrg?.name !== 'Sneat Co.' ||
            aboutOrg?.url !== `${site}/` ||
            aboutOrg?.email !== 'hello@gameboard.live'
          ) {
            fail(`${label} Organization should be Sneat Co. at ${site}/`);
          }
        }
      }
      if (page.path === '/basketball-scoreboard') {
        const webPage = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'WebPage');
        if (webPage?.name !== title) {
          fail(`${label} JSON-LD WebPage name should match the title, got ${webPage?.name ?? 'none'}`);
        }
        const boardCanonical = `${site}/basketball-scoreboard`;
        if (canonicals.length !== 1 || canonicals[0] !== boardCanonical) {
          fail(`${label} canonical should stay ${boardCanonical}, got ${canonicals.join(', ') || 'none'}`);
        }
        if (!title.startsWith('Basketball scoreboard')) {
          fail(`${label} title should start with "Basketball scoreboard": ${title}`);
        }
        const titleLen = [...title].length;
        if (titleLen < 55 || titleLen > 60) {
          fail(`${label} title should be 55–60 chars, got ${titleLen}: ${title}`);
        }
        const h1Html = (html.match(/<h1[^>]*>([\s\S]*?)<\/h1>/i) ?? [])[1] ?? '';
        const h1 = textContent(h1Html);
        if (!/^Basketball scoreboard\b/.test(h1)) {
          fail(`${label} h1 should start with "Basketball scoreboard", got ${h1 || 'none'}`);
        }
        const afterH1 = html.slice(html.search(/<\/h1>/i));
        const firstP = afterH1.match(/<p\b[^>]*>([\s\S]*?)<\/p>/i)?.[1] ?? '';
        const firstText = textContent(firstP);
        if (!/^A basketball scoreboard is\b/.test(firstText)) {
          fail(`${label} first paragraph should define a basketball scoreboard: ${firstText}`);
        }
        for (const snippet of [
          'href="/guides/how-to-read-a-basketball-scoreboard"',
          'href="/guides/basketball-shot-clock"',
          'href="/guides/game-clock-vs-shot-clock"',
          'href="/guides/tv-projector-scoreboard"',
          'href="/for/schools"',
          'television (TV)',
          'physical education (PE)',
        ]) {
          const haystack = snippet.startsWith('href=') ? firstP : firstText;
          if (!haystack.includes(snippet)) {
            fail(`${label} first paragraph should include ${JSON.stringify(snippet)}`);
          }
        }
        if (/\bTV\b/.test(firstText) && !firstText.includes('television (TV)')) {
          fail(`${label} first paragraph should expand TV as television (TV)`);
        }
        if (/\bPE\b/.test(firstText) && !firstText.includes('physical education (PE)')) {
          fail(`${label} first paragraph should expand PE as physical education (PE)`);
        }
        for (const snippet of [
          'Scoreboard for a basketball game',
          'Team scores',
          'Period or quarter',
          'Game clock',
          'Shot clock',
          'Team fouls',
          'Timeouts',
          'Possession arrow',
          'International Basketball Federation',
          'National Basketball Association',
          'National Federation of State High School Associations',
          'https://togethered.app/en/activities/basketball/',
          'Need players for a weekly pickup game?',
        ]) {
          if (!html.includes(snippet)) fail(`${label} should include ${JSON.stringify(snippet)}`);
        }
        if (/coming soon|not[- ]ready|pre-launch/i.test(html)) {
          fail(`${label} should not use not-ready, coming-soon or pre-launch wording`);
        }
      }
      if (page.path === '/guides/basketball-shot-clock') {
        if (!title.startsWith('Shot clock')) {
          fail(`${label} title should start with "Shot clock": ${title}`);
        }
        if (!title.includes('24, 30 or 35')) {
          fail(`${label} title should state the 24, 30 or 35 second lengths: ${title}`);
        }
        const shotCanonical = `${site}/guides/basketball-shot-clock`;
        if (canonicals.length !== 1 || canonicals[0] !== shotCanonical) {
          fail(`${label} canonical should stay ${shotCanonical}, got ${canonicals.join(', ') || 'none'}`);
        }
        for (const snippet of ['24 seconds', '30', '35', 'shot clock violation']) {
          if (!text.toLowerCase().includes(snippet.toLowerCase())) {
            fail(`${label} description should include ${JSON.stringify(snippet)}: ${text}`);
          }
        }
        const h1Html = (html.match(/<h1[^>]*>([\s\S]*?)<\/h1>/i) ?? [])[1] ?? '';
        const h1 = textContent(h1Html);
        if (!/^Shot clock\b/.test(h1) || !/basketball/i.test(h1)) {
          fail(`${label} h1 should start with "Shot clock" and keep basketball, got ${h1 || 'none'}`);
        }
        const article = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'Article');
        if (article?.headline !== h1) {
          fail(`${label} JSON-LD headline should match the h1, got ${article?.headline ?? 'none'}`);
        }
        if (article?.datePublished !== '2026-12-07') {
          fail(`${label} JSON-LD datePublished should stay 2026-12-07, got ${article?.datePublished ?? 'none'}`);
        }
        if (article?.dateModified !== '2026-12-22') {
          fail(`${label} JSON-LD dateModified should be 2026-12-22, got ${article?.dateModified ?? 'none'}`);
        }
        if (article?.mainEntityOfPage !== shotCanonical) {
          fail(`${label} JSON-LD mainEntityOfPage should stay ${shotCanonical}`);
        }
        const crumbs = graphNode(data, 'BreadcrumbList')?.itemListElement ?? [];
        const lastCrumb = crumbs[crumbs.length - 1];
        if (lastCrumb?.name !== 'Shot clock in basketball') {
          fail(`${label} last breadcrumb should be "Shot clock in basketball", got ${lastCrumb?.name ?? 'none'}`);
        }
        const afterH1 = html.slice(html.search(/<\/h1>/i));
        const firstP = afterH1.match(/<p\b[^>]*>([\s\S]*?)<\/p>/i)?.[1] ?? '';
        const firstText = textContent(firstP);
        for (const snippet of [
          'A shot clock is',
          'A game clock is',
          'Possession is',
          'A violation is',
          'International Basketball Federation',
          'National Basketball Association',
          'National Collegiate Athletic Association',
          'National Federation of State High School Associations',
        ]) {
          if (!firstText.includes(snippet)) {
            fail(`${label} first paragraph should include ${JSON.stringify(snippet)}`);
          }
        }
        for (const href of [
          'href="/guides/game-clock-vs-shot-clock"',
          'href="/guides/how-to-read-a-basketball-scoreboard"',
          'href="/guides/how-to-keep-score-basketball"',
        ]) {
          if (!firstP.includes(href)) {
            fail(`${label} first paragraph should include ${href}`);
          }
        }
        const secondP = [...afterH1.matchAll(/<p\b[^>]*>([\s\S]*?)<\/p>/gi)][1]?.[1] ?? '';
        const secondText = textContent(secondP);
        if (!/^Quick answer:/.test(secondText)) {
          fail(`${label} second paragraph should be the Quick answer, got ${secondText || 'none'}`);
        }
        for (const snippet of ['24 seconds', '30 seconds', '35 seconds', '14 seconds', '20 seconds']) {
          if (!secondText.includes(snippet)) {
            fail(`${label} Quick answer should include ${JSON.stringify(snippet)}`);
          }
        }
        const faq = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'FAQPage');
        const questions = faq?.mainEntity ?? [];
        const requiredQuestions = [
          'How long is the shot clock in basketball?',
          'When does the basketball shot clock reset?',
          'What happens on a shot clock violation?',
          'Who operates the shot clock?',
          'Does every basketball game use a shot clock?',
        ];
        const names = questions.map((question) => question.name);
        for (const question of requiredQuestions) {
          if (!names.includes(question)) {
            fail(`${label} FAQ JSON-LD is missing ${JSON.stringify(question)}`);
          }
          if (!html.includes(question)) {
            fail(`${label} should include visible FAQ ${JSON.stringify(question)}`);
          }
        }
        if (faq?.['@id'] !== `${shotCanonical}#faq`) {
          fail(`${label} FAQ JSON-LD @id should be ${shotCanonical}#faq, got ${faq?.['@id'] ?? 'none'}`);
        }
        for (const question of questions) {
          const answer = question.acceptedAnswer;
          if (
            question['@type'] !== 'Question' ||
            answer?.['@type'] !== 'Answer' ||
            typeof answer.text !== 'string' ||
            !answer.text.trim()
          ) {
            fail(`${label} FAQ JSON-LD answer is missing for ${question.name ?? 'an entry'}`);
            continue;
          }
          if (!html.includes(answer.text)) {
            fail(`${label} FAQ JSON-LD answer should match the visible text for ${question.name}`);
          }
        }
        if (
          !html.includes('togethered.app/en/activities/basketball/') ||
          !html.includes('>ToGethered</a>')
        ) {
          fail(`${label} should include the ToGethered basketball cross-link`);
        }
      }
      if (page.path === '/guides/phone-controlled-scoreboard') {
        if (!html.includes('href="/guides/how-to-run-a-basketball-scoreboard"')) {
          fail(`${label} should link /guides/how-to-run-a-basketball-scoreboard`);
        }
        if (!html.includes('href="/online-scoreboard"')) {
          fail(`${label} should link /online-scoreboard`);
        }
      }
      if (page.path === '/guides/scoreboard-without-hardware') {
        if (!html.includes('href="/online-scoreboard"')) {
          fail(`${label} should link /online-scoreboard`);
        }
      }
      if (page.path === '/online-scoreboard') {
        const webPage = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'WebPage');
        if (webPage?.name !== title) {
          fail(`${label} JSON-LD WebPage name should match the title, got ${webPage?.name ?? 'none'}`);
        }
        const onlineCanonical = `${site}/online-scoreboard`;
        if (canonicals.length !== 1 || canonicals[0] !== onlineCanonical) {
          fail(`${label} canonical should stay ${onlineCanonical}, got ${canonicals.join(', ') || 'none'}`);
        }
        if (!title.toLowerCase().includes('online scoreboard')) {
          fail(`${label} title should include "online scoreboard": ${title}`);
        }
        const h1Html = (html.match(/<h1[^>]*>([\s\S]*?)<\/h1>/i) ?? [])[1] ?? '';
        const h1 = textContent(h1Html);
        if (!/^Online scoreboard\b/.test(h1)) {
          fail(`${label} h1 should start with "Online scoreboard", got ${h1 || 'none'}`);
        }
        const afterH1 = html.slice(html.search(/<\/h1>/i));
        const firstP = afterH1.match(/<p\b[^>]*>([\s\S]*?)<\/p>/i)?.[1] ?? '';
        const firstText = textContent(firstP);
        if (!/^An online scoreboard is\b/.test(firstText)) {
          fail(`${label} first paragraph should define an online scoreboard: ${firstText}`);
        }
        for (const snippet of [
          'A scoreboard controller is',
          'A display screen is',
          'A spectator link is',
          'television (TV)',
          'built for basketball today',
        ]) {
          if (!firstText.includes(snippet)) {
            fail(`${label} first paragraph should include ${JSON.stringify(snippet)}`);
          }
        }
        for (const href of [
          'href="/guides/phone-controlled-scoreboard"',
          'href="/guides/tv-projector-scoreboard"',
          'href="/guides/share-live-scores"',
          'href="/basketball-scoreboard"',
        ]) {
          if (!firstP.includes(href)) {
            fail(`${label} first paragraph should include ${href}`);
          }
        }
        if (/\bTV\b/.test(firstText) && !firstText.includes('television (TV)')) {
          fail(`${label} first paragraph should expand TV as television (TV)`);
        }
        if (/\bPE\b/.test(html) && !html.includes('physical education (PE)')) {
          fail(`${label} should expand PE as physical education (PE)`);
        }
        for (const snippet of [
          'href="/guides/scoreboard-without-hardware"',
          'href="/resources/basketball-score-sheet"',
          'href="/for/schools"',
          'href="/compare/keepthescore"',
          'href="/pricing"',
          'https://togethered.app/en/activities/basketball/',
          'Need players for a weekly pickup game?',
          'built for basketball today',
        ]) {
          if (!html.includes(snippet)) fail(`${label} should include ${JSON.stringify(snippet)}`);
        }
        if (/\b(gaelic football|hurling|soccer|rugby|american football)\b/i.test(html) &&
            !/built for basketball today/i.test(html)) {
          fail(`${label} should not claim multi-sport scoring`);
        }
        if (/game[- ]show|trivia|quiz/i.test(html) && !/not what the console records/i.test(html)) {
          fail(`${label} should not target game-show, trivia or quiz uses`);
        }
        if (types.includes('FAQPage')) {
          fail(`${label} should not add FAQPage without a visible FAQ`);
        }
      }
      if (page.path === '/guides/how-to-read-a-basketball-scoreboard') {
        const article = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'Article');
        if (article?.datePublished !== '2026-12-09') {
          fail(`${label} JSON-LD datePublished should be 2026-12-09, got ${article?.datePublished ?? 'none'}`);
        }
        if (article?.headline !== 'How to read a basketball scoreboard') {
          fail(`${label} JSON-LD headline should match the guide heading`);
        }
        const readCanonical = `${site}/guides/how-to-read-a-basketball-scoreboard`;
        if (article?.mainEntityOfPage !== readCanonical) {
          fail(`${label} JSON-LD mainEntityOfPage should be ${readCanonical}`);
        }
        for (const href of [
          'href="/guides/game-clock-vs-shot-clock"',
          'href="/guides/basketball-shot-clock"',
          'href="/guides/how-to-keep-score-basketball"',
          'href="/basketball-scoreboard"',
        ]) {
          if (!html.includes(href)) fail(`${label} should include ${href}`);
        }
      }
      if (page.path === '/guides/how-to-run-a-basketball-scoreboard') {
        const runCanonical = `${site}/guides/how-to-run-a-basketball-scoreboard`;
        if (canonicals.length !== 1 || canonicals[0] !== runCanonical) {
          fail(`${label} canonical should be ${runCanonical}, got ${canonicals.join(', ') || 'none'}`);
        }
        if (!title.toLowerCase().includes('how to run a basketball scoreboard')) {
          fail(`${label} title should include "how to run a basketball scoreboard": ${title}`);
        }
        if (!text.toLowerCase().includes('how to run a basketball scoreboard')) {
          fail(`${label} description should include "how to run a basketball scoreboard": ${text}`);
        }
        const h1Html = (html.match(/<h1[^>]*>([\s\S]*?)<\/h1>/i) ?? [])[1] ?? '';
        const h1 = textContent(h1Html);
        if (h1 !== 'How to run a basketball scoreboard') {
          fail(`${label} h1 should be "How to run a basketball scoreboard", got ${h1 || 'none'}`);
        }
        const article = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'Article');
        if (article?.headline !== h1) {
          fail(`${label} JSON-LD headline should match the h1, got ${article?.headline ?? 'none'}`);
        }
        if (article?.mainEntityOfPage !== runCanonical) {
          fail(`${label} JSON-LD mainEntityOfPage should be ${runCanonical}`);
        }
        if (!article?.datePublished) {
          fail(`${label} JSON-LD datePublished is missing`);
        }
        for (const href of [
          'href="/guides/how-to-keep-score-basketball"',
          'href="/guides/game-clock-vs-shot-clock"',
          'href="/guides/basketball-shot-clock"',
          'href="/guides/how-to-read-a-basketball-scoreboard"',
          'href="/guides/phone-controlled-scoreboard"',
          'href="/guides/tv-projector-scoreboard"',
          'href="/guides/scoreboard-without-hardware"',
          'href="/resources/basketball-score-sheet"',
          'href="https://togethered.app/en/activities/basketball/"',
        ]) {
          if (!html.includes(href)) fail(`${label} should include ${href}`);
        }
        const faq = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'FAQPage');
        const questions = faq?.mainEntity ?? [];
        if (!questions.length) {
          fail(`${label} FAQ JSON-LD should include the visible questions`);
        }
        if (faq?.['@id'] !== `${runCanonical}#faq`) {
          fail(`${label} FAQ JSON-LD @id should be ${runCanonical}#faq, got ${faq?.['@id'] ?? 'none'}`);
        }
        for (const question of questions) {
          const answer = question.acceptedAnswer;
          if (
            question['@type'] !== 'Question' ||
            typeof question.name !== 'string' ||
            !question.name.trim() ||
            answer?.['@type'] !== 'Answer' ||
            typeof answer.text !== 'string' ||
            !answer.text.trim()
          ) {
            fail(`${label} FAQ JSON-LD answer is missing for ${question.name ?? 'an entry'}`);
            continue;
          }
          if (!html.includes(question.name)) {
            fail(`${label} should include visible FAQ ${JSON.stringify(question.name)}`);
          }
          if (!html.includes(answer.text)) {
            fail(`${label} FAQ JSON-LD answer should match the visible text for ${question.name}`);
          }
        }
      }
      if (page.path === '/guides/how-to-keep-score-basketball') {
        const article = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'Article');
        if (article?.datePublished !== '2026-11-23') {
          fail(`${label} JSON-LD datePublished should stay 2026-11-23, got ${article?.datePublished ?? 'none'}`);
        }
        if (article?.dateModified !== '2026-12-30') {
          fail(`${label} JSON-LD dateModified should be 2026-12-30, got ${article?.dateModified ?? 'none'}`);
        }
        if (article?.headline !== 'Basketball scorekeeping: a guide for volunteer scorers') {
          fail(`${label} JSON-LD headline should match the h1, got ${article?.headline ?? 'none'}`);
        }
        if (article?.mainEntityOfPage !== `${site}/guides/how-to-keep-score-basketball`) {
          fail(`${label} JSON-LD mainEntityOfPage should stay the existing guide URL`);
        }
      }
      if (page.path === '/for/schools') {
        const webPage = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'WebPage');
        if (webPage?.url !== `${site}/for/schools`) {
          fail(`${label} JSON-LD WebPage url should stay ${site}/for/schools`);
        }
        const faq = (data?.['@graph'] ?? []).find((node) => node['@type'] === 'FAQPage');
        const questions = faq?.mainEntity ?? [];
        const requiredQuestions = [
          'Can I use GameBoard as a classroom scoreboard on an interactive whiteboard?',
          'Can I use this classroom scoreboard for a game that is not basketball?',
        ];
        const names = questions.map((question) => question.name);
        for (const question of requiredQuestions) {
          if (!names.includes(question)) {
            fail(`${label} FAQ JSON-LD is missing ${JSON.stringify(question)}`);
          }
        }
        for (const question of questions) {
          const answer = question.acceptedAnswer;
          if (
            question['@type'] !== 'Question' ||
            answer?.['@type'] !== 'Answer' ||
            typeof answer.text !== 'string' ||
            !answer.text.trim()
          ) {
            fail(`${label} FAQ JSON-LD answer is missing for ${question.name ?? 'an entry'}`);
          }
        }
        const whiteboard = questions.find((question) => question.name === requiredQuestions[0]);
        if (whiteboard && !whiteboard.acceptedAnswer?.text?.includes('interactive whiteboard')) {
          fail(`${label} whiteboard FAQ answer should describe the interactive whiteboard`);
        }
        const limit = questions.find((question) => question.name === requiredQuestions[1]);
        if (limit && !limit.acceptedAnswer?.text?.includes('two teams')) {
          fail(`${label} non-basketball FAQ answer should say the console records two teams`);
        }
        if (limit && !/quiz/i.test(limit.acceptedAnswer?.text ?? '')) {
          fail(`${label} non-basketball FAQ answer should say a quiz is not recorded`);
        }
      }
    }
  } else if (ld.length) {
    fail(`${label} should not include JSON-LD`);
  }
}

const ogPath = join(dist, 'og.png');
if (!existsSync(ogPath)) fail('dist/og.png is missing');
else {
  const size = pngSize(readFileSync(ogPath));
  if (!size) fail('dist/og.png is not a PNG');
  else if (size.width !== 1200 || size.height !== 630) {
    fail(`dist/og.png is ${size.width}x${size.height}, need 1200x630`);
  }
}

const llms = read(join(dist, 'llms.txt'));
if (llms) {
  if (llms.includes('<gameboard-root>') || /<html/i.test(llms)) {
    fail('llms.txt looks like HTML, not plain text');
  }
  const required = [
    'Phone-controlled sports scoreboards',
    `${site}/`,
    `${site}/features`,
    `${site}/pricing`,
    `${site}/about`,
    `${site}/contact`,
    `${site}/guides`,
    `${site}/online-scoreboard`,
    `${site}/basketball-scoreboard`,
    `${site}/guides/basketball-shot-clock`,
    `${site}/guides/how-to-read-a-basketball-scoreboard`,
    `${site}/guides/how-to-keep-score-basketball`,
    'Basketball scorekeeping',
    `${site}/guides/how-to-run-a-basketball-scoreboard`,
    'How to run a basketball scoreboard',
    `${site}/guides/phone-controlled-scoreboard`,
    `${site}/guides/share-live-scores`,
    `${site}/guides/tv-projector-scoreboard`,
    `${site}/new-game`,
    `${site}/g/{gameID}`,
    `${site}/chess`,
    'hello@gameboard.live',
    'placeholder',
    'TBC',
    '$0',
  ];
  for (const snippet of required) {
    if (!llms.includes(snippet)) fail(`llms.txt is missing ${JSON.stringify(snippet)}`);
  }
  const banned = [
    /open[\s-]?source/i,
    /github\.com/i,
    /\b\d{2,}%/,
    /\b(million|thousand|customers)\b/i,
  ];
  for (const pattern of banned) {
    if (pattern.test(llms)) fail(`llms.txt matches banned pattern ${pattern}`);
  }
}

const robots = read(join(dist, 'robots.txt'));
if (robots) {
  const groups = [];
  const sitemaps = [];
  let current = null;
  for (const raw of robots.split('\n')) {
    const line = raw.split('#')[0].trim();
    if (!line) continue;
    const sep = line.indexOf(':');
    if (sep < 0) {
      fail(`robots.txt has a line without a colon: ${line}`);
      continue;
    }
    const key = line.slice(0, sep).trim().toLowerCase();
    const value = line.slice(sep + 1).trim();
    if (key === 'user-agent') {
      if (!current || current.rules.length) {
        current = { agents: [], rules: [] };
        groups.push(current);
      }
      current.agents.push(value.toLowerCase());
    } else if (key === 'sitemap') sitemaps.push(value);
    else if (!current) fail(`robots.txt rule before any user-agent: ${line}`);
    else current.rules.push({ key, value });
  }
  if (!groups.some((group) => group.agents.includes('*'))) fail('robots.txt has no User-agent: *');
  for (const agent of ['gptbot', 'claudebot', 'google-extended', 'ccbot', 'bytespider', 'amazonbot', 'anthropic-ai']) {
    if (!groups.some((group) => group.agents.includes(agent))) {
      fail(`robots.txt does not name ${agent}`);
    }
  }
  for (const group of groups) {
    const allows = group.rules.filter((rule) => rule.key === 'allow' && rule.value === '/');
    const disallows = group.rules.filter((rule) => rule.key === 'disallow');
    if (!allows.length) fail(`robots.txt group ${group.agents.join(', ')} does not Allow: /`);
    if (disallows.length) fail(`robots.txt group ${group.agents.join(', ')} has Disallow`);
  }
  if (sitemaps.length !== 1 || sitemaps[0] !== `${site}/sitemap-index.xml`) {
    fail(`robots.txt sitemap should be ${site}/sitemap-index.xml, got ${sitemaps.join(', ') || 'none'}`);
  }
}

const sitemapIndex = read(join(dist, 'sitemap-index.xml'));
if (sitemapIndex && !sitemapIndex.includes(`${site}/sitemap-0.xml`)) {
  fail('sitemap-index.xml does not point at sitemap-0.xml');
}
const sitemap = read(join(dist, 'sitemap-0.xml'));
if (sitemap) {
  // The site root is the same URL with or without its trailing slash (its
  // path is always "/"); @astrojs/sitemap writes it with one since astro 7.4.13.
  const locs = [...sitemap.matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) =>
    match[1] === `${site}/` ? site : match[1],
  );
  const expected = pages
    .filter((page) => page.indexable)
    .map((page) => (page.path === '/' ? site : new URL(page.path, site).href));
  for (const url of expected) {
    if (!locs.includes(url)) fail(`sitemap is missing ${url}`);
  }
  for (const url of locs) {
    if (url.includes('/404')) fail(`sitemap includes ${url}`);
    if (!expected.includes(url)) fail(`sitemap has an unexpected URL ${url}`);
  }
}

if (sitemap && !sitemap.includes(`<loc>${site}/guides</loc>`)) fail('sitemap is missing /guides');
if (sitemap) {
  const lastmods = [...sitemap.matchAll(/<url>([\s\S]*?)<\/url>/g)].map((match) => {
    const block = match[1];
    const loc = (block.match(/<loc>([^<]+)<\/loc>/) ?? [])[1] ?? '';
    const lastmod = (block.match(/<lastmod>([^<]+)<\/lastmod>/) ?? [])[1] ?? '';
    return { loc: loc === `${site}/` ? site : loc, lastmod };
  });
  for (const url of [site, `${site}/basketball-scoreboard`]) {
    const entry = lastmods.find((item) => item.loc === url);
    if (!entry?.lastmod) fail(`sitemap should set lastmod for ${url}`);
    else if (!entry.lastmod.startsWith('2026-12-21')) {
      fail(`sitemap lastmod for ${url} should be 2026-12-21, got ${entry.lastmod}`);
    }
  }
}

{
  const homeHtml = read(join(dist, 'index.html'));
  const boardHtml = read(join(dist, 'basketball-scoreboard.html'));
  if (homeHtml && boardHtml) {
    const homeTitle = (homeHtml.match(/<title>([^<]*)<\/title>/i) ?? [])[1]?.trim() ?? '';
    const boardTitle = (boardHtml.match(/<title>([^<]*)<\/title>/i) ?? [])[1]?.trim() ?? '';
    const homeDesc = metaContent(homeHtml, 'name', 'description')[0] ?? '';
    const boardDesc = metaContent(boardHtml, 'name', 'description')[0] ?? '';
    const homeH1 = textContent((homeHtml.match(/<h1[^>]*>([\s\S]*?)<\/h1>/i) ?? [])[1] ?? '');
    const boardH1 = textContent((boardHtml.match(/<h1[^>]*>([\s\S]*?)<\/h1>/i) ?? [])[1] ?? '');
    const homeCanonical = tags(homeHtml, 'link')
      .filter((tag) => attr(tag, 'rel') === 'canonical')
      .map((tag) => attr(tag, 'href'));
    const boardCanonical = tags(boardHtml, 'link')
      .filter((tag) => attr(tag, 'rel') === 'canonical')
      .map((tag) => attr(tag, 'href'));
    if (!homeTitle || homeTitle === boardTitle) {
      fail(`/ and /basketball-scoreboard should have distinct titles: ${homeTitle} / ${boardTitle}`);
    }
    if (!homeH1 || homeH1 === boardH1) {
      fail(`/ and /basketball-scoreboard should have distinct H1s: ${homeH1} / ${boardH1}`);
    }
    if (!homeDesc || homeDesc === boardDesc) {
      fail(`/ and /basketball-scoreboard should have distinct meta descriptions`);
    }
    if (homeCanonical.length !== 1 || homeCanonical[0] !== site) {
      fail(`/ canonical should stay ${site}, got ${homeCanonical.join(', ') || 'none'}`);
    }
    if (boardCanonical.length !== 1 || boardCanonical[0] !== `${site}/basketball-scoreboard`) {
      fail(`/basketball-scoreboard canonical should stay ${site}/basketball-scoreboard, got ${boardCanonical.join(', ') || 'none'}`);
    }
    const homeMain = (homeHtml.match(/<main\b[^>]*>([\s\S]*?)<\/main>/i) ?? [])[1] ?? homeHtml;
    const homeBoardLinks = [...homeMain.matchAll(/<a\b[^>]*href="\/basketball-scoreboard"[^>]*>([\s\S]*?)<\/a>/gi)];
    if (homeBoardLinks.length < 1 || homeBoardLinks.length > 2) {
      fail(`/ should keep 1–2 contextual links to /basketball-scoreboard, found ${homeBoardLinks.length}`);
    }
  }
}

const redirectFile = read(join(dist, '_redirects'));
if (redirectFile && !/^\/sitemap\.xml\s+\/sitemap-index\.xml\s+301$/m.test(redirectFile)) {
  fail('dist/_redirects does not 301 /sitemap.xml to /sitemap-index.xml');
}
if (!existsSync(join(dist, '404.html'))) fail('dist/404.html is missing');

if (failures.length) {
  console.error(`SEO check failed (${failures.length}):`);
  for (const message of failures) console.error(`  ✗ ${message}`);
  process.exit(1);
}
console.log('SEO check OK: titles, descriptions, canonicals, JSON-LD, llms.txt, robots.txt, sitemap, og.png.');
