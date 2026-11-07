/** Marketing copy used in <title>, meta description, and home JSON-LD. */

export const SITE = 'https://gameboard.live';

export const HOME_TITLE = 'GameBoard.live — Live scoreboards for every game';

export const HOME_DESCRIPTION =
  'Run a live sports scoreboard from your phone, show it on a gym screen, and share the score with spectators at clubs, schools and community games.';

export const OG_IMAGE = '/og.png';

export const OG_IMAGE_ALT =
  'GameBoard.live scoreboard with a live clock and two team scores';

export const PAGE_META = {
  features: {
    title: 'Features — GameBoard.live',
    description:
      'Live score, game clock, team names and colours, a big-screen display, and a spectator link for basketball clubs, schools and community games.',
  },
  about: {
    title: 'About — GameBoard.live',
    description:
      'GameBoard.live is a phone-controlled scoreboard for clubs, schools and community games. Keep score courtside and share it on any screen.',
  },
  pricing: {
    title: 'Pricing — GameBoard.live',
    description:
      'GameBoard.live pricing for clubs, schools and tournaments. The Free tier is listed at $0, and Club and Tournament prices are marked TBC.',
  },
  contact: {
    title: 'Contact — GameBoard.live',
    description:
      'Contact GameBoard.live about phone-controlled scoreboards for basketball clubs, schools and community games, or email hello@gameboard.live.',
  },
  notFound: {
    title: 'Page not found — GameBoard.live',
    description:
      'This address is not a GameBoard.live page. Visit the home page for phone-controlled scoreboards for clubs, schools and community games.',
  },
} as const;

const featureList = [
  'Live scoreboard controlled from a phone',
  'Big-screen display for a TV or projector',
  'Game clock, period, team fouls and timeouts',
  'Team names and colours',
  'Shareable spectator link',
  'Public post-game recap',
  'Organizer console (sign-in required)',
  'Basketball game invites and parent RSVP',
  'Chess board (pass-and-play, computer, over-the-board clock)',
];

export const homeJsonLd = {
  '@context': 'https://schema.org',
  '@graph': [
    {
      '@type': 'Organization',
      '@id': `${SITE}/#organization`,
      name: 'GameBoard.live',
      url: `${SITE}/`,
      logo: `${SITE}/favicon.svg`,
      email: 'hello@gameboard.live',
    },
    {
      '@type': 'WebSite',
      '@id': `${SITE}/#website`,
      name: 'GameBoard.live',
      url: `${SITE}/`,
      description: HOME_DESCRIPTION,
      publisher: { '@id': `${SITE}/#organization` },
    },
    {
      '@type': 'SoftwareApplication',
      '@id': `${SITE}/#app`,
      name: 'GameBoard.live',
      applicationCategory: 'SportsApplication',
      operatingSystem: 'Web',
      url: `${SITE}/`,
      image: `${SITE}/og.png`,
      description:
        'Phone-controlled sports scoreboards for basketball clubs, schools and community games. Run the score from a phone, show it on a big screen, and share a live link.',
      featureList,
      publisher: { '@id': `${SITE}/#organization` },
    },
  ],
};
