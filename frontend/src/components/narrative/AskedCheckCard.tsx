import { useId, useState } from 'react';
import type { ReactNode } from 'react';
import type { AskedCheck, PendingCharge, SheetOffer, StagedFight } from '../../api/types';
import { formatCoinValue } from '../../lib/coins';
import { TradeList } from '../character/TradeList';

interface StoryCardProps {
  readonly name: string;
  readonly title: string;
  readonly detail: string;
  readonly notes?: readonly string[];
  readonly hint?: string;
  readonly button: string;
  readonly disabled: boolean;
  readonly expanded?: boolean;
  readonly onAct: () => void;
  readonly children?: ReactNode;
}

// What the story waits for the player to do on the sheet.
function StoryCard({ name, title, detail, notes, hint, button, disabled, expanded, onAct, children }: StoryCardProps): ReactNode {
  const notesID = useId();
  return (
    <section aria-label={name} className="flex flex-none flex-wrap items-center justify-between gap-x-3 gap-y-2 border-2 border-gold/30 bg-charcoal px-4 py-2 text-sm">
      <div role="status" className="min-w-0 flex-1 basis-40">
        <p className="font-semibold text-gold">{title}</p>
        <p className="wrap-break-word text-champagne/80">{detail}</p>
        {hint ? <p className="hidden text-xs text-pewter sm:block">{hint}</p> : null}
      </div>
      <button type="button" className="hud-btn hud-btn-primary min-h-11 shrink-0" disabled={disabled} aria-expanded={expanded} aria-describedby={notes?.length ? notesID : undefined} onClick={onAct}>
        {button}
      </button>
      {notes?.length ? <p id={notesID} className="basis-full wrap-break-word text-xs text-champagne/80 sm:text-sm">{notes.map(note => `${note}.`).join(' ')}</p> : null}
      {children}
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
      notes={waiting ? asked.circumstances : undefined}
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
  const names = (creatures: StagedFight['foes']) => creatures.map(creature => creature.name).join(', ');
  return (
    <StoryCard
      name="A fight is at hand"
      title={`A fight is at hand: ${names(fight.foes)}`}
      detail={`${fight.distance_feet} feet away, in ${fight.light} light${fight.underwater ? ', underwater' : ''}.${fight.allies?.length ? ` Beside you: ${names(fight.allies)}.` : ''}`}
      hint="Or write something else: talk, run or hide."
      button="Roll Initiative"
      disabled={disabled}
      onAct={onFight}
    />
  );
}

interface AskedPaymentCardProps {
  readonly charge: PendingCharge;
  readonly disabled: boolean;
  readonly onPay: () => void;
}

// The price the storyteller named. The player confirms the coins on the sheet,
// or writes the story on without paying.
export function AskedPaymentCard({ charge, disabled, onPay }: AskedPaymentCardProps) {
  return (
    <StoryCard
      name="A price to pay"
      title={`A price to pay: ${formatCoinValue(charge.price_cp)}`}
      detail={charge.label}
      hint="Or write something else, and you keep your coins."
      button={`Pay ${formatCoinValue(charge.price_cp)}`}
      disabled={disabled}
      onAct={onPay}
    />
  );
}

interface GoodsCardProps {
  readonly offers: readonly SheetOffer[];
  readonly disabled: boolean;
  readonly onTrade: (offer: SheetOffer) => void;
}

// What the people here sell and buy. Each trade is confirmed on the sheet.
export function GoodsCard({ offers, disabled, onTrade }: GoodsCardProps) {
  const [open, setOpen] = useState(false);
  const sold = offers.filter(offer => offer.direction === 'sells').map(offer => offer.name);
  const bought = offers.filter(offer => offer.direction === 'buys').map(offer => offer.name);
  const some = (names: string[]) => names.length > 3 ? `${names.slice(0, 3).join(', ')} and ${names.length - 3} more` : names.join(', ');
  return (
    <StoryCard
      name="Goods to trade"
      title="You can trade here"
      detail={[sold.length ? `For sale: ${some(sold)}.` : '', bought.length ? `They buy: ${some(bought)}.` : ''].filter(Boolean).join(' ')}
      button={open ? 'Hide goods' : 'Show goods'}
      disabled={false}
      expanded={open}
      onAct={() => setOpen(shown => !shown)}
    >
      {open ? <TradeList className="max-h-40 basis-full overflow-y-auto" offers={offers} disabled={disabled} onTrade={onTrade} /> : null}
    </StoryCard>
  );
}
