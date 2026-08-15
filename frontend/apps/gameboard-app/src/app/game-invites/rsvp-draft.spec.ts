import { afterEach, describe, expect, it } from 'vitest';
import { clearRsvpDraft, loadRsvpDraft, saveRsvpDraft } from './rsvp-draft';

describe('RSVP draft', () => {
  const token = 'opaque-parent-token';

  afterEach(() => clearRsvpDraft(token));

  it('round-trips only the targeted token draft and clears it after one resumed submit', () => {
    saveRsvpDraft(token, {
      playerId: 'ann-player',
      guardianName: "Ann's mom",
      status: 'maybe',
      note: 'Coming from school',
    });

    expect(loadRsvpDraft(token)).toEqual({
      playerId: 'ann-player',
      guardianName: "Ann's mom",
      status: 'maybe',
      note: 'Coming from school',
    });
    expect(loadRsvpDraft('other-token')).toBeNull();

    clearRsvpDraft(token);
    expect(loadRsvpDraft(token)).toBeNull();
  });
});
