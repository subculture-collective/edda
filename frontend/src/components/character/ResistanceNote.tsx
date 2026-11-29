import type { ResistanceReceipt } from '../../api/types';

// The server applied the halving; this shows what it halved and which source it used.
export function ResistanceNote({ receipt }: { readonly receipt?: ResistanceReceipt }) {
  if (!receipt) return null;
  return <section aria-label="Applied damage Resistance" className="space-y-1 wrap-break-word">
    <p>{receipt.reason} Damage {receipt.before} → {receipt.after}.</p>
    {receipt.applied.map(part => <small key={part.damage_type} className="block break-all text-pewter">{part.origin}</small>)}
  </section>;
}
