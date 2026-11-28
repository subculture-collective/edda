import type { CoinReceipt as Receipt } from '../../api/types';

// The public receipt of a coin action: no holding, tendered coins or GM price.
export function CoinReceipt({ receipt }: { readonly receipt: Receipt }) {
  return <section aria-label="Saved coin receipt" className="space-y-2 border border-jade/20 p-3 wrap-break-word">
    <p>{receipt.reason}</p>
    {receipt.item && <p>{receipt.quantity} × {receipt.item}{receipt.included && ' · included in a lifestyle'}.</p>}
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect coin sources</summary>{receipt.source_ids.map((id, index) => <p key={index} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}
