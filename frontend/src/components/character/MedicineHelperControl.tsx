import { useRef, useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
type Helper = { id: string; name: string; revision: string };
type FactSet = { location_id: string; helpers: Helper[] };
type Draft = { helper: Helper; location: string; distance: number };

function failure(error: unknown) {
  if (error instanceof APIError) {
    if (error.status === 409) return 'The scene or helper changed. Review the refreshed choices before trying again.';
    if (error.status === 403 || error.status === 404) return 'This helper ruling is no longer available.';
    if (error.status === 400 || error.status === 422) return 'The ruling was not accepted. Verify that the willing, conscious Priest Acolyte has a clear path within 5 feet.';
  }
  return 'Delivery was not confirmed. Preview Medicine to check whether the helper is available before trying again.';
}

export function MedicineHelperControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const [draft, setDraft] = useState<Draft>();
  const sending = useRef(false);
  const path = buildCampaignPath(campaignId, 'rulings', 'medicine-helper');
  const facts = useQuery({
    queryKey: ['campaign', campaignId, 'medicine-helper', actorId],
    queryFn: () => apiFetch<FactSet>(path + '?actor_id=' + encodeURIComponent(actorId)),
    retry: false, gcTime: 0,
  });
  const save = useMutation({
    mutationFn: (choice: Draft) => apiFetchVoid(path, {
      method: 'POST',
      body: { actor_id: actorId, npc_id: choice.helper.id, location_id: choice.location,
        revision: choice.helper.revision, distance_feet: choice.distance, line_of_sight: true, cover: 'none', conscious: true, willing: true },
    }),
    retry: false,
    onSettled: async () => {
      setDraft(undefined);
      await client.invalidateQueries({ queryKey: ['campaign', campaignId] });
      sending.current = false;
    },
  });
  const scene = facts.isSuccess && facts.data.location_id && Array.isArray(facts.data.helpers) ? facts.data : undefined;
  const options = (scene?.helpers ?? []).filter(npc => npc.id && npc.revision && npc.name);
  const busy = facts.isFetching || save.isPending;
  const stale = !!draft && (scene?.location_id !== draft.location ||
    !options.some(npc => npc.id === draft.helper.id && npc.revision === draft.helper.revision));
  const review = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!scene || busy) return;
    const form = new FormData(event.currentTarget);
    const helper = options.find(npc => npc.id === form.get('helper'));
    const distanceText = form.get('distance');
    const distance = Number(distanceText);
    if (!helper || !distanceText || !Number.isSafeInteger(distance) || distance < 0 || distance > 5 ||
      !form.has('path') || !form.has('ready')) return;
    save.reset();
    setDraft({ helper, location: scene.location_id, distance });
  };

  return <section aria-label="Medicine helper ruling" className="my-3 space-y-2">
    <h4>Medicine helper ruling</h4>
    {facts.isPending && <p role="status">Loading disclosed potential helpers in this character’s scene…</p>}
    {(facts.isError || (facts.isSuccess && !scene)) && <p role="alert">Medicine helper rulings are unavailable for this character right now.</p>}
    {scene && options.length === 0 && <p role="status">No disclosed helpers are available to rule on in this scene.</p>}
    {scene && options.length > 0 && <>
      <p>Outside an active encounter, verify a willing, conscious Priest Acolyte in this scene. Recording the helper does not roll Medicine or stabilize you. You still choose the helper and confirm Medicine under Character action.</p>
      {!draft && <form onSubmit={review}>
        <fieldset disabled={busy} className="space-y-2">
          <legend>Choose a disclosed helper</legend>
          <label>Medicine helper<select name="helper" className={field} required defaultValue="">
            <option value="" disabled>Choose a helper</option>
            {options.map(npc => <option value={npc.id} key={npc.id}>{npc.name}</option>)}
          </select></label>
          <label>Verified distance from the patient (feet)<input name="distance" type="number" className={field} min={0} max={5} step={1} required /></label>
          <label><input name="path" type="checkbox" required /> I verified line of sight and a clear path with no cover</label>
          <label><input name="ready" type="checkbox" required /> I verified this is a conscious, willing Priest Acolyte</label>
          <button type="submit" className={button}>Review Medicine helper ruling</button>
        </fieldset>
      </form>}
    </>}
    {draft && <div className="space-y-2">
      <p>Record {draft.helper.name} as a willing, conscious Priest Acolyte at {draft.distance} feet with a clear path.</p>
      {stale && <p role="alert">The scene or helper changed. Cancel and review again.</p>}
      <button type="button" className={button} disabled={busy || stale} onClick={() => {
        if (!sending.current) { sending.current = true; save.mutate(draft); }
      }}>Confirm Medicine helper ruling</button>
      <button type="button" className={button} disabled={save.isPending} onClick={() => setDraft(undefined)}>Cancel Medicine helper ruling</button>
    </div>}
    {save.isSuccess && <p role="status">Helper recorded. Preview “An ally tries to stabilize you” in Character action and confirm Medicine separately.</p>}
    {save.isError && <p role="alert">{failure(save.error)}</p>}
    {facts.isError && <button type="button" className={button} disabled={busy} onClick={() => void facts.refetch()}>Refresh Medicine helper choices</button>}
  </section>;
}
