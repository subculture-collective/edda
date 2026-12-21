import { useRef, useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
type Entity = { id: string; name: string };
type Potion = Entity & { revision: string };
type Facts = { actor_id: string; location_id: string; potions: Potion[]; helpers: Entity[] };
type Draft = { potion: Potion; helper: Entity; location: string; distance: number };
export function PotionHelperControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [open, setOpen] = useState(false);
  return <div className="my-3">
    <button className={button} type="button" aria-expanded={open} onClick={() => setOpen(value => !value)}>
      Purchased Potion help for trusted TUI
    </button>
    {open && <PotionHelperForm campaignId={campaignId} actorId={actorId} />}
  </div>;
}

function PotionHelperForm({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const path = buildCampaignPath(campaignId, 'rulings', 'potion-helper');
  const [draft, setDraft] = useState<Draft>();
  const [recorded, setRecorded] = useState<Draft>();
  const sending = useRef(false);
  const facts = useQuery({
    queryKey: ['campaign', campaignId, 'potion-helper', actorId],
    queryFn: () => apiFetch<Facts>(path + '?actor_id=' + encodeURIComponent(actorId)),
    retry: false, gcTime: 0,
  });
  const save = useMutation({
    mutationFn: (choice: Draft) => apiFetchVoid(path, { method: 'POST', body: {
      actor_id: actorId, npc_id: choice.helper.id, item_id: choice.potion.id, location_id: choice.location,
      revision: choice.potion.revision, distance_feet: choice.distance, willing: true, conscious: true,
      clear_path: true, able_to_administer: true,
    } }),
    retry: false,
    onSuccess: (_, choice) => setRecorded(choice),
    onSettled: async () => {
      setDraft(undefined);
      await client.invalidateQueries({ queryKey: ['campaign', campaignId] });
      sending.current = false;
    },
  });
  const context = facts.isSuccess && facts.data.actor_id === actorId && facts.data.location_id &&
    Array.isArray(facts.data.potions) && Array.isArray(facts.data.helpers) ? facts.data : undefined;
  const potions = (context?.potions ?? []).filter(item => item.id && item.name && item.revision);
  const helpers = (context?.helpers ?? []).filter(helper => helper.id && helper.name);
  const busy = facts.isFetching || save.isPending;
  const available = (choice: Draft) => choice.location === context?.location_id &&
    potions.some(item => item.id === choice.potion.id && item.revision === choice.potion.revision) &&
    helpers.some(helper => helper.id === choice.helper.id);
  const review = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!context || busy) return;
    const form = new FormData(event.currentTarget);
    const potion = potions.find(item => item.id === form.get('potion'));
    const helper = helpers.find(npc => npc.id === form.get('helper'));
    const distanceText = form.get('distance');
    const distance = Number(distanceText);
    if (!potion || !helper || !distanceText || !Number.isSafeInteger(distance) || distance < 0 || distance > 5 ||
      !form.has('path') || !form.has('ready')) return;
    save.reset();
    setDraft({ potion, helper, location: context.location_id, distance });
  };
  const refusal = save.error instanceof APIError && save.error.status === 409
    ? 'The potion, helper or scene changed. Review the refreshed choices before trying again.'
    : save.error instanceof APIError && [400, 403, 404, 422].includes(save.error.status)
      ? 'The potion helper ruling could not be recorded for these choices.'
      : 'Delivery was not confirmed. Refresh the choices and review before trying again.';

  return <section aria-label="Potion helper ruling" className="my-3 space-y-2">
    <h4>Potion helper ruling</h4>
    {facts.isPending && <p role="status">Loading eligible purchased potions and disclosed helpers…</p>}
    {(facts.isError || (facts.isSuccess && !context)) && <p role="alert">Potion helper rulings are unavailable for this character right now.</p>}
    {context && (!potions.length || !helpers.length) && <p role="status">No eligible purchased potion and disclosed helper are available together in this scene.</p>}
    {context && potions.length > 0 && helpers.length > 0 && <>
      <p>Record a disclosed helper who can give this patient one purchased Potion of Healing outside an encounter. Recording a ruling does not use the potion or heal.</p>
      {!draft && <form onSubmit={review}>
        <fieldset disabled={busy} className="space-y-2">
          <legend>Choose an exact potion and helper</legend>
          <label>Purchased potion<select name="potion" className={field} required defaultValue=""><option value="" disabled>Choose a potion</option>
            {potions.map((item, i) => <option value={item.id} key={item.id}>{item.name} (copy {i + 1})</option>)}
          </select></label>
          <label>Potion helper<select name="helper" className={field} required defaultValue=""><option value="" disabled>Choose a helper</option>
            {helpers.map(npc => <option value={npc.id} key={npc.id}>{npc.name}</option>)}
          </select></label>
          <label>Verified distance from the patient (feet)<input name="distance" type="number" className={field} min={0} max={5} step={1} required /></label>
          <label><input name="path" type="checkbox" required /> I verified a clear path</label>
          <label><input name="ready" type="checkbox" required /> I verified the helper is willing, conscious and able to administer the potion</label>
          <button type="submit" className={button}>Review Potion helper ruling</button>
        </fieldset>
      </form>}
    </>}
    {draft && <div className="space-y-2">
      <p>Record {draft.helper.name} giving this copy of {draft.potion.name} from {draft.distance} feet with a clear path.</p>
      {!available(draft) && <p role="alert">The potion, helper or scene changed. Cancel and review again.</p>}
      <button type="button" className={button} disabled={busy || !available(draft)} onClick={() => {
        if (!sending.current) { sending.current = true; setRecorded(undefined); save.mutate(draft); }
      }}>Confirm Potion helper ruling</button>
      <button type="button" className={button} disabled={save.isPending} onClick={() => setDraft(undefined)}>Cancel Potion helper ruling</button>
    </div>}
    {recorded && available(recorded) && !draft && <>
      <p role="status">Ruling recorded. Nothing was spent. Use the trusted text client (TUI) to preview this exact potion and helper:</p>
      <p className="break-all"><code>/ally-aid potion {recorded.potion.id} {recorded.helper.id}</code></p>
      <p>Review the TUI preview, then enter <code>/confirm-ally-aid</code> to administer the potion. Purchased potions are not administered from the web character sheet.</p>
    </>}
    {recorded && context && !available(recorded) && <p role="status">The saved choice is no longer current. Review a fresh ruling.</p>}
    {save.isError && <p role="alert">{refusal}</p>}
    {facts.isError && <button type="button" className={button} disabled={busy} onClick={() => void facts.refetch()}>Refresh Potion helper choices</button>}
  </section>;
}
