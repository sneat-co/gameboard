import { describe, expect, it } from 'vitest';
import { buildInviteLink, buildTelegramFollowLink } from './invite-token';

describe('invite links', () => {
  it('uses the server-minted opaque token verbatim', () => {
    const link = buildInviteLink('https://gameboard.live/', 'opaque-token_123');
    expect(link).toBe(
      'https://gameboard.live/game-invites/rsvp/opaque-token_123',
    );
    expect(link).not.toContain('gameId');
  });

  it("uses Sneat-Bots' locked follow-start payload for the linked live game", () => {
    expect(buildTelegramFollowLink('live-123')).toBe(
      'https://t.me/GameBoardLiveBot?start=f_game_live-123',
    );
  });

  it('does not mint a broken Telegram target without a linked scoring id', () => {
    expect(buildTelegramFollowLink('')).toBe('');
    expect(buildTelegramFollowLink('   ')).toBe('');
  });
});
