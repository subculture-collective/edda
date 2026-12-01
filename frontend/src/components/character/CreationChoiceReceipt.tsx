import type { CreationChoiceReceipt as Receipt } from '../../api/types';

// The items, Gold Pieces and grants all come from the saved server receipt.
export function CreationChoiceReceipt({ receipt }: { readonly receipt: Receipt }) {
  return <section aria-label="Saved creation choice receipt" className="space-y-2 border border-gold/20 p-3 text-sm">
    <p className="wrap-break-word">{receipt.reason}</p>
    {!!receipt.items?.length && <ul aria-label="Items added">{receipt.items.map(item => <li key={item.id}>{item.name} × {item.quantity}</li>)}</ul>}
    {receipt.gold_pieces !== undefined && <p>{receipt.gold_pieces} GP</p>}
    <details><summary className="min-h-11 cursor-pointer py-2">Choice sources</summary>{[...receipt.source_ids, ...(receipt.grant_ids ?? [])].map(source => <p key={source} className="break-all">{source}</p>)}</details>
  </section>;
}
