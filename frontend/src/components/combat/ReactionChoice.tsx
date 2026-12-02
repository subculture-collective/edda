import { useState } from 'react';
import type { CharacterSheetProjection, Encounter } from '../../api/types';
import { ActionPreviewPanel } from '../character/ActionPreviewPanel';

/** A saved trigger offers consent; previewing either choice never spends it. */
export function ReactionChoice({ campaignId, actorId, sheet, encounter }: {
 readonly campaignId: string;
 readonly actorId: string;
 readonly sheet: CharacterSheetProjection;
 readonly encounter: Encounter;
}) {
 const [selection, setSelection] = useState('');
 const trigger = encounter.reaction?.pending;
 if (!trigger) return null;
 const target = encounter.actors.find(actor => actor.id === trigger.target_id);
 const uncanny = trigger.deflect?.feature === 'uncanny-dodge';
 return <section aria-label="Reaction choice" className="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden">
  <div className="min-h-0 flex-1 overflow-y-auto">
   <p role="status" className="text-sm text-champagne">{trigger.cutting_words
    ? `${target?.name ?? 'The foe'}'s ${trigger.cutting_words.attack.weapon} ${trigger.cutting_words.attack.outcome} (total ${trigger.cutting_words.attack.total} against your Armor Class ${trigger.cutting_words.armor_class}) for ${trigger.cutting_words.attack.damage} ${trigger.cutting_words.attack.damage_type} damage, which is waiting. You may use Cutting Words to subtract your Bardic Inspiration die from the attack roll or the damage roll, spending your reaction and one use, or decline and take it.`
    : trigger.deflect
    ? `${target?.name ?? 'The foe'}'s ${trigger.deflect.attack.weapon} hit you (total ${trigger.deflect.attack.total}) for ${trigger.deflect.attack.damage} ${trigger.deflect.attack.damage_type} damage, which is waiting. You may use ${uncanny ? 'Uncanny Dodge to halve it' : 'Deflect Attacks to reduce it'}, spending your reaction, or decline and take it.`
    : `${target?.name ?? 'The visible foe'} is about to move out of your 5-foot reach. You may make one Longsword opportunity attack before that movement, spending your reaction, or decline at no cost.`}</p>
   {selection && <ActionPreviewPanel key={selection} campaignId={campaignId} actorId={actorId} sheet={sheet} initialSelection={selection} reaction={encounter.reaction} />}
  </div>
  {!selection && trigger.cutting_words && <div className="flex shrink-0 flex-col gap-2">
   <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-cutting-words:attack')}>Preview Cutting Words on the attack roll</button>
   <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-cutting-words:damage')}>Preview Cutting Words on the damage roll</button>
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-decline-reaction')}>Preview decline</button>
  </div>}
  {!selection && !trigger.cutting_words && <div className="flex shrink-0 flex-col gap-2">
   <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(uncanny ? 'combat-uncanny-dodge' : trigger.deflect ? 'combat-deflect' : `combat-react:${trigger.weapon_id}`)}>{uncanny ? 'Preview Uncanny Dodge' : trigger.deflect ? 'Preview Deflect Attacks' : 'Preview opportunity attack'}</button>
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-decline-reaction')}>Preview decline</button>
  </div>}
 </section>;
}
