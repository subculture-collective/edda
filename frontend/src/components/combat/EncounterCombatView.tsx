import { useState } from 'react';
import type { CharacterSheetProjection, Encounter } from '../../api/types';
import { ActionPreviewPanel } from '../character/ActionPreviewPanel';
import type { NarrativeEntryItem } from '../narrative/NarrativeEntry';
import { NarrativePanel } from '../narrative/NarrativePanel';
import { AlertSwapChoice } from './AlertSwapChoice';
import { EncounterSummary } from './EncounterSummary';
import { ReactionChoice } from './ReactionChoice';
import { SavageChoice } from './SavageChoice';
import { FailedSaveChoice } from './FailedSaveChoice';
import { RollChoice } from './RollChoice';

/** The saved encounter, rather than transient socket events, owns this view. */
export function EncounterCombatView({ campaignId, actorId, sheet, encounter, entries }: {
 readonly campaignId: string;
 readonly actorId: string;
 readonly sheet: CharacterSheetProjection;
 readonly encounter: Encounter;
 readonly entries: NarrativeEntryItem[];
}) {
 const [choosing, setChoosing] = useState(false);
 const savage = encounter.actors.find(actor => actor.player)?.savage;
 const roll = encounter.actors.find(actor => actor.player)?.roll;
 return <section aria-label="Narrative combat" className="flex h-full min-h-0 flex-col gap-2 overflow-hidden">
   <EncounterSummary encounter={encounter} />
   {sheet.failed_save ? <FailedSaveChoice key={sheet.failed_save.text} campaignId={campaignId} actorId={actorId} sheet={sheet} save={sheet.failed_save} /> : encounter.alert_swap ? <AlertSwapChoice campaignId={campaignId} actorId={actorId} sheet={sheet} encounter={encounter} /> : savage ? <SavageChoice key={savage.target_id} campaignId={campaignId} actorId={actorId} sheet={sheet} encounter={encounter} savage={savage} /> : roll ? <RollChoice campaignId={campaignId} actorId={actorId} sheet={sheet} encounter={encounter} roll={roll} /> : encounter.reaction?.pending ? <ReactionChoice key={encounter.reaction.pending.id} campaignId={campaignId} actorId={actorId} sheet={sheet} encounter={encounter} /> : choosing ? <div className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden"><ActionPreviewPanel campaignId={campaignId} actorId={actorId} sheet={sheet} /></div>
    : <NarrativePanel className="min-h-0 flex-1 overflow-hidden" contentClassName="h-full max-h-none min-h-0" entries={entries} streamingEntry={null} isLoading={false} />}
   {!sheet.failed_save && !encounter.alert_swap && !savage && !roll && !encounter.reaction?.pending && <button type="button" className="hud-btn hud-btn-primary min-h-11 shrink-0" onClick={() => setChoosing(value => !value)}>{choosing ? 'Read combat story' : 'Choose combat action'}</button>}
 </section>;
}
