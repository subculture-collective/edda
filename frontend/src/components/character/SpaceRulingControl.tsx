import { useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
type Ruling = { teleport: { distance_feet: number; foe_distance_feet: number | null } } | { large_room: boolean };

/** The GM's ruling on the space a Goliath's Cloud's Jaunt or Large Form needs. */
export function SpaceRulingControl({ campaignId, actorId, teleport, large }: { campaignId: string; actorId: string; teleport: boolean; large: boolean }) {
  const client = useQueryClient();
  const [draft, setDraft] = useState<{ body: Ruling; summary: string }>();
  const scene = useQuery({
    queryKey: ['campaign', campaignId, 'gm-scene', actorId],
    queryFn: () => apiFetch<{ actor_id: string; location_id: string | null }>(`${buildCampaignPath(campaignId, 'rulings', 'scene')}?actor_id=${encodeURIComponent(actorId)}`),
    retry: false, gcTime: 0,
  });
  const save = useMutation({
    mutationFn: (body: Ruling) => apiFetchVoid(buildCampaignPath(campaignId, 'rulings', 'space'), { method: 'PUT', body: { actor_id: actorId, location_id: scene.data?.location_id, ...body } }),
    retry: false,
    onSuccess: () => { setDraft(undefined); void client.invalidateQueries({ queryKey: ['campaign', campaignId] }); },
  });
  if (!scene.data?.location_id || scene.data.actor_id !== actorId) return null;
  const review = (body: Ruling, summary: string) => { save.reset(); setDraft({ body, summary }); };
  function reviewTeleport(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const distance = Number(form.get('distance'));
    const foe = form.get('foe') === '' ? null : Number(form.get('foe'));
    review({ teleport: { distance_feet: distance, foe_distance_feet: foe } },
      `A free space the character can see, ${distance} feet away${foe === null ? '' : ` and ${foe} feet from the foe`}.`);
  }
  return <section aria-label="Space ruling" className="my-3 space-y-2">
    {teleport && <form onSubmit={reviewTeleport} className="space-y-2">
      <h4>A space for Cloud’s Jaunt</h4>
      <label className="block">Distance to a free space the character can see (feet)<input className={field} name="distance" type="number" min={5} max={30} step={5} required /></label>
      <label className="block">That space’s distance from the foe (feet, needed in a fight)<input className={field} name="foe" type="number" min={0} max={1000} step={5} /></label>
      <button type="submit" className={button} disabled={save.isPending}>Review teleport space</button>
    </form>}
    {large && <div className="space-y-2">
      <h4>Room for Large Form</h4>
      <button type="button" className={button} disabled={save.isPending} onClick={() => review({ large_room: true }, 'The character has room to become Large where they stand.')}>There is room</button>
      <button type="button" className={button} disabled={save.isPending} onClick={() => review({ large_room: false }, 'The character doesn’t have room to become Large where they stand.')}>There isn’t room</button>
    </div>}
    {draft && <div>
      <p>{draft.summary}</p>
      <button type="button" className={button} disabled={save.isPending} onClick={() => save.mutate(draft.body)}>Confirm space ruling</button>
      <button type="button" className={button} disabled={save.isPending} onClick={() => setDraft(undefined)}>Cancel space ruling</button>
    </div>}
    {save.isSuccess && !draft && <p role="status">Ruling recorded. The player previews and confirms the trait separately.</p>}
    {save.isError && <p role="alert">{save.error instanceof APIError ? save.error.message : 'The ruling was not confirmed. Check the history before trying again.'}</p>}
  </section>;
}
