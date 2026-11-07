import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { Router } from '@angular/router';
import { map } from 'rxjs';
import { FormsModule } from '@angular/forms';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonCardHeader } from '@ionic/angular/ion-card-header';
import { IonCardTitle } from '@ionic/angular/ion-card-title';
import { IonChip } from '@ionic/angular/ion-chip';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { ToastController } from '@ionic/angular/toast-controller';
import { CREATOR_ROLES, CreatorRole, Side } from './game-contract';

// Sports a game can be created for — the very first choice on the new-game
// on-ramp. Kept client-side: the wire contract has no sport field yet, so the
// pick is persisted with the local draft only (see new-game-draft.ts).
interface SportOption {
  id: string;
  label: string;
  emoji: string;
}

const SPORTS: readonly SportOption[] = [
  { id: 'basketball', label: 'Basketball', emoji: '🏀' },
  { id: 'gaelic-football', label: 'Gaelic Football', emoji: '☘️' },
  { id: 'hurling-camogie', label: 'Hurling/Camogie', emoji: '🏑' },
  { id: 'soccer', label: 'Football/Soccer', emoji: '⚽' },
  { id: 'american-football', label: 'American Football', emoji: '🏈' },
  { id: 'rugby', label: 'Rugby', emoji: '🏉' },
];
import {
  clearNewGameDraft,
  loadNewGameDraft,
  saveNewGameDraft,
} from './new-game-draft';
import { GameService } from '../game.service';
import { SneatAuthStateService } from '@sneat/auth-core';

