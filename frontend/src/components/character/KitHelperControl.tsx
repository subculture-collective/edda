import { useRef, useState, type FormEvent } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { APIError, apiFetch, apiFetchVoid } from '../../api/client';
import { getCampaignCharacter } from '../../api/characters';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const isID = (value: unknown): value is string => typeof value === 'string' &&
  /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(value) && value !== '00000000-0000-0000-0000-000000000000';
type Entity = { id: string; name: string };
type Kit = Entity & { revision: string };
type Facts = { actor_id: string; location_id: string; kits: Kit[]; helpers: Entity[] };
type Draft = { kit: Kit; helper: Entity; location: string; distance: number };

export function KitHelperControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [open, setOpen] = useState(false);
  const character = useQuery({
    queryKey: ['campaign', campaignId, 'character'],
    queryFn: () => getCampaignCharacter(campaignId),
    enabled: open, refetchOnWindowFocus: 'always',
  });
  const location = character.isSuccess && character.data.id === actorId && isID(character.data.current_location_id)
    ? character.data.current_location_id : undefined;
  return <div className="my-3">
    <button className={button} type="button" aria-expanded={open} onClick={() => setOpen(value => !value)}>
      Purchased Healer’s Kit helper
    </button>
    {open && <KitHelperForm key={campaignId + ':' + actorId + ':' + location} campaignId={campaignId} actorId={actorId} location={location}
      checkingLocation={character.isFetching} refreshLocation={character.refetch} />}
  </div>;
}

