import type { TrinketReceipt as Receipt } from '../../api/types';

// The row, die and choice all come from the saved server receipt.
export function TrinketReceipt({ receipt }: { readonly receipt: Receipt }) {
  return <section aria-label="Saved trinket receipt" className="space-y-2 border border-gold/20 p-3 text-sm">
    <p className="wrap-break-word">{receipt.size} trinket, roll {receipt.printed}: {receipt.description}</p>
    {receipt.choice && <p>It sounds as if it is filled with {receipt.choice}.</p>}
    <details><summary className="min-h-11 cursor-pointer py-2">Trinket sources</summary>{receipt.source_ids.map(source => <p key={source} className="break-all">{source}</p>)}</details>
  </section>;
}
