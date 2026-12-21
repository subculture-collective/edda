import { useRef, useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const covers = { none: 'No cover', half: 'Half cover', 'three-quarters': 'Three-quarters cover' } as const;
type Cover = keyof typeof covers;
type Recipient = { id: string; name: string; revision: string };
type FactSet = { location_id: string; recipients: Recipient[] };
type Draft = { recipient: Recipient; location: string; distance: number; cover: Cover };

function failure(error: unknown) {
  if (error instanceof APIError) {
    if (error.status === 409) return 'The scene or recipient changed. Review the refreshed choices before trying again.';
    if (error.status === 403 || error.status === 404) return 'This recipient ruling is no longer available.';
    if (error.status === 400 || error.status === 422) return 'The ruling was not accepted. Verify the distance, line of sight and cover.';
  }
  return 'Delivery was not confirmed. Preview Shield of Faith to check whether the recipient is available before trying again.';
}

export function FaithRecipientControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const [draft, setDraft] = useState<Draft>();
  const [reviewInvalidated, setReviewInvalidated] = useState(false);
  const sending = useRef(false);
  const path = buildCampaignPath(campaignId, 'rulings', 'faith-recipients');
  const facts = useQuery({
    queryKey: ['campaign', campaignId, 'faith-recipients', actorId],
    queryFn: () => apiFetch<FactSet>(path + '?actor_id=' + encodeURIComponent(actorId), { cache: 'no-store' }),
    retry: false, gcTime: 0,
  });
  const save = useMutation({
    mutationFn: (choice: Draft) => apiFetchVoid(path, {
      method: 'POST',
      body: { actor_id: actorId, npc_id: choice.recipient.id, location_id: choice.location,
        revision: choice.recipient.revision, distance_feet: choice.distance, line_of_sight: true, cover: choice.cover },
    }),
    retry: false,
    onSettled: async () => {
      setDraft(undefined);
      await client.invalidateQueries({ queryKey: ['campaign', campaignId] });
      sending.current = false;
    },
  });
  const scene = !facts.isFetching && facts.isSuccess && facts.data.location_id && Array.isArray(facts.data.recipients) ? facts.data : undefined;
  const options = (scene?.recipients ?? []).filter(npc => npc.id && npc.revision && npc.name);
  const busy = facts.isFetching || save.isPending;
  const matchingDraft = !!draft && scene?.location_id === draft.location &&
    options.some(npc => npc.id === draft.recipient.id && npc.revision === draft.recipient.revision && npc.name === draft.recipient.name);
  // An authoritative mismatch discards the review, even if a later fetch
  // returns the same NPC. Loading or failed responses only hide it.
  if (draft && scene && !matchingDraft && !save.isPending) {
    setDraft(undefined);
    setReviewInvalidated(true);
  }
  const review = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!scene || busy) return;
    const form = new FormData(event.currentTarget);
    const recipient = options.find(npc => npc.id === form.get('recipient'));
    const distanceText = form.get('distance');
    const distance = Number(distanceText);
    const cover = form.get('cover');
    if (!recipient || !distanceText || !Number.isSafeInteger(distance) || distance < 0 || distance > 60 ||
      !form.has('visible') || typeof cover !== 'string' || !Object.hasOwn(covers, cover)) return;
    save.reset();
    setReviewInvalidated(false);
    setDraft({ recipient, location: scene.location_id, distance, cover: cover as Cover });
  };

  return <section aria-label="Shield of Faith recipient ruling" className="my-3 space-y-2">
    <h4>Shield of Faith recipient ruling</h4>
    {(facts.isPending || facts.isFetching) && <p role="status">Loading disclosed creatures in this character’s scene…</p>}
    {(facts.isError || (!facts.isFetching && facts.isSuccess && !scene)) && <p role="alert">Recipient rulings are unavailable for this character right now.</p>}
    {reviewInvalidated && <p role="alert">The scene or recipient changed. Review the current choices again.</p>}
    {scene && options.length === 0 && <p role="status">No disclosed creatures are available to rule on in this scene.</p>}
    {scene && options.length > 0 && <>
      <p>Casting on yourself still works without a ruling. Outside an active encounter, you can cast on a disclosed NPC. Record what this Cleric can see in the current scene. The creature then appears in the spell’s target chooser. A ruling does not cast the spell or spend a slot.</p>
      {!draft && <form onSubmit={review}>
        <fieldset disabled={busy} className="space-y-2">
          <legend>Choose a disclosed creature</legend>
          <label>Faith recipient<select name="recipient" className={field} required defaultValue="">
            <option value="" disabled>Choose a creature</option>
            {options.map(npc => <option value={npc.id} key={npc.id}>{npc.name}</option>)}
          </select></label>
          <label>Verified distance to the creature (feet)<input name="distance" type="number" className={field} min={0} max={60} step={1} required /></label>
          <label><input name="visible" type="checkbox" required /> I verified the Cleric has line of sight to this creature</label>
          <label>Verified cover<select name="cover" className={field} required defaultValue="">
            <option value="" disabled>Choose cover</option>
            {Object.entries(covers).map(([id, label]) => <option value={id} key={id}>{label}</option>)}
          </select></label>
          <button type="submit" className={button}>Review Faith recipient ruling</button>
        </fieldset>
      </form>}
    </>}
    {draft && <div className="space-y-2">
      {matchingDraft && <p>Record {draft.recipient.name} at {draft.distance} feet, in sight, with {covers[draft.cover].toLowerCase()}.</p>}
      <button type="button" className={button} disabled={busy || !matchingDraft} onClick={() => {
        if (!sending.current) { sending.current = true; save.mutate(draft); }
      }}>Confirm Faith recipient ruling</button>
      <button type="button" className={button} disabled={save.isPending} onClick={() => setDraft(undefined)}>Cancel Faith recipient ruling</button>
    </div>}
    {save.isSuccess && <p role="status">Ruling recorded. Preview Shield of Faith in Character action to choose this creature and confirm the cast separately.</p>}
    {save.isError && <p role="alert">{failure(save.error)}</p>}
    <button type="button" className={button} disabled={busy} onClick={() => void facts.refetch()}>Refresh Faith recipient choices</button>
  </section>;
}
