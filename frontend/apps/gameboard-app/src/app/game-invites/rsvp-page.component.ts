import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { map } from 'rxjs';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonCardHeader } from '@ionic/angular/ion-card-header';
import { IonCardTitle } from '@ionic/angular/ion-card-title';
import { IonChip } from '@ionic/angular/ion-chip';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTextarea } from '@ionic/angular/ion-textarea';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { ToastController } from '@ionic/angular/toast-controller';
import { SneatAuthStateService } from '@sneat/auth-core';
import {
  GameInviteDoc,
  inviteTeaser,
  RsvpStatus,
} from './game-invite-contract';
import { getMyInviteeName, setMyInviteeName } from './game-invite-store';
import { GameInviteService } from './game-invite.service';
import { clearRsvpDraft, loadRsvpDraft, saveRsvpDraft } from './rsvp-draft';
import { buildTelegramFollowLink } from './invite-token';

const STATUSES: readonly { id: RsvpStatus; label: string }[] = [
  { id: 'going', label: "I'm in" },
  { id: 'maybe', label: 'Maybe' },
  { id: 'out', label: "Can't make it" },
];

/**
 * The invitee experience — `game-invites/rsvp/:token` — reachable from the
 * shareable link a coach copies off the roster console. This is the parent-
 * proxy RSVP surface: the recipient can open and fill it cold, then signs in
 * only when submitting. The token selects one roster kid; the account records
 * the parent actor and the locally persisted draft survives that sign-in hop.
 * ACTOR (parent, `respondedBy`) and the CONTACT (kid, `playerId`) are kept
 * distinct throughout — see parent-proxy.ts.
 *
 * NOT route-guarded: a first-time parent can open and fill the link with zero
 * friction. The submit itself is account-gated.
 */
@Component({
  selector: 'gameboard-rsvp-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonContent,
    IonCard,
    IonCardHeader,
    IonCardTitle,
    IonCardContent,
    IonItem,
    IonInput,
    IonTextarea,
    IonChip,
    IonNote,
    IonButton,
    IonSpinner,
  ],
  template: `
    <ion-header>
      <ion-toolbar>
        <ion-title>Game invite</ion-title>
      </ion-toolbar>
    </ion-header>

    <ion-content class="ion-padding">
      @if (loading()) {
        <ion-spinner name="dots" data-testid="loading" />
      } @else if (!doc()) {
        <ion-note data-testid="invalid-invite">{{
          tokenInvalid()
            ? 'This invite link looks broken.'
            : 'This game could not be found — it may have been removed.'
        }}</ion-note>
      } @else {
        <ion-card>
          <ion-card-header>
            <ion-card-title>{{ teaser() }}</ion-card-title>
          </ion-card-header>
          <ion-card-content>
            @if (fillLabel()) {
              <p class="fill-label">{{ fillLabel() }}</p>
            }

            @if (!confirmed()) {
              <ion-item lines="none">
                <ion-note
                  >RSVPing for
                  <strong>{{ selectedPlayerName() }}</strong></ion-note
                >
              </ion-item>

              <!-- Step 2 — parent identity. -->
              <ion-item>
                <ion-input
                  label="Your name (parent/guardian)"
                  labelPlacement="stacked"
                  placeholder="e.g. Maria (Lily's mom)"
                  [ngModel]="guardianName()"
                  (ngModelChange)="guardianName.set($event)"
                />
              </ion-item>

              <!-- Step 3 — attendance. ion-chip has no built-in 'button' prop
                   (unlike ion-item), so it renders as a plain non-focusable
                   element for (click) alone — the same keyboard-inaccessible
                   gap flows.md/lists.md flag for 'tappable'. Made operable
                   here with tabindex/role/keydown, since this picker is the
                   core action on the highest-conversion page in the flow. -->
              <div class="statuses" role="radiogroup" aria-label="Attendance">
                @for (s of statuses; track s.id) {
                  <ion-chip
                    [color]="status() === s.id ? 'primary' : 'medium'"
                    [outline]="status() !== s.id"
                    tabindex="0"
                    role="radio"
                    [attr.aria-checked]="status() === s.id"
                    (click)="status.set(s.id)"
                    (keydown.enter)="status.set(s.id)"
                    (keydown.space)="$event.preventDefault(); status.set(s.id)"
                    >{{ s.label }}</ion-chip
                  >
                }
              </div>

              <ion-item>
                <ion-textarea
                  label="Note (optional)"
                  labelPlacement="stacked"
                  placeholder="e.g. running 10 min late"
                  [ngModel]="note()"
                  (ngModelChange)="note.set($event)"
                  autoGrow="true"
                />
              </ion-item>

              @if (showError()) {
                <ion-note color="danger" class="field-error">{{
                  errorMessage()
                }}</ion-note>
              }

              <ion-button
                expand="block"
                class="ion-margin-top"
                [disabled]="submitting()"
                (click)="submit()"
                data-testid="submit-rsvp"
              >
                @if (submitting()) {
                  <ion-spinner name="dots" />
                } @else {
                  Send RSVP
                }
              </ion-button>
            } @else {
              <!-- Confirmation. -->
              <ion-note
                color="success"
                class="confirmation"
                data-testid="confirmation"
              >
                You're in for <strong>{{ selectedPlayerName() }}</strong> —
                {{ statusLabel() }}. {{ fillLabel() }}
              </ion-note>
              @if (followGameId()) {
                <ion-button
                  expand="block"
                  fill="outline"
                  class="ion-margin-top"
                  [href]="telegramFollowLink()"
                  target="_blank"
                  rel="noopener noreferrer"
                  data-testid="telegram-follow"
                  >Follow this game in Telegram</ion-button
                >
                <ion-note class="confirmation"
                  >Get live and final updates from GameBoardLiveBot.</ion-note
                >
              }
            }
          </ion-card-content>
        </ion-card>
      }
    </ion-content>
  `,
  styles: `
    .fill-label {
      font-weight: 600;
      margin: 0 0 0.75rem;
    }
    .statuses {
      display: flex;
      flex-wrap: wrap;
      gap: 0.25rem;
      margin: 0.75rem 1rem;
    }
    .field-error {
      display: block;
      margin: 0.5rem 1rem 0;
      font-size: 0.8rem;
    }
    .confirmation {
      display: block;
      margin-bottom: 1rem;
    }
  `,
})
export class RsvpPageComponent {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly authStateService = inject(SneatAuthStateService);
  private readonly toasts = inject(ToastController);
  private readonly gameInviteService = inject(GameInviteService);