// New game screen — the on-ramp to a GameBoard.live game.
// Implements the approved `sports/gameboard-live/new-game` Feature / prototype:
// two team names + colours and a date/time are all that's required; venue,
// competition and the creator's self-declared role are optional.
//
// Fully signal-driven + OnPush so it works under zoneless change detection
// (no reliance on zone.js): every field is a signal, two-way binding is
// expressed as `[ngModel]="field()" (ngModelChange)="field.set($event)"`.
@Component({
  selector: 'gameboard-new-game-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonButtons,
    IonMenuButton,
    IonContent,
    IonCard,
    IonCardHeader,
    IonCardTitle,
    IonCardContent,
    IonItem,
    IonInput,
    IonChip,
    IonNote,
    IonButton,
    IonSelect,
    IonSelectOption,
    IonSpinner,
  ],
  template: `
    <ion-header>
      <ion-toolbar>
        <ion-buttons slot="start">
          <ion-menu-button />
        </ion-buttons>
        <ion-title>New game</ion-title>
      </ion-toolbar>
    </ion-header>

    <ion-content class="ion-padding">
      <ion-card>
        <ion-card-header>
          @if (selectedSport(); as s) {
            <ion-card-title>{{ s.emoji }} New {{ s.label }} game</ion-card-title>
            <ion-note
              >Two team names and your role is all you need — everything else is
              optional.</ion-note
            >
          } @else {
            <ion-card-title>🎮 New game</ion-card-title>
            <ion-note>Which sport are you playing?</ion-note>
          }
        </ion-card-header>
        <ion-card-content>
          <!-- Step 1 — pick a sport. The rest of the form stays hidden until a
               sport is chosen, so this is always the first decision. -->
          @if (!selectedSport()) {
            <div class="sports">
              @for (s of sports; track s.id) {
                <ion-button
                  fill="outline"
                  class="sport"
                  (click)="sport.set(s.id)"
                >
                  <span class="emoji">{{ s.emoji }}</span>
                  <span class="name">{{ s.label }}</span>
                </ion-button>
              }
            </div>
          } @else {
          <!-- Step 2 — the existing game form, shown once a sport is picked.
               Switching sport is now a dropdown (the big-button picker only
               shows for the very first, not-yet-chosen state). -->
          <ion-item class="chosen-sport">
            <ion-select
              label="Sport"
              labelPlacement="stacked"
              interface="popover"
              [ngModel]="sport()"
              (ngModelChange)="sport.set($event)"
            >
              @for (s of sports; track s.id) {
                <ion-select-option [value]="s.id"
                  >{{ s.emoji }} {{ s.label }}</ion-select-option
                >
              }
            </ion-select>
          </ion-item>

          <!-- Sign-in affordance — non-blocking. Anonymous users can ignore it
               and keep filling the form; signing in lets them use a registered
               sneat.team team and returns them right back here
               (anon-first-new-game#ac:signin-affordance-visible). -->
          @if (!isSignedIn()) {
            <ion-item lines="none" class="signin-hint">
              <ion-note
                >Have a
                <a
                  href="https://sneat.team/"
                  target="_blank"
                  rel="noopener noreferrer"
                  >sneat.team</a
                >
                account?</ion-note
              >
              <ion-button
                slot="end"
                fill="outline"
                size="small"
                (click)="signIn()"
                >Sign in</ion-button
              >
            </ion-item>
          }

          <!-- Home -->
          <ion-item>
            <input
              type="color"
              aria-label="Home team colour"
              [ngModel]="homeColour()"
              (ngModelChange)="homeColour.set($event)"
              slot="start"
              class="colour"
            />
            <ion-input
              label="Home team"
              labelPlacement="stacked"
              placeholder="e.g. Limerick Celtics"
              [ngModel]="homeName()"
              (ngModelChange)="homeName.set($event)"
            />
          </ion-item>
          @if (showErrors() && homeNameInvalid()) {
            <ion-note color="danger" class="field-error"
              >Home team name is required.</ion-note
            >
          }

          <!-- Away -->
          <ion-item>
            <input
              type="color"
              aria-label="Away team colour"
              [ngModel]="awayColour()"
              (ngModelChange)="awayColour.set($event)"
              slot="start"
              class="colour"
            />
            <ion-input
              label="Away team"
              labelPlacement="stacked"
              placeholder="e.g. Ennis Tigers"
              [ngModel]="awayName()"
              (ngModelChange)="awayName.set($event)"
            />
          </ion-item>
          @if (showErrors() && awayNameInvalid()) {
            <ion-note color="danger" class="field-error"
              >Away team name is required.</ion-note
            >
          }

          <!-- Schedule -->
          <ion-item>
            <ion-input
              label="Date"
              labelPlacement="stacked"
              type="date"
              [ngModel]="date()"
              (ngModelChange)="date.set($event)"
            />
            <ion-input
              label="Time"
              labelPlacement="stacked"
              type="time"
              [ngModel]="time()"
              (ngModelChange)="time.set($event)"
            />
          </ion-item>

          <!-- Optional -->
          <ion-item>
            <ion-input
              label="Venue"
              labelPlacement="stacked"
              placeholder="gym or address (optional)"
              [ngModel]="venue()"
              (ngModelChange)="venue.set($event)"
            />
          </ion-item>
          <ion-item>
            <ion-input
              label="Competition"
              labelPlacement="stacked"
              placeholder="e.g. U14 Girls · Round 5 (optional)"
              [ngModel]="competition()"
              (ngModelChange)="competition.set($event)"
            />
          </ion-item>

          <!-- Role -->
          <div class="role">
            <ion-note [color]="showErrors() && roleInvalid() ? 'danger' : undefined"
              >Your role(s) <em>(self-declared — pick one or more)</em></ion-note
            >
            <div class="chips">
              @for (r of roles; track r) {
                <ion-chip
                  [color]="selectedRoles().includes(r) ? 'primary' : 'medium'"
                  [outline]="!selectedRoles().includes(r)"
                  (click)="toggleRole(r)"
                  >{{ label(r) }}</ion-chip
                >
              }
            </div>
            @if (showErrors() && roleInvalid()) {
              <ion-note color="danger" class="field-error"
                >Please select at least one role.</ion-note
              >
            }
          </div>

          <ion-button
            expand="block"
            class="ion-margin-top"
            (click)="create()"
          >
            @if (submitting()) {
              <ion-spinner name="dots" />
            } @else {
              Create game ›
            }
          </ion-button>
          }
        </ion-card-content>
      </ion-card>
    </ion-content>
  `,
  styles: `
    .field-error {
      display: block;
      margin: 0.25rem 1rem 0;
      font-size: 0.8rem;
    }
    .sports {
      display: grid;
      grid-template-columns: repeat(2, 1fr);
      gap: 0.5rem;
    }
    .sport {
      height: 5rem;
      --padding-top: 0.75rem;
      --padding-bottom: 0.75rem;
    }
    .sport::part(native) {
      display: flex;
      flex-direction: column;
      gap: 0.35rem;
    }
    .sport .emoji {
      font-size: 1.75rem;
      line-height: 1;
    }
    .sport .name {
      font-size: 0.8rem;
      text-transform: none;
    }
    .colour {
      width: 2rem;
      height: 2rem;
      border: none;
      background: none;
      padding: 0;
    }
    .role {
      margin-top: 1rem;
    }
    .chips {
      display: flex;
      flex-wrap: wrap;
      gap: 0.25rem;
      margin-top: 0.5rem;
    }
  `,
})
export class NewGamePageComponent {
  private readonly gameService = inject(GameService);
  private readonly toasts = inject(ToastController);
  private readonly router = inject(Router);
  private readonly authStateService = inject(SneatAuthStateService);

