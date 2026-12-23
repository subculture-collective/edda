import type { AcidArrowReceipt as Receipt, DelayedDamage } from '../../api/types';
import { BlessDie } from './BlessDie';
import { LuckLine } from './LuckLine';
import { ResistanceNote } from './ResistanceNote';

export function AcidArrowReceipt({ receipt }: { readonly receipt: Receipt }) {
  const attack = receipt.attack;
  return <section aria-label="Saved Acid Arrow receipt" className="space-y-2 border border-jade/20 p-3">
    <p className="text-jade">Acid Arrow against {attack.target}: {attack.outcome} · {attack.damage} {attack.damage_type}</p>
    <p>Attack: d20 {attack.die} + {attack.modifier.value}{attack.bless && ` + Bless ${attack.bless.die}`} = {attack.total}</p>
    <LuckLine luck={attack.luck} />
    <BlessDie bless={attack.bless} />
    <p>Damage dice: {attack.damage_dice.join(' + ')}{attack.outcome === 'miss' && ' · a miss deals half, rounded down'}</p>
    <ResistanceNote receipt={attack.resistance} />
    <p>Level {receipt.slot_level} slots {receipt.slots_before} → {receipt.slots_after}.</p>
    <p>{receipt.delayed ? `More Acid damage waits for the end of ${receipt.delayed.target}'s next turn (round ${receipt.delayed.due_round}).` : 'No later damage.'}</p>
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect Acid Arrow sources</summary>{attack.source_ids.map(id => <p key={id} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}

export function DelayedDamageReceipt({ receipt }: { readonly receipt: DelayedDamage }) {
  return <section aria-label="Saved delayed damage receipt" className="space-y-2 border border-jade/20 p-3">
    <p>{receipt.reason}</p>
    {receipt.dice && <p>Damage dice: {receipt.dice.map(value => `d4 ${value}`).join(' + ')} = {receipt.resistance?.before ?? receipt.damage} {receipt.damage_type}</p>}
    <ResistanceNote receipt={receipt.resistance} />
  </section>;
}
