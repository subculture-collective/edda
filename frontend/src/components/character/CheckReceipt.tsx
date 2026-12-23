import type { CheckReceipt as Receipt } from '../../api/types';
import { BlessDie } from './BlessDie';
import { LuckLine } from './LuckLine';
import { GuidanceDie } from './GuidanceDie';

// All values, the kept die and the disclosed outcome come from the server.
export function CheckReceipt({ receipt }: { readonly receipt: Receipt }) {
  const label = `${receipt.skill ?? receipt.ability} ${receipt.kind === 'saving-throw' ? 'saving throw' : 'check'}`;
  const outcome = receipt.outcome === 'unknown' ? 'Outcome not revealed' : receipt.outcome;
  return <details className="border border-jade/20 p-3">
    <summary className="min-h-11 cursor-pointer py-2 capitalize text-jade">{label}: {receipt.automatic_failure ? 'no roll' : receipt.total} · {outcome}</summary>
    <p className="text-sm capitalize">{receipt.mode} · {receipt.rules_version}</p>
    {receipt.automatic_failure && <p className="text-sm">Failed without a roll: {receipt.automatic_failure}.</p>}
    {!!receipt.disadvantage_from?.length && <p className="text-sm">Disadvantage from {receipt.disadvantage_from.join(', ')}.</p>}
    {!!receipt.advantage_from?.length && <p className="text-sm">Advantage from {receipt.advantage_from.join(', ')}.</p>}
    <ul aria-label="Individual dice" className="my-3 space-y-2 text-sm">
      {receipt.dice.map((die, index) => <li key={index}>d{die.sides}: {die.value} ({die.kept ? 'kept' : 'discarded'})</li>)}
    </ul>
    <LuckLine luck={receipt.luck} />
    <BlessDie bless={receipt.bless} />
    <GuidanceDie guidance={receipt.guidance} />
    {!!receipt.burst_of_ingenuity && <p>Burst of Ingenuity: +{receipt.burst_of_ingenuity}</p>}
    <p>Modifier: {receipt.modifier.value}</p>
    <ul aria-label="Modifier sources" className="my-3 space-y-2 text-sm">
      {receipt.modifier.derivation.map((term, index) => <li key={index}>{term.label}: {term.value}<small className="block break-all text-pewter">{term.source_id}</small></li>)}
    </ul>
    <p>Total: {receipt.total}</p>
    {receipt.reliable_talent && <p>Reliable Talent: the d20 rolled {receipt.reliable_talent.rolled} and counts as {receipt.reliable_talent.used}.</p>}
    {receipt.indomitable_might && <p>Indomitable Might: your Strength score {receipt.indomitable_might.score} replaced the rolled total {receipt.indomitable_might.rolled_total}.</p>}
    <p>{receipt.dc === undefined ? 'DC undisclosed' : `DC: ${receipt.dc}`}</p>
    <p className="capitalize">{outcome}</p>
    <ul aria-label="Test sources" className="mt-3 space-y-2 text-sm text-pewter">
      {receipt.source_ids.map(id => <li key={id} className="break-all">{id}</li>)}
    </ul>
  </details>;
}
