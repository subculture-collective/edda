import type { TransportReceipt as Receipt } from '../../api/types';

// The public receipt of a load or hitch: table rows only, no item or weight.
export function TransportReceipt({ receipt }: { readonly receipt: Receipt }) {
  return <section aria-label="Saved load receipt" className="space-y-2 border border-jade/20 p-3 wrap-break-word">
    <p>{receipt.reason}</p>
    <p>{receipt.row}{!!receipt.animals?.length && `: ${receipt.animals.join(', ')}`}.</p>
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect load sources</summary>{receipt.source_ids.map((id, index) => <p key={index} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}
