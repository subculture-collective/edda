import type { CraftReceipt as Receipt } from '../../api/types';

// The public receipt of a workday: no inventory, cost, day count or ruling.
export function CraftReceipt({ receipt }: { readonly receipt: Receipt }) {
  return <section aria-label="Saved crafting receipt" className="space-y-2 border border-jade/20 p-3 wrap-break-word">
    <p>{receipt.reason}</p>
    <p>{receipt.item}: {receipt.hours} hours on campaign day {receipt.day} by {receipt.participants.join(', ')}.</p>
    {receipt.completed && <p>{receipt.item} created.</p>}
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect crafting sources</summary>{receipt.source_ids.map((id, index) => <p key={index} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}
