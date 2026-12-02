import { useState } from 'react';
import type { CharacterSheetProjection, Encounter, RollWindow } from '../../api/types';
import { ActionPreviewPanel } from '../character/ActionPreviewPanel';

const labels: Record<string, string> = {
 'bardic-inspiration': 'Add my Bardic Inspiration die',
 'peerless-skill': 'Add my Bardic Inspiration die with Peerless Skill',
 'tactical-mind': 'Add 1d10 with Tactical Mind',
 'boon-of-fate': 'Add 2d4 with Improve Fate',
 'stroke-of-luck': 'Turn the d20 into a 20 with Stroke of Luck',
 'heroic-inspiration': 'Reroll the d20 with Heroic Inspiration',
 accept: 'Accept the failure',
};

/** A failed roll of the player's own waits for a feature that acts on it, so every other action does too. Previewing a choice spends nothing. */
export function RollChoice({ campaignId, actorId, sheet, encounter, roll }: {
 readonly campaignId: string;
 readonly actorId: string;
 readonly sheet: CharacterSheetProjection;
 readonly encounter: Encounter;
 readonly roll: RollWindow;
}) {
 const [selection, setSelection] = useState('');
 const target = encounter.actors.find(actor => actor.id === roll.target_id);
 const status = roll.attack
  ? `Your ${roll.attack.weapon} attack against ${target?.name ?? 'the foe'} missed (total ${roll.attack.total}). Choose a feature that acts on the miss, or accept it; nothing that follows the miss has happened yet.`
  : `Your ${roll.action === 'hide' ? 'Hide' : 'escape'} check failed (total ${roll.check?.total ?? 0}). Choose a feature that acts on the failed check, or accept it; the failure has not applied yet.`;
 return <section aria-label="Failed roll choice" className="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden">
  <div className="min-h-0 flex-1 overflow-y-auto">
   <p role="status" className="text-sm text-champagne">{status}</p>
   {selection && <ActionPreviewPanel key={selection} campaignId={campaignId} actorId={actorId} sheet={sheet} initialSelection={selection} />}
  </div>
  {!selection && <div className="flex shrink-0 flex-col gap-2">
   {roll.options.map(option => <button key={option} type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(`combat-roll-choice:${option}`)}>{labels[option] ?? option}</button>)}
  </div>}
 </section>;
}
