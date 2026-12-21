import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

export const inkCraftProduct = 'srd-5.2.1:content/items/ink/variant/standard';
const kind = 'raw-material-availability';
const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const uuid = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;
type Ruling = {
  id: string; actor_id: string; product: string; procedure: string;
  kind: string; status: string; value: unknown; disclosed: boolean;
};

function isOpenInkRuling(row: Ruling | undefined, actor: string) {
  return row?.actor_id === actor && row.product === inkCraftProduct &&
    row.kind === kind && row.status === 'open';
}

export function InkMaterialControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [open, setOpen] = useState(false);
  return <div className="my-3">
    <button type="button" className={button} aria-expanded={open} onClick={() => setOpen(value => !value)}>
      Ink crafting materials
    </button>
    {open && <InkMaterialForm campaignId={campaignId} actorId={actorId} />}
  </div>;
}

function InkMaterialForm({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const path = buildCampaignPath(campaignId, 'crafting', 'rulings');
  const [reviewing, setReviewing] = useState(false);
  const sending = useRef<AbortController | null>(null);
  useEffect(() => () => { sending.current?.abort(); }, []);
  const read = async (signal?: AbortSignal) => {
    // Keep only the exact actor + Ink ruling status, not the private list.
    const rows = await apiFetch<Ruling[]>(path, { cache: 'no-store', signal });
    if (!Array.isArray(rows)) throw new Error('Invalid crafting ruling status');
    const open = rows.filter(row => isOpenInkRuling(row, actorId));
    if (open.length === 0) return 'none';
    if (open.length !== 1 || open[0].procedure !== 'nonmagical-crafting' || !uuid.test(open[0].id) || typeof open[0].value !== 'boolean') {
      throw new Error('Invalid saved Ink ruling');
    }
    return open[0].value ? 'available' : 'not-available';
  };
  const status = useQuery({
    queryKey: ['campaign', campaignId, 'private-ink-material', actorId],
    queryFn: ({ signal }) => read(signal),
    retry: false, gcTime: 0, refetchOnReconnect: false, refetchOnWindowFocus: false,
  });
  const save = useMutation({
    mutationFn: async (signal: AbortSignal) => {
      if (await read(signal) !== 'none') return 'changed';
      signal.throwIfAborted();
      const saved = await apiFetch<Ruling>(path, { method: 'POST', signal, body: {
        actor_id: actorId, product: inkCraftProduct, kind, value: true, disclosed: false,
      } });
      if (!isOpenInkRuling(saved, actorId) || saved.procedure !== 'nonmagical-crafting' || !uuid.test(saved.id) || saved.value !== true || saved.disclosed !== false) {
        throw new Error('No matching saved Ink ruling');
      }
      return 'recorded';
    },
    retry: false,
    onSettled: async (_, error) => {
      setReviewing(false);
      if (!error) await client.invalidateQueries({ queryKey: ['campaign', campaignId] });
      sending.current = null;
    },
  });
  const busy = status.isFetching || save.isPending;
  const canReview = status.isSuccess && status.data === 'none' && !busy && !save.isError;
  const refresh = async () => {
    setReviewing(false);
    const checked = await status.refetch({ cancelRefetch: false });
    if (checked.isSuccess) {
      save.reset();
      await client.invalidateQueries({ queryKey: ['campaign', campaignId, 'character'] });
    }
  };

  return <section aria-label="Ink material availability" className="space-y-2">
    <h4>Ink material availability</h4>
    <p>Record that appropriate raw materials are available to this character for one Ink project. This ruling does not confirm tool ownership, tool proficiency, or readiness to craft. It does not give supplies, spend coins, or start a project.</p>
    {status.isPending && <p role="status">Checking for an open Ink material ruling…</p>}
    {status.isError && <p role="alert">Ink material status is unavailable. No new ruling can be reviewed.</p>}
    {status.isSuccess && status.data === 'available' && <p role="status">An open ruling says materials are available for this character’s next Ink project.</p>}
    {status.isSuccess && status.data === 'not-available' && <p role="status">An open ruling says materials are not available. This control cannot replace it.</p>}
    {save.isSuccess && save.data === 'recorded' && <p role="status">Ink material ruling recorded. Nothing was spent or crafted.</p>}
    {save.isSuccess && save.data === 'changed' && <p role="status">Another Ink ruling is already open. No new ruling was submitted.</p>}
    {save.isError && <p role="alert">Delivery was not confirmed. Check saved status before reviewing another ruling.</p>}
    {!reviewing && <button type="button" className={button} disabled={busy} onClick={() => void refresh()}>Check saved Ink ruling</button>}
    {canReview && !reviewing && <button type="button" className={button} onClick={() => { save.reset(); setReviewing(true); }}>Review Ink material ruling</button>}
    {reviewing && <div className="space-y-2">
      <p>Confirm that raw materials are available now for this character’s next Ink project. This will be a private GM ruling.</p>
      <button type="button" className={button} disabled={!canReview} onClick={() => {
        if (!canReview || sending.current) return;
        const request = new AbortController();
        sending.current = request;
        save.mutate(request.signal);
      }}>Confirm Ink material ruling</button>
      <button type="button" className={button} disabled={save.isPending} onClick={() => setReviewing(false)}>Cancel Ink material ruling</button>
    </div>}
  </section>;
}
