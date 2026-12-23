import type { EquipmentReceipt as Receipt } from '../../api/types';
import { concentrationName } from '../../lib/concentrationName';

export function EquipmentReceipt({ receipt }: { readonly receipt: Receipt }) {
  return <section aria-label="Saved equipment receipt" className="space-y-2 border border-gold/20 p-3 text-sm">
    {receipt.held ? <p>{receipt.held}: {receipt.equipped_after ? 'in hand' : 'put away'}.</p> : <><p>{receipt.name ?? receipt.equipment}: {receipt.equipped_after ? 'Equipped' : 'Removed'}. AC {receipt.ac_before} to {receipt.ac_after}.{receipt.speed_after !== undefined && ` Speed ${receipt.speed_before} to ${receipt.speed_after} feet.`}</p>
    <p>Campaign time: {receipt.time_before} to {receipt.time_after} seconds (+{receipt.time_after - receipt.time_before}).</p></>}
    {receipt.expired && <p>{concentrationName(receipt.expired)} expired.</p>}
    <details><summary>Equipment sources</summary>{receipt.source_ids.map(source => <p key={source} className="break-all">{source}</p>)}</details>
  </section>;
}
