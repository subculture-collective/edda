import { formatCoinValue } from '../../lib/coins';
import { CheckReceipt } from './CheckReceipt';
import type { CoinReceipt as Receipt } from '../../api/types';

// The public receipt of a coin action: no holding, tendered coins or GM price.
export function CoinReceipt({ receipt }: { readonly receipt: Receipt }) {
  return <section aria-label="Saved coin receipt" className="space-y-2 border border-jade/20 p-3 wrap-break-word">
    <p>{receipt.reason}</p>
    {receipt.repair && <p>{receipt.repair.row}: {receipt.repair.repaired} Hit Points repaired, {receipt.repair.hit_points_before} to {receipt.repair.hit_points_after} of {receipt.repair.hit_points_maximum}, for {formatCoinValue(receipt.repair.price_cp)}.{receipt.repair.expired && ` ${receipt.repair.expired} expired.`}</p>}
    {receipt.book?.expired && <p>{receipt.book.expired} expired.</p>}
    {receipt.copy && <><CheckReceipt receipt={receipt.copy.check} />{receipt.copy.expired && <p>{receipt.copy.expired} expired.</p>}</>}
    {receipt.item && <p>{receipt.quantity} × {receipt.item}{receipt.included && ' · included in a lifestyle'}.</p>}
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect coin sources</summary>{receipt.source_ids.map((id, index) => <p key={index} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}