  protected readonly roles = CREATOR_ROLES;
  protected readonly sports = SPORTS;

  // Whether a user is currently signed in — drives the in-page sign-in
  // affordance and (in Task 4) the explicit authenticated create.
  protected readonly isSignedIn = toSignal(
    this.authStateService.authStatus.pipe(map((s) => s === 'authenticated')),
    { initialValue: false },
  );

  // Two team names + colours, schedule, optional metadata, self-declared role —
  // all signals for zoneless-safe change detection.
  protected readonly sport = signal('');
  protected readonly homeName = signal('');
  protected readonly homeColour = signal('#1f9d55');
  protected readonly awayName = signal('');
  protected readonly awayColour = signal('#2563eb');
  protected readonly date = signal('');
  protected readonly time = signal('');
  protected readonly venue = signal('');
  protected readonly competition = signal('');
  // No role pre-selected — the user must pick at least one before a game can be
  // created. Multiple roles are allowed (e.g. coach + score-keeper).
  protected readonly selectedRoles = signal<readonly CreatorRole[]>([]);
  protected readonly submitting = signal(false);

  // Required-field errors only surface after the first create attempt, so a
  // pristine form isn't littered with red text.
  protected readonly showErrors = signal(false);

  // The sport chosen in step 1, resolved to its label/emoji for display.
  protected readonly selectedSport = computed(
    () => this.sports.find((s) => s.id === this.sport()) ?? null,
  );

  // Per-field validity for the required fields, so each can show its own error.
  protected readonly homeNameInvalid = computed(
    () => this.homeName().trim().length === 0,
  );
  protected readonly awayNameInvalid = computed(
    () => this.awayName().trim().length === 0,
  );
  protected readonly roleInvalid = computed(
    () => this.selectedRoles().length === 0,
  );

  protected readonly canCreate = computed(
    () =>
      !this.homeNameInvalid() && !this.awayNameInvalid() && !this.roleInvalid(),
  );

  constructor() {
    // Rehydrate the most-recent draft so an anonymous user who navigated away
    // (e.g. through the full-page redirect sign-in) resumes where they left off
    // (anon-first-new-game#ac:draft-restored-on-load).
    const draft = loadNewGameDraft();
    if (draft) {
      if (draft.sport !== undefined) this.sport.set(draft.sport);
      if (draft.homeName !== undefined) this.homeName.set(draft.homeName);
      if (draft.homeColour) this.homeColour.set(draft.homeColour);
      if (draft.awayName !== undefined) this.awayName.set(draft.awayName);
      if (draft.awayColour) this.awayColour.set(draft.awayColour);
      if (draft.date !== undefined) this.date.set(draft.date);
      if (draft.time !== undefined) this.time.set(draft.time);
      if (draft.venue !== undefined) this.venue.set(draft.venue);
      if (draft.competition !== undefined) this.competition.set(draft.competition);
      if (draft.roles?.length) this.selectedRoles.set(draft.roles);
    }

    // Auto-save every field change as the single most-recent draft — no explicit
    // save action (anon-first-new-game#ac:draft-saved-on-change).
    effect(() =>
      saveNewGameDraft({
        sport: this.sport(),
        homeName: this.homeName(),
        homeColour: this.homeColour(),
        awayName: this.awayName(),
        awayColour: this.awayColour(),
        date: this.date(),
        time: this.time(),
        venue: this.venue(),
        competition: this.competition(),
        roles: this.selectedRoles(),
      }),
    );
  }

