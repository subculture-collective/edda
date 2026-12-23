import type { ReactNode } from 'react';
import type { AskedCheck, StagedFight } from '../../api/types';

interface StoryCardProps {
  readonly name: string;
  readonly title: string;
  readonly detail: string;
  readonly hint?: string;
  readonly button: string;
  readonly disabled: boolean;
  readonly onAct: () => void;
}

// What the story waits for the player to do on the sheet.
function StoryCard({ name, title, detail, hint, button, disabled, onAct }: StoryCardProps): ReactNode {
  return (
    <section aria-label={name} className="flex flex-none flex-wrap items-center justify-between gap-x-3 gap-y-2 border-2 border-gold/30 bg-charcoal px-4 py-2 text-sm">
      <div role="status" className="min-w-0 flex-1 basis-40">
        <p className="font-semibold text-gold">{title}</p>
        <p className="wrap-break-word text-champagne/80">{detail}</p>
        {hint ? <p className="hidden text-xs text-pewter sm:block">{hint}</p> : null}
      </div>
      <button type="button" className="hud-btn hud-btn-primary min-h-11 shrink-0" disabled={disabled} onClick={onAct}>
        {button}
      </button>
    </section>
  );
}

interface AskedCheckCardProps {
  readonly asked: AskedCheck;
  readonly disabled: boolean;
  readonly onRoll: () => void;
  readonly onContinue: () => void;
}

// The check the storyteller waits for. The player rolls it on the sheet, then
// sends the story turn that takes the outcome up.
export function AskedCheckCard({ asked, disabled, onRoll, onContinue }: AskedCheckCardProps) {
  const waiting = asked.status === 'waiting';
  const outcome = asked.total === undefined ? asked.status : `${asked.status}, total ${asked.total}`;
  return (
    <StoryCard
      name="Check for the story"
      title={waiting ? asked.label : `${asked.label}: ${outcome}`}
      detail={asked.reason}
      hint={waiting ? 'Or write something else, and the story goes on without this roll.' : undefined}
      button={waiting ? 'Roll for it' : 'Continue'}
      disabled={disabled}
      onAct={waiting ? onRoll : onContinue}
    />
  );
}

interface StagedFightCardProps {
  readonly fight: StagedFight;
  readonly disabled: boolean;
  readonly onFight: () => void;
}

// The fight the storyteller put in front of the character. The player starts it
// on the sheet, or writes the story on without it.
export function StagedFightCard({ fight, disabled, onFight }: StagedFightCardProps) {
  return (
    <StoryCard
      name="A fight is at hand"
      title={`A fight is at hand: ${fight.foes.map(foe => foe.name).join(', ')}`}
      detail={`${fight.distance_feet} feet away, in ${fight.light} light.`}
      hint="Or write something else: talk, run or hide."
      button="Roll Initiative"
      disabled={disabled}
      onAct={onFight}
    />
  );
}
