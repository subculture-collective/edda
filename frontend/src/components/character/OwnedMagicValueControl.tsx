import { useEffect, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import type { ItemResponse } from '../../api/types';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const variant = /^srd-5\.2\.1:content\/items\/[a-z0-9-]+\/variant\/[a-z0-9-]+$/;
const magicRarity = new Set(['uncommon', 'rare', 'very-rare', 'legendary', 'artifact']);
type Choice = { id: string; name: string; identity: string; base?: string };
type Guide = { identity: string; base?: string; name: string; rarity: string; consumable: boolean; value: string };

function ownedChoices(rows: ItemResponse[] | undefined, campaignId: string, actorId: string): Choice[] {
  return (rows ?? []).flatMap(item => {
    if (item.campaign_id !== campaignId || item.player_character_id !== actorId || item.quantity <= 0 ||
      !magicRarity.has(item.rarity) || item.item_type === 'consumable') return [];
    const identity = item.properties.srd521_item;
    const base = item.properties.srd521_base;
    if (typeof identity !== 'string' || !variant.test(identity) || item.properties.srd521_id !== undefined ||
      (base !== undefined && (typeof base !== 'string' || !variant.test(base)))) return [];
    return [{ id: item.id, name: item.name, identity, base }];
  });
}

function sameChoice(a: Choice, b: Choice) {
  return a.id === b.id && a.name === b.name && a.identity === b.identity && a.base === b.base;
}

export function OwnedMagicValueControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [open, setOpen] = useState(false);
  return <div className="my-3">
    <button type="button" className={button} aria-expanded={open} onClick={() => setOpen(value => !value)}>Magic-item value guide</button>
    {open && <ValueLookup key={campaignId + ':' + actorId} campaignId={campaignId} actorId={actorId} />}
  </div>;
}

function ValueLookup({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const inventoryPath = buildCampaignPath(campaignId, 'character', 'inventory');
  const inventory = useQuery({ queryKey: ['campaign', campaignId, 'owned-magic-guide-inventory', actorId],
    queryFn: ({ signal }) => apiFetch<ItemResponse[]>(inventoryPath, { signal, cache: 'no-store' }), retry: false, gcTime: 0, refetchOnMount: 'always' });
  const choices = ownedChoices(inventory.data, campaignId, actorId);
  const [id, setID] = useState('');
  const [report, setReport] = useState<{ choice: Choice; guide: Guide }>();
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const running = useRef<AbortController | undefined>(undefined);
  useEffect(() => () => running.current?.abort(), []);
  const selected = choices.find(choice => choice.id === id);
  const guide = !inventory.isError && selected && report && sameChoice(report.choice, selected) ? report.guide : undefined;

  async function lookup(choice: Choice) {
    if (running.current) return;
    const controller = new AbortController();
    const { signal } = controller;
    const options = { signal, cache: 'no-store' as const };
    running.current = controller;
    setBusy(true);
    setReport(undefined);
    setMessage('');
    try {
      const latest = await apiFetch<ItemResponse[]>(inventoryPath, options);
      if (signal.aborted) return;
      if (!ownedChoices(latest, campaignId, actorId).some(current => sameChoice(current, choice))) {
        setMessage('The selected inventory item could not be confirmed. Close and reopen the guide to refresh the choices.');
        return;
      }
      const params = new URLSearchParams({ identity: choice.identity, ...(choice.base ? { base: choice.base } : {}) });
      const result = await apiFetch<Guide>(buildCampaignPath(campaignId, 'economy', 'magic-item-guide') + '?' + params, options);
      if (signal.aborted) return;
      if (result.identity !== choice.identity || result.base !== choice.base || result.consumable !== false ||
        typeof result.name !== 'string' || !result.name.trim() || !magicRarity.has(result.rarity) ||
        typeof result.value !== 'string' || !result.value.trim()) {
        setMessage('No matching guide value could be confirmed for this item.');
        return;
      }
      setReport({ choice, guide: result });
    } catch {
      if (!signal.aborted) setMessage('No matching guide value could be confirmed for this item.');
    } finally {
      if (!signal.aborted) setBusy(false);
      running.current = undefined;
    }
  }

  return <section aria-label="Owned magic-item value guide" className="my-3 space-y-2">
    <h4>Owned magic-item value guide</h4>
    <p>Look up the rules reference value for one owned non-consumable magic item. It is not an offer, a sale price, or proof that an item is available.</p>
    {inventory.isPending && <p role="status">Loading owned inventory…</p>}
    {inventory.isError && <p role="status">Owned inventory could not be checked.</p>}
    {inventory.isSuccess && choices.length === 0 && <p role="status">No matching magic items were found in this character’s inventory.</p>}
    {inventory.isSuccess && !!choices.length && <>
      <label>Owned magic item
        <select value={id} disabled={busy} className="block min-h-11 w-full rounded border border-pewter bg-midnight px-2"
          onChange={event => { setID(event.target.value); setReport(undefined); setMessage(''); }}>
          <option value="" disabled>Choose an item</option>
          {choices.map(choice => <option key={choice.id} value={choice.id}>{choice.name} ({choice.id.slice(-8)})</option>)}
        </select>
      </label>
      <button type="button" className={button} disabled={!selected || busy} onClick={() => selected && void lookup(selected)}>Look up guide value</button>
    </>}
    {busy && <p role="status">Checking exact guide value…</p>}
    {message && <p role="status">{message}</p>}
    {guide && <section aria-label="Rules reference value">
      <p>{guide.name} · {guide.rarity.replace('-', ' ')}</p>
      <p>Guide value: {guide.value}</p>
    </section>}
  </section>;
}
