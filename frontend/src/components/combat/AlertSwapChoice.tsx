import { useState } from 'react';
import type { CharacterSheetProjection, Encounter } from '../../api/types';
import { ActionPreviewPanel } from '../character/ActionPreviewPanel';

/** Alert's Initiative Swap: no turn starts until the player swaps or keeps the order. Previewing spends nothing. */
export function AlertSwapChoice({ campaignId, actorId, sheet, encounter }: {
 readonly campaignId: string;
 readonly actorId: string;
 readonly sheet: CharacterSheetProjection;
 readonly encounter: Encounter;
}) {
 const [selection, setSelection] = useState('');
 const player = encounter.actors.find(actor => actor.player);
 const allies = encounter.actors.filter(actor => actor.ally && !actor.incapacitated);
 return <section aria-label="Alert Initiative choice" className="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden">
  <div className="min-h-0 flex-1 overflow-y-auto">
   <p role="status" className="text-sm text-champagne">{`You rolled Initiative ${player?.initiative ?? ''}. Alert lets you swap your Initiative with a willing ally before the first turn, or keep the rolled order.`}</p>
   {selection && <ActionPreviewPanel key={selection} campaignId={campaignId} actorId={actorId} sheet={sheet} initialSelection={selection} />}
  </div>
  {!selection && <div className="flex shrink-0 flex-col gap-2">
   {allies.map(ally => <button key={ally.id} type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(`combat-alert-swap:${ally.id}`)}>{`Preview swapping with ${ally.name} (${ally.initiative})`}</button>)}
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-alert-swap:keep')}>Preview keeping the order</button>
  </div>}
 </section>;
}