function KitHelperForm({ campaignId, actorId, location, checkingLocation, refreshLocation }: {
  campaignId: string; actorId: string; location?: string; checkingLocation: boolean;
  refreshLocation: () => Promise<unknown>;
}) {
  const path = buildCampaignPath(campaignId, 'rulings', 'healers-kit-helper');
  const [draft, setDraft] = useState<Draft>();
  const [recorded, setRecorded] = useState<Draft>();
  const sending = useRef(false);
  const facts = useQuery({
    queryKey: ['campaign', campaignId, 'kit-helper', actorId],
    queryFn: () => apiFetch<Facts>(path + '?' + new URLSearchParams({ actor_id: actorId }), { cache: 'no-store' }),
    retry: false, gcTime: 0, refetchOnMount: 'always',
  });
  const save = useMutation({
    mutationFn: (choice: Draft) => apiFetchVoid(path, { method: 'POST', body: {
      actor_id: actorId, npc_id: choice.helper.id, item_id: choice.kit.id, location_id: choice.location,
      revision: choice.kit.revision, distance_feet: choice.distance, willing: true, conscious: true,
      clear_path: true, able_to_use_kit: true,
    } }),
    retry: false,
    onSuccess: (_, choice) => setRecorded(choice),
    onSettled: async () => {
      setDraft(undefined);
      try { await Promise.all([facts.refetch(), refreshLocation()]); }
      finally { sending.current = false; }
    },
  });

  const context = facts.isSuccess && facts.data?.actor_id === actorId && isID(facts.data.location_id) && facts.data.location_id === location &&
    Array.isArray(facts.data.kits) && Array.isArray(facts.data.helpers) ? facts.data : undefined;
  const kits = (context?.kits ?? []).filter(item => isID(item?.id) && item.name === 'Healer’s Kit' && /^kit-helper-v1:[a-f0-9]{64}$/.test(item.revision));
  const helpers = (context?.helpers ?? []).filter(helper => isID(helper?.id) && typeof helper.name === 'string' && helper.name.trim());
  const busy = checkingLocation || facts.isFetching || save.isPending;
  const available = (choice: Draft) => choice.location === context?.location_id &&
    kits.some(item => item.id === choice.kit.id && item.revision === choice.kit.revision) &&
    helpers.some(helper => helper.id === choice.helper.id);

  function review(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!context || busy) return;
    const form = new FormData(event.currentTarget);
    const kit = kits.find(item => item.id === form.get('kit'));
    const helper = helpers.find(npc => npc.id === form.get('helper'));
    const distanceText = form.get('distance');
    const distance = Number(distanceText);
    if (!kit || !helper || !distanceText || !Number.isSafeInteger(distance) || distance < 0 || distance > 5 ||
      !form.has('path') || !form.has('consent')) return;
    save.reset();
    setRecorded(undefined);
    setDraft({ kit, helper, location: context.location_id, distance });
  }

  const refusal = save.error instanceof APIError && save.error.status === 409
    ? 'The Kit, helper or scene changed. Review the refreshed choices before trying again.'
    : save.error instanceof APIError && [400, 401, 403, 404, 422].includes(save.error.status)
      ? 'The Kit helper ruling could not be recorded for these choices.'
      : 'Delivery was not confirmed. Review the refreshed choices before trying again.';

  return <section aria-label="Healer’s Kit helper ruling" className="my-3 space-y-2">
    <h4>Healer’s Kit helper ruling</h4>
    {facts.isPending && <p role="status">Loading eligible purchased Kits and disclosed helpers…</p>}
    {(facts.isError || (facts.isSuccess && !context)) && <p role="alert">Healer’s Kit helper rulings are unavailable for this character right now.</p>}
    {context && (!kits.length || !helpers.length) && <p role="status">No eligible purchased Kit and disclosed helper are available together in this scene.</p>}
    {context && kits.length > 0 && helpers.length > 0 && !draft && <>
      <p>Authorize one disclosed helper to use this patient’s exact purchased Kit outside an encounter. Recording the ruling does not spend a use or stabilize the patient.</p>
      <form onSubmit={review}>
        <fieldset disabled={busy} className="space-y-2">
          <legend>Choose an exact purchased Kit and helper</legend>
          <label>Purchased Healer’s Kit<select name="kit" className={field} required defaultValue="">
            <option value="" disabled>Choose a Kit</option>
            {kits.map(kit => <option value={kit.id} key={kit.id}>{kit.name} ({kit.id.slice(-8)})</option>)}
          </select></label>
          <label>Healer’s Kit helper<select name="helper" className={field} required defaultValue="">
            <option value="" disabled>Choose a helper</option>
            {helpers.map(helper => <option value={helper.id} key={helper.id}>{helper.name}</option>)}
          </select></label>
          <label>Verified distance from the patient (feet)<input name="distance" type="number" className={field} min={0} max={5} step={1} required /></label>
          <label><input name="path" type="checkbox" required /> I verified a clear path</label>
          <label><input name="consent" type="checkbox" required /> I verified the helper is willing, conscious and able to use this exact Kit on this patient</label>
          <button className={button} type="submit">Review Kit helper ruling</button>
        </fieldset>
      </form>
    </>}
    {draft && <div role="group" aria-label="Review exact Kit helper ruling" className="space-y-2">
      <p>Authorize {draft.helper.name} to use this patient’s Healer’s Kit ({draft.kit.id.slice(-8)}) from {draft.distance} feet. This does not authorize other kinds of aid.</p>
      {!available(draft) && <p role="alert">The Kit, helper or scene changed. Cancel and review again.</p>}
      <button className={button} type="button" disabled={busy || !available(draft)} onClick={() => {
        if (!sending.current) { sending.current = true; setRecorded(undefined); save.mutate(draft); }
      }}>Confirm Kit helper ruling</button>
      <button className={button} type="button" disabled={save.isPending} onClick={() => setDraft(undefined)}>Cancel Kit helper ruling</button>
    </div>}
    {recorded && !draft && !busy && available(recorded) && <div className="space-y-2">
      <p role="status">Kit helper ruling recorded. No use was spent. This Web control records permission only; it does not administer aid.</p>
      <label>Terminal command for this Kit and helper
        <input className={field} readOnly onFocus={event => event.currentTarget.select()}
          value={`/as ${actorId} /purchased-healers-kit ${recorded.kit.id} ${recorded.helper.id}`} />
      </label>
      <p>In the trusted terminal, run this command to review the action. Then use <code>/confirm-purchased-healers-kit</code> to apply it or <code>/cancel-purchased-healers-kit</code> to cancel.</p>
    </div>}
    {recorded && !draft && !busy && !available(recorded) && <p role="status">The recorded Kit helper choice is no longer current. Review the refreshed choices before using aid.</p>}
    {save.isError && <p role="alert">{refusal}</p>}
    {(recorded || facts.isError) && <button className={button} type="button" disabled={busy}
      onClick={() => { void Promise.all([facts.refetch(), refreshLocation()]); }}>Refresh Kit helper choices</button>}
  </section>;
}
