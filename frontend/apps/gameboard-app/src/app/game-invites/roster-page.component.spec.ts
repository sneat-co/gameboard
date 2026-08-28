import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap } from '@angular/router';
import { ToastController } from '@ionic/angular/toast-controller';
import { of } from 'rxjs';
import { vi } from 'vitest';
import { GameInviteDoc } from './game-invite-contract';
import { GameInviteService } from './game-invite.service';
import { RosterPageComponent } from './roster-page.component';

const LEGACY_DOC: GameInviteDoc = {
  gameId: 'legacy-game',
  sport: 'basketball',
  teamName: 'Legacy U14',
  scheduledMs: 1_000_000,
  playersNeeded: 10,
  recurring: { enabled: false },
  organizerName: 'Coach',
  roster: [{ playerId: 'legacy-player', name: 'Ann' }],
  responses: {},
  createdAt: 1,
  updatedAt: 1,
};

function configure(options?: { ensure?: ReturnType<typeof vi.fn> }) {
  const getGameInvite = vi.fn().mockResolvedValue(LEGACY_DOC);
  const ensureRosterPlayerInviteToken =
    options?.ensure ??
    vi.fn().mockResolvedValue({ inviteToken: 'opaque-server-token' });
  const present = vi.fn().mockResolvedValue(undefined);
  const createToast = vi.fn().mockResolvedValue({ present });
  TestBed.configureTestingModule({
    imports: [RosterPageComponent],
    providers: [
      {
        provide: ActivatedRoute,
        useValue: {
          paramMap: of(convertToParamMap({ gameId: 'legacy-game' })),
          snapshot: {
            paramMap: convertToParamMap({ gameId: 'legacy-game' }),
          },
        },
      },
      {
        provide: GameInviteService,
        useValue: {
          getGameInvite,
          ensureRosterPlayerInviteToken,
          addRosterPlayer: vi.fn(),
        },
      },
      { provide: ToastController, useValue: { create: createToast } },
    ],
  });
  return {
    getGameInvite,
    ensureRosterPlayerInviteToken,
    createToast,
    present,
  };
}

async function render(): Promise<{
  fixture: ComponentFixture<RosterPageComponent>;
  host: HTMLElement;
}> {
  const fixture = TestBed.createComponent(RosterPageComponent);
  fixture.detectChanges();
  await vi.waitFor(() => {
    expect(
      fixture.nativeElement.querySelector(
        '[data-testid="copy-invite-legacy-player"]',
      ),
    ).toBeTruthy();
  });
  fixture.detectChanges();
  return { fixture, host: fixture.nativeElement as HTMLElement };
}

describe('RosterPageComponent legacy invite sharing', () => {
  it('mints on first Copy invite, copies the opaque URL, then reuses it', async () => {
    const stubs = configure();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });
    const { fixture, host } = await render();
    const copyButton = host.querySelector<HTMLElement>(
      '[data-testid="copy-invite-legacy-player"]',
    );
    expect(copyButton).toBeTruthy();

    copyButton?.click();
    await vi.waitFor(() => expect(writeText).toHaveBeenCalledTimes(1));
    const copied = writeText.mock.calls[0][0] as string;
    expect(copied).toMatch(/\/game-invites\/rsvp\/opaque-server-token$/);
    expect(copied).not.toContain('legacy-game');
    expect(copied).not.toContain('legacy-player');
    expect(stubs.ensureRosterPlayerInviteToken).toHaveBeenCalledOnce();
    expect(stubs.ensureRosterPlayerInviteToken).toHaveBeenCalledWith(
      'legacy-game',
      'legacy-player',
    );
    expect(stubs.createToast).toHaveBeenCalledWith(
      expect.objectContaining({ color: 'success' }),
    );

    // The component updates its organizer roster projection with the returned
    // token, so a second click neither re-mints nor reconstructs a legacy URL.
    fixture.detectChanges();
    copyButton?.click();
    await vi.waitFor(() => expect(writeText).toHaveBeenCalledTimes(2));
    expect(stubs.ensureRosterPlayerInviteToken).toHaveBeenCalledOnce();
    expect(writeText.mock.calls[1][0]).toBe(copied);
  });

  it('shows a visible error instead of silently doing nothing when minting fails', async () => {
    const ensure = vi.fn().mockRejectedValue(new Error('offline'));
    const stubs = configure({ ensure });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });
    const { host } = await render();

    host
      .querySelector<HTMLElement>('[data-testid="copy-invite-legacy-player"]')
      ?.click();

    await vi.waitFor(() =>
      expect(stubs.createToast).toHaveBeenCalledWith(
        expect.objectContaining({
          color: 'danger',
          message: expect.stringContaining('Could not prepare'),
        }),
      ),
    );
    expect(writeText).not.toHaveBeenCalled();
    expect(stubs.present).toHaveBeenCalled();
  });
});