  protected readonly statuses = STATUSES;

  private readonly isSignedIn = toSignal(
    this.authStateService.authStatus.pipe(map((s) => s === 'authenticated')),
    { initialValue: false },
  );

  private readonly token = toSignal(
    this.route.paramMap.pipe(map((p) => p.get('token') ?? '')),
    { initialValue: this.route.snapshot.paramMap.get('token') ?? '' },
  );

  // Quick client-side sanity check (does this even parse?) — instant, no
  // network round-trip, mirrors the pre-swap behaviour. The actual game data
  // always comes from the backend's by-token resolution below (the token's
  // playerId is only ever a hint the server also honours).
  protected readonly tokenInvalid = computed(() => !this.token());

  protected readonly doc = signal<GameInviteDoc | null>(null);
  protected readonly loading = signal(true);

  protected readonly fillLabel = computed(() => {
    const doc = this.doc();
    const summary = doc?.rsvpSummary;
    if (!summary) return '';
    const needed = doc?.playersNeeded ?? 0;
    if (needed <= 0) return `${summary.going} going`;
    const remaining = Math.max(0, needed - summary.going);
    return summary.going >= needed
      ? `${summary.going} of ${needed} going — full`
      : `${summary.going} of ${needed} going, need ${remaining} more`;
  });

  protected readonly teaser = computed(() => {
    const doc = this.doc();
    return doc ? inviteTeaser(doc) : '';
  });

  protected readonly selectedPlayerId = signal<string | null>(null);
  protected readonly guardianName = signal(getMyInviteeName());
  protected readonly status = signal<RsvpStatus>('going');
  protected readonly note = signal('');
  protected readonly submitting = signal(false);
  protected readonly showError = signal(false);
  protected readonly errorMessage = signal('');
  protected readonly confirmed = signal(false);
  protected readonly followGameId = signal('');
  private readonly resumeAfterSignIn = signal(false);

