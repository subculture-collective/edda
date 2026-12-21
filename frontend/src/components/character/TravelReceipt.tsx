import { CheckReceipt } from './CheckReceipt';
import type { TravelReceipt as Receipt, CheckReceipt as Check } from '../../api/types';
import { formatCampaignSeconds } from '../../lib/campaignTime';
import { concentrationName } from '../../lib/concentrationName';

const duration = (seconds: number) => `${Math.floor(seconds / 60)} min ${String(seconds % 60).padStart(2, '0')} s`;

// The route facts, travel time and clock all come from the server.
type ExtendedReceipt = Receipt & {
  plan: Receipt['plan'] & { special_hours?: number; special_speed?: number; special_mph?: number; terrain_exception?: boolean };
  extended_travel?: boolean;
  extended_saves?: { day: number; hour: number; dc: number; check: Check; exhaustion?: { before: number; after: number } }[];
};

export function TravelReceipt({ receipt }: { readonly receipt: ExtendedReceipt }) {
  const { plan } = receipt;
  const dayChanged = Math.floor(receipt.time_before / 86400) !== Math.floor(receipt.time_after / 86400);
  return <section aria-label="Saved travel receipt" className="space-y-2 border border-jade/20 p-3 wrap-break-word">
    <p>Travelled from {receipt.from} to {receipt.to} at a {plan.pace} pace.</p>
    {!!plan.special_hours && <p>Sustained Speed {plan.special_speed} feet, {plan.special_mph?.toFixed(1)} mph normal rate; exact {plan.special_hours}-hour leg.{plan.terrain_exception && ' Full-leg Difficult Terrain exception.'}</p>}
    <p>{(plan.distance_feet / 5280).toFixed(2)} miles ({plan.distance_feet} feet), {plan.terrain} terrain, {plan.good_road ? 'good road' : 'no road'}: {duration(plan.seconds)}.</p>
    <p>Campaign time {formatCampaignSeconds(receipt.time_before)} → {formatCampaignSeconds(receipt.time_after)}. {dayChanged ? `Departure day total before this leg: ${duration(receipt.day_travel_before)}. Arrival day total after this leg: ${duration(receipt.day_travel_after)}.` : `Travel today ${duration(receipt.day_travel_before)} → ${duration(receipt.day_travel_after)}.`}</p>
    <p>Pace effect while travelling: {plan.effects.join('; ')}.</p>
    {receipt.check ? <><p>{plan.check_label}</p><CheckReceipt receipt={receipt.check} /></> : <p>{receipt.extended_travel ? 'No declared departure check.' : 'No checks were made during the segment.'}</p>}
    {receipt.foraging && <p>{receipt.foraging.rations_granted > 0 ? `Foraging granted ${receipt.foraging.rations_granted} ration units.` : 'No ration yield found.'}</p>}
    {receipt.extended_travel && <section aria-label="Your Extended Travel saves">
      {!receipt.extended_saves?.length && <p>Your travel did not reach an extra-hour saving throw this segment.</p>}
      {receipt.extended_saves?.map(save => <div key={`${save.day}:${save.hour}`}>
        <p>Day {save.day}, completed hour {save.hour}: DC {save.dc} Constitution saving throw.</p>
        <CheckReceipt receipt={save.check} />
        {save.exhaustion && <p>Exhaustion {save.exhaustion.before} → {save.exhaustion.after}.</p>}
      </div>)}
      <p>Other enrolled travellers’ save receipts are private.</p>
    </section>}
    {receipt.expired && <p>{concentrationName(receipt.expired)} expired on the way.</p>}
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect travel sources</summary>{receipt.source_ids.map((id, index) => <p key={index} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}
