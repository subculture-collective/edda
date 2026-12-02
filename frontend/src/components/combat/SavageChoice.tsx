import { useState } from 'react';
import type { CharacterSheetProjection, Encounter, SavageWindow } from '../../api/types';
import { ActionPreviewPanel } from '../character/ActionPreviewPanel';

const faces = (dice: number[]) => dice.join(' + ');

/** Savage Attacker: the hit's damage waits, so every other action does too. Previewing a roll spends nothing. */
export function SavageChoice({ campaignId, actorId, sheet, encounter, savage }: {
 readonly campaignId: string;
 readonly actorId: string;
 readonly sheet: CharacterSheetProjection;
 readonly encounter: Encounter;
 readonly savage: SavageWindow;
}) {
 const [selection, setSelection] = useState('');
 const target = encounter.actors.find(actor => actor.id === savage.target_id);
 const [first, second] = savage.attack.savage_attacker.rolls;
 return <section aria-label="Savage Attacker choice" className="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden">
  <div className="min-h-0 flex-1 overflow-y-auto">
   <p role="status" className="text-sm text-champagne">{`Your ${savage.attack.weapon} hit ${target?.name ?? 'the foe'} (total ${savage.attack.total}). Savage Attacker rolled the weapon's damage dice twice: ${faces(first.dice)} and ${faces(second.dice)}. Choose the roll to use; no damage has applied yet.`}</p>
   {selection && <ActionPreviewPanel key={selection} campaignId={campaignId} actorId={actorId} sheet={sheet} initialSelection={selection} />}
  </div>
  {!selection && <div className="flex shrink-0 flex-col gap-2">
   <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-damage-choice:first')}>{`Preview the first roll (${faces(first.dice)})`}</button>
   <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-damage-choice:second')}>{`Preview the second roll (${faces(second.dice)})`}</button>
  </div>}
 </section>;
}
