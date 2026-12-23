import type { AskedCheck } from '../../api/types';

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
    <section aria-label="Check for the story" className="flex flex-none flex-wrap items-center justify-between gap-x-3 gap-y-2 border-2 border-gold/30 bg-charcoal px-4 py-2 text-sm">
      <div role="status" className="min-w-0 flex-1 basis-40">
        <p className="font-semibold text-gold">{waiting ? asked.label : `${asked.label}: ${outcome}`}</p>
        <p className="wrap-break-word text-champagne/80">{asked.reason}</p>
        {waiting ? <p className="hidden text-xs text-pewter sm:block">Or write something else, and the story goes on without this roll.</p> : null}
      </div>
      <button type="button" className="hud-btn hud-btn-primary min-h-11 shrink-0" disabled={disabled} onClick={waiting ? onRoll : onContinue}>
        {waiting ? 'Roll for it' : 'Continue'}
      </button>
    </section>
  );
}
