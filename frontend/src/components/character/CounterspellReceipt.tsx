import type { CounterspellReceipt as Receipt } from '../../api/types';
import { CheckReceipt } from './CheckReceipt';
import { SpellReceipt } from './SpellReceipt';

const headings: Record<Receipt['status'], string> = {
  pending: 'Casting suspended',
  countered: 'Spell countered',
  resolved: 'Spell resolved',
  abandoned: 'Casting abandoned',
};

export function CounterspellReceipt({ receipt }: { readonly receipt: Receipt }) {
  return <section aria-label="Saved casting attempt receipt" className="space-y-2 border border-jade/20 p-3">
    <p className="text-jade">{headings[receipt.status]}</p>
    <p>{receipt.reason}</p>
    <p>Level {receipt.slot_level} slots {receipt.slots_before} → {receipt.slots_after}.</p>
    {receipt.check && <CheckReceipt receipt={receipt.check} />}
    {receipt.spell && <SpellReceipt receipt={receipt.spell} />}
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect casting attempt sources</summary>{receipt.source_ids.map(id => <p key={id} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}
