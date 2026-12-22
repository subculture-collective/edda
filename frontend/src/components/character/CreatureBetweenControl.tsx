import { useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

interface Creature { id: string; name: string; foe: boolean; sizes: string[] }
interface Scene { actor_id: string; name: string; location_id: string | null; between_revision?: string; between_creatures?: Creature[] }
interface Ruling { actor_id: string; location_id: string; revision: string; creature_id: string | null; size?: string; foe_ids: string[] }

const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';

// The owner's ruling on which creature stands between a Halfling and its foes.
// The server offers it only on that Halfling's turn in a fight with others.
export function CreatureBetweenControl({ campaignId, actorId }: { readonly campaignId: string; readonly actorId: string }) {
  const client = useQueryClient();
  const [chosen, setChosen] = useState('');
  const [draft, setDraft] = useState<{ ruling: Ruling; summary: string }>();
  const scene = useQuery({
    queryKey: ['campaign', campaignId, 'gm-scene', actorId],
    queryFn: () => apiFetch<Scene>(buildCampaignPath(campaignId, 'rulings', 'scene') + '?' + new URLSearchParams({ actor_id: actorId }), { cache: 'no-store' }),
    retry: false, gcTime: 0,
  });
  const save = useMutation({
    mutationFn: (ruling: Ruling) => apiFetch<void>(buildCampaignPath(campaignId, 'rulings', 'creature-between'), { method: 'POST', body: ruling }),
    retry: false,
    onSettled: () => { setDraft(undefined); setChosen(''); void client.invalidateQueries({ queryKey: ['campaign', campaignId] }); },
  });
  if (!scene.data || scene.data.actor_id !== actorId || !scene.data.location_id || !scene.data.between_revision) return null;
  const { name, location_id, between_revision, between_creatures: creatures = [] } = scene.data;
  const creature = creatures.find(c => c.id === chosen);
  const review = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const base = { actor_id: actorId, location_id, revision: between_revision };
    save.reset();
    if (!creature) {
      setDraft({ ruling: { ...base, creature_id: null, foe_ids: [] }, summary: `No creature stands between ${name} and its foes.` });
      return;
    }
    const foes = creatures.filter(c => c.foe && c.id !== creature.id && data.getAll('foe').includes(c.id));
    if (!foes.length) return;
    const size = creature.sizes.length > 1 ? String(data.get('size')) : undefined;
    setDraft({
      ruling: { ...base, creature_id: creature.id, ...(size && { size }), foe_ids: foes.map(f => f.id) },
      summary: `${creature.name} (${size ?? creature.sizes[0]}), and nothing else, stands between ${name} and ${foes.map(f => f.name).join(', ')}.`,
    });
  };
  return <section aria-label="Creature in the way" className="my-3 space-y-2 text-sm">
    <h3 className="font-semibold">Creature in the way</h3>
    <p>Say which creature stands between {name} and its foes. A larger one lets {name} Hide behind it or move through its space. The ruling lasts until someone moves or falls, or the round ends.</p>
    {save.isSuccess && <p role="status">Ruling saved.</p>}
    {save.isError && <p role="alert">{save.error.message}</p>}
    {draft ? <div className="space-y-2">
      <p>{draft.summary}</p>
      <button type="button" className={button} disabled={save.isPending} onClick={() => save.mutate(draft.ruling)}>Confirm creature ruling</button>
      <button type="button" className={button} disabled={save.isPending} onClick={() => setDraft(undefined)}>Cancel creature ruling</button>
    </div> : <form className="space-y-2" onSubmit={review}>
      <label className="block">Creature between {name} and its foes
        <select className={field} value={chosen} onChange={e => setChosen(e.target.value)}>
          <option value="">No creature</option>
          {creatures.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
      </label>
      {creature && creature.sizes.length > 1 && <label className="block">Size of {creature.name}
        <select className={field} name="size" required>{creature.sizes.map(size => <option key={size} value={size}>{size}</option>)}</select>
      </label>}
      {creature && <fieldset><legend>Foes behind {creature.name}</legend>
        {creatures.filter(c => c.foe && c.id !== creature.id).map(c => <label key={c.id} className="block min-h-11"><input type="checkbox" name="foe" value={c.id} /> {c.name}</label>)}
      </fieldset>}
      <button type="submit" className={button}>Review creature ruling</button>
    </form>}
  </section>;
}
