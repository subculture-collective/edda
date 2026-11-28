import type { EmanationSaveReceipt, SpeedReceipt } from '../../api/types';

export function EmanationSave({ receipt }: { readonly receipt: EmanationSaveReceipt }) {
  return <section aria-label="Saved Spirit Guardians save" className="space-y-2 border border-jade/20 p-3 wrap-break-word">
    <p className="text-jade">{receipt.reason}</p>
    <p>Round {receipt.turn.round}, turn {receipt.turn.turn_sequence}. Damage dice: {receipt.damage_dice.map(value => `d8 ${value}`).join(' + ')} = {receipt.rolled_damage}{receipt.outcome === 'success' && ' · a success takes half, rounded down'}.</p>
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect save sources</summary><p className="break-all text-pewter">Cast ID: {receipt.cast_id}</p>{receipt.source_ids.map(id => <p key={id} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}

export function EmanationSpeed({ receipt }: { readonly receipt: SpeedReceipt }) {
  const special = Object.entries(receipt.speeds).filter(([kind]) => kind !== 'walk');
  return <section aria-label="Saved Spirit Guardians movement" className="space-y-2 border border-jade/20 p-3 wrap-break-word">
    <p>{receipt.reason}</p>
    {special.length > 0 && <p>Other speeds: {special.map(([kind, feet]) => `${kind} ${feet}`).join(', ')}.</p>}
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect Speed derivation</summary>
      <ul>{receipt.speed.derivation.map((term, index) => <li key={index}>{term.label}{term.value !== 0 && `: ${term.value}`}<small className="block break-all text-pewter">{term.source_id}</small></li>)}</ul>
    </details>
  </section>;
}
