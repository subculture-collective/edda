import type { SaveDamageReceipt as Receipt } from '../../api/types';
import { CheckReceipt } from './CheckReceipt';
import { EffectReceipt } from './EffectReceipt';
import { ResistanceNote } from './ResistanceNote';
import { ZeroHPReceipt } from './ZeroHPReceipt';

function saveText(receipt: Receipt) {
  if (receipt.evasion) return receipt.outcome === 'success' ? 'Evasion: a success takes no damage.' : `Evasion: a failure takes half, ${receipt.save_damage}.`;
  return receipt.outcome === 'success' ? `A success takes half, ${receipt.save_damage}, rounded down.` : `A failure takes all ${receipt.save_damage}.`;
}

// Every die, the save, the damage and any halving come from the server.
export function SaveDamageReceipt({ receipt }: { readonly receipt: Receipt }) {
  return <section aria-label="Saved saving throw damage receipt" className="space-y-2 border border-jade/20 p-3 wrap-break-word">
    <p className="capitalize text-jade">{receipt.ability} saving throw{receipt.dc !== undefined && ` · DC ${receipt.dc}`}: {receipt.outcome}</p>
    {receipt.check ? <CheckReceipt receipt={receipt.check} /> : <p>{receipt.auto_fail}: the save fails without a roll.</p>}
    {receipt.indomitable && <p>Indomitable: the failed save (total {receipt.indomitable.original.total}) was rerolled with +{receipt.indomitable.bonus}; the new roll above stands. Uses {receipt.indomitable.uses_before} → {receipt.indomitable.uses_after}.</p>}
    {receipt.heroic && <p>Heroic Inspiration: the d20 of the failed save (total {receipt.heroic.original.total}) was rerolled as {receipt.heroic.new_d20}; the total above stands.</p>}
    {receipt.stroke_of_luck && <p>Stroke of Luck: the failed save (total {receipt.stroke_of_luck.original.total}) counts its d20 as 20; the total above stands.</p>}
    {receipt.bardic_inspiration && <p>Bardic Inspiration: the d{receipt.bardic_inspiration.die} rolled {receipt.bardic_inspiration.roll} and is expended; the failed save (total {receipt.bardic_inspiration.original}) became {receipt.bardic_inspiration.total}.</p>}
    {receipt.ring && <p>Reaction: the {receipt.ring.item} turned the failed save into a success. Charges {receipt.ring.before} → {receipt.ring.after}.</p>}
    {receipt.survivor && <p>Disciplined Survivor: the failed save (total {receipt.survivor.original.total}) was rerolled and the new roll above stands. Focus Points {receipt.survivor.focus_before} → {receipt.survivor.focus_after}.</p>}
    {receipt.waiting?.length ? <p>{receipt.dice.length}d{receipt.die_sides} {receipt.damage_type}: {receipt.dice.join(', ')} = {receipt.rolled}. No damage yet: choose what to do about the failed save in the action menu.</p> : <>
      <p>{receipt.dice.length}d{receipt.die_sides} {receipt.damage_type}: {receipt.dice.join(', ')} = {receipt.rolled}. {saveText(receipt)}</p>
      <ResistanceNote receipt={receipt.resistance} />
      <p>{receipt.damage} {receipt.damage_type} damage. HP {receipt.hp_before} → {receipt.hp_after}.</p>
    </>}
    {receipt.concentration && <EffectReceipt receipt={receipt.concentration} />}
    {receipt.zero_hp && <ZeroHPReceipt receipt={receipt.zero_hp} />}
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect saving throw sources</summary>{receipt.source_ids.map((id, index) => <p key={index} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}
