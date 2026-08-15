// The server mints, stores, and resolves opaque player capability tokens. The
// browser must never encode ids into a link: a base64 payload merely *looks*
// opaque while leaking identifiers and allowing a hand-edited link to target a
// different player.

/** The full shareable URL for a server-minted opaque RSVP token. */
export function buildInviteLink(origin: string, token: string): string {
  return `${origin.replace(/\/+$/, '')}/game-invites/rsvp/${encodeURIComponent(token)}`;
}

/** Telegram's existing GameBoardLiveBot start-handler contract. Keep this
 * dependency-direction-safe mirror locked by test: Sneat-Bots owns parsing
 * `f_game_<id>` and binds the resulting chat handle to FollowGame. */
export function buildTelegramFollowLink(gameId: string): string {
  if (!gameId.trim()) return '';
  return `https://t.me/GameBoardLiveBot?start=f_game_${encodeURIComponent(gameId)}`;
}
