import { useState } from 'react';
import type { CharacterSheetProjection } from '../../api/types';
import { ActionPreviewPanel } from '../character/ActionPreviewPanel';

/** A failed saving throw, a missed attack or another creature's roll waits for a feature that can still change it, and everything else that was happening waits with it. The server words the roll and lists the answers; previewing one spends nothing. */
export function FailedSaveChoice({ campaignId, actorId, sheet, save }: {
 readonly campaignId: string;
 readonly actorId: string;
 readonly sheet: CharacterSheetProjection;
 readonly save: NonNullable<CharacterSheetProjection['failed_save']>;
}) {
 const [selection, setSelection] = useState('');
 return <section aria-label="Choice about a roll" className="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden">
  <div className="min-h-0 flex-1 overflow-y-auto">
   <p role="status" className="text-sm text-champagne">{save.text} Choose what you do about it; everything else waits.</p>
   {selection && <ActionPreviewPanel key={selection} campaignId={campaignId} actorId={actorId} sheet={sheet} initialSelection={selection} />}
  </div>
  {!selection && <div className="flex shrink-0 flex-col gap-2">
   {save.choices.map(choice => <button key={choice.entry_id} type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(`${choice.kind}:${choice.entry_id}`)}>{choice.label}</button>)}
  </div>}
 </section>;
}