  /** Start sign-in and return to this page afterwards. The login page reads the
   * URL hash as the post-login redirect target (see redirectToLoginIfNotSignedIn
   * in @sneat/auth-core), so the fragment is the router-relative return path.
   * The draft is already in localStorage, so the round-trip is loss-free
   * (anon-first-new-game#ac:roundtrip-preserves-draft). */
  protected signIn(): void {
    this.goToLogin('Sign in to use a registered sneat.team team for this game.');
  }

  /** Navigate to /login (returning to /new-game afterwards) showing a reason on
   * the login page: `reason` is the heading, `reasonDetail` an optional
   * sub-heading. */
  private goToLogin(reason: string, reasonDetail?: string): void {
    const returnTo = '/new-game';
    void this.router.navigate(['/login'], {
      fragment: returnTo,
      queryParams: {
        reason,
        ...(reasonDetail ? { reasonDetail } : {}),
        returnTo,
      },
    });
  }

  // Toggle a role in/out of the multi-select set.
  protected toggleRole(r: CreatorRole): void {
    this.selectedRoles.update((rs) =>
      rs.includes(r) ? rs.filter((x) => x !== r) : [...rs, r],
    );
  }

  protected label(r: CreatorRole): string {
    return r
      .split('-')
      .map((w) => w[0].toUpperCase() + w.slice(1))
      .join('-');
  }

  protected async create(): Promise<void> {
    if (this.submitting()) return;
    // The Create button is never disabled: clicking it always validates and,
    // if anything required is missing, reveals the per-field errors and tells
    // the user what to fix rather than silently doing nothing.
    if (!this.canCreate()) {
      this.showErrors.set(true);
      await this.notify(
        'Please fill in the required fields highlighted below.',
        'warning',
      );
      return;
    }
    // Persisting a game requires authentication and an explicit action. An
    // anonymous user who triggers create is routed through sign-in first; the
    // draft stays local (localStorage) and nothing is written to the backend
    // until they return and explicitly create while signed in
    // (anon-first-new-game#ac:anonymous-create-routes-through-signin).
    if (!this.isSignedIn()) {
      this.goToLogin(
        'Sign in with Sneat.co account to create new game',
        'The game will be linked to your account and you would be able to manage it.',
      );
      return;
    }
    this.submitting.set(true);
    const home: Side = { name: this.homeName().trim(), colour: this.homeColour() };
    const away: Side = { name: this.awayName().trim(), colour: this.awayColour() };
    const scheduledMs =
      this.date() && this.time() ? Date.parse(`${this.date()}T${this.time()}`) : 0;
    try {
      const game = await this.gameService.createGame(home, away, scheduledMs);
      // The game is now persisted server-side; drop the local draft.
      clearNewGameDraft();
      await this.notify(`Game created · #${game.gameID}`, 'success');
      // Land the organizer on the game settings page to finish setup
      // (schedule, venue, crew). The settings route is auth-guarded; the
      // creator is signed in at this point.
      await this.router.navigate(['g', game.gameID, 'settings']);
    } catch {
      await this.notify('Could not create the game. Please try again.', 'danger');
    } finally {
      this.submitting.set(false);
    }
  }

  private async notify(
    message: string,
    color: 'success' | 'danger' | 'warning',
  ): Promise<void> {
    const toast = await this.toasts.create({ message, color, duration: 3000 });
    await toast.present();
  }
}