  constructor() {
    const saved = loadRsvpDraft(this.token());
    if (saved) {
      this.selectedPlayerId.set(saved.playerId);
      this.guardianName.set(saved.guardianName);
      this.status.set(saved.status);
      this.note.set(saved.note);
      this.resumeAfterSignIn.set(true);
    }
    // Resolve the token against the real backend (GET .../game-invites/
    // by-token/{token}, public) — replaces the old synchronous localStorage
    // read. A malformed token (tokenInvalid) skips the network call entirely.
    effect(() => {
      const token = this.token();
      if (!token || this.tokenInvalid()) {
        this.doc.set(null);
        this.loading.set(false);
        return;
      }
      this.loading.set(true);
      this.gameInviteService.getGameInviteByToken(token).then(
        (res) => {
          this.doc.set(res.game);
          this.followGameId.set(res.followGameId ?? '');
          this.loading.set(false);
          // Pre-select the targeted player from the link, if any
          // (role-invites' targeted-invite pattern) — but only if the parent
          // hasn't already picked someone else via pickDifferentKid().
          if (res.targetPlayerId && this.selectedPlayerId() === null) {
            this.selectedPlayerId.set(res.targetPlayerId);
          }
        },
        () => {
          this.doc.set(null);
          this.loading.set(false);
        },
      );
    });

    // Exactly one automatic resume after the login return. Keep the
    // `returnTo` query param and hash in sync with the auth-core 0.27 contract
    // so a fresh sign-in can resume this specific RSVP page even when the login
    // page reads either path. Clear the flag before calling submit() so a
    // retry/re-render cannot duplicate the RSVP.
    effect(() => {
      if (
        this.doc() &&
        this.isSignedIn() &&
        this.resumeAfterSignIn() &&
        !this.confirmed() &&
        !this.submitting()
      ) {
        this.resumeAfterSignIn.set(false);
        void this.submit();
      }
    });
  }

  protected selectedPlayerName(): string {
    const doc = this.doc();
    const id = this.selectedPlayerId();
    return doc?.roster.find((p) => p.playerId === id)?.name ?? '';
  }

  protected statusLabel(): string {
    return this.statuses.find((s) => s.id === this.status())?.label ?? '';
  }

  protected telegramFollowLink(): string {
    return buildTelegramFollowLink(this.followGameId());
  }

  protected async submit(): Promise<void> {
    if (this.submitting()) return;
    const doc = this.doc();
    if (!doc) return;

    if (!this.isSignedIn()) {
      const playerId = this.selectedPlayerId();
      if (!playerId) {
        this.showError.set(true);
        this.errorMessage.set('This invite does not identify a player.');
        return;
      }
      saveRsvpDraft(this.token(), {
        playerId,
        guardianName: this.guardianName(),
        status: this.status(),
        note: this.note(),
      });
      this.resumeAfterSignIn.set(true);
      const returnTo = `/game-invites/rsvp/${this.token()}`;
      void this.router.navigate(['/login'], {
        fragment: returnTo,
        queryParams: {
          reason: 'Sign in to send this RSVP.',
          returnTo,
        },
      });
      return;
    }

    this.submitting.set(true);
    this.showError.set(false);
    try {
      const playerId = this.selectedPlayerId();
      if (!playerId) {
        this.showError.set(true);
        this.errorMessage.set('Pick which kid this RSVP is for.');
        return;
      }

      setMyInviteeName(this.guardianName());
      const result = await this.gameInviteService.submitRsvpByToken(
        this.token(),
        {
          playerId,
          status: this.status(),
          respondedBy: this.guardianName() || getMyInviteeName(),
          note: this.note(),
        },
      );
      this.doc.set(result);
      this.selectedPlayerId.set(playerId);
      this.confirmed.set(true);
      clearRsvpDraft(this.token());
    } catch {
      // Unexpected failure (not the handled "pick a kid" validation above) —
      // never fail silently on the highest-conversion page in the flow
      // (states.md "surface failures"). The inline message covers expected
      // validation; the toast catches everything else (network/backend
      // errors, e.g. a 400 if the roster changed underneath the parent).
      this.showError.set(true);
      this.errorMessage.set('Could not save your RSVP. Please try again.');
      const toast = await this.toasts.create({
        message: 'Something went wrong saving your RSVP. Please try again.',
        duration: 4000,
        color: 'danger',
      });
      await toast.present();
    } finally {
      this.submitting.set(false);
    }
  }
}
