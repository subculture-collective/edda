import type { CohortCastReceipt } from '../../api/types';
import { formatCampaignSeconds } from '../../lib/campaignTime';

// The server rolls and words every outcome; this only shows it.
export function SpellCohortReceipt({ receipt }: { readonly receipt: CohortCastReceipt }) {
  return <section aria-label="Saved spell receipt" className="space-y-2 border border-jade/20 p-3 wrap-break-word">
    <p>{receipt.reason}</p>
    {receipt.slow_cast?.percent && <p aria-label="Slow casting result">Slow rolled {receipt.slow_cast.percent} on a d100.
      {receipt.slow_cast.failed ? ' The cast failed.' : ' The cast went through.'}
      {receipt.slow_cast.failed && receipt.slow_cast.cost_spent ? ' The casting costs were spent.' : ''}
    </p>}
    {!!receipt.dice?.length && <p>Dice: {receipt.dice.join(' + ')} · total {receipt.total}</p>}
    {receipt.results.length > 0 && <ul aria-label="Spell results" className="space-y-1">{receipt.results.map((result, index) => <li key={index}>{result.target}: {result.outcome}</li>)}</ul>}
    <p>Spell slots remaining: {receipt.slots_before} → {receipt.slots_after}.</p>
    {receipt.time_after !== receipt.time_before && <p>Casting ended at {formatCampaignSeconds(receipt.time_after)}.</p>}
    {receipt.after && <p>Concentration lasts until {formatCampaignSeconds(receipt.after.expires_at)}.</p>}
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect spell sources</summary>{receipt.source_ids.map(id => <p key={id} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}
