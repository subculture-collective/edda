import type { AdvancementReceipt as Receipt } from '../../api/types';
import { advancementDie, className } from '../../lib/advancement';

export function AdvancementReceipt({ receipt }: { readonly receipt: Receipt }) {
  const klass = receipt.class ?? 'fighter';
  const barbarian = klass === 'barbarian';
  return <section aria-label="Saved advancement receipt" className="space-y-2 border border-jade/20 p-3">
    <p>{receipt.entered ? `Entered ${className(klass)} at class level 1; character level` : `${className(klass)} level`} {receipt.level_before} → {receipt.level_after}. {receipt.choice === 'fixed' ? 'Fixed HP' : 'Rolled HP'}: d{advancementDie(klass)} value {receipt.die}, gain {receipt.hp_gain}. Maximum HP {receipt.max_hp_before} → {receipt.max_hp_after}.</p>
    {receipt.entered
      ? <p>Current HP unchanged. Proficiency Bonus comes from the character level; the later class gives its reduced proficiencies and level 1 features only. {receipt.bard_choices} {receipt.class_choices} {receipt.cleric_choices} {receipt.sorcerer_choices} {receipt.wizard_choices} {receipt.fighter_choices}</p>
      : receipt.bard_choices || receipt.cleric_choices || receipt.sorcerer_choices || receipt.wizard_choices || receipt.warlock_choices || receipt.class_choices
      ? <p>Current HP, spent uses and spent spell slots are unchanged. {receipt.warlock_choices} {receipt.bard_choices} {receipt.cleric_choices} {receipt.sorcerer_choices} {receipt.wizard_choices} {receipt.class_choices}</p>
      : receipt.class === 'fighter'
      ? <p>Current HP and spent feature uses are unchanged. {receipt.fighter_choices}</p>
      : barbarian
      ? <p>Current HP unchanged. Proficiency Bonus and Fast Movement are derived from the new level; no other feature is granted.</p>
      : receipt.class
      ? <p>Current HP unchanged. Proficiency Bonus, features and resources are derived from the new level; no subclass, spell or other choice is granted.</p>
      : <p>Current HP unchanged. Defense and mastery choices retained. Level-two Action Surge supports one extra Action except Magic on your owned active ordinary encounter turn. Tactical Mind supports a saved failed check from the selected Edda Easy Strength (Athletics) DC 10 fixture.</p>}
    <details><summary className="min-h-11 cursor-pointer py-2">Inspect advancement sources</summary>{receipt.source_ids.map(id => <p key={id} className="break-all text-pewter">{id}</p>)}</details>
  </section>;
}
