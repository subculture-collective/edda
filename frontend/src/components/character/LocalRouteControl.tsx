import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block min-h-11 w-full rounded border border-pewter bg-midnight px-2';
const terrains = ['arctic', 'coastal', 'desert', 'forest', 'grassland', 'hill', 'mountain', 'swamp', 'underdark', 'urban'];
type View = { actor_id: string; location_id: string; name: string; revision: string; revealed: boolean; routed: boolean };
type Draft = { view: View; facts?: { profile: 'travel-route-v1'; distance_feet: number; terrain: string; good_road: boolean } };

export function LocalRouteControl({ campaign, actor, location }: { campaign: string; actor: string; location: string }) {
  const [open, setOpen] = useState(false);
  return <section aria-label="One-way local route" className="space-y-2">
    <button type="button" className={button} aria-expanded={open} onClick={() => setOpen(!open)}>One-way local route</button>
    {open && <LocalRouteForm key={campaign + ':' + actor + ':' + location} campaign={campaign} actor={actor} location={location} />}
  </section>;
}

function LocalRouteForm({ campaign, actor, location }: { campaign: string; actor: string; location: string }) {
  const client = useQueryClient();
  const path = buildCampaignPath(campaign, 'rulings', 'local-route');
  const [name, setName] = useState('');
  const [view, setView] = useState<View>();
  const [draft, setDraft] = useState<Draft>();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const inFlight = useRef<AbortController | null>(null);
  useEffect(() => () => inFlight.current?.abort(), []);

  async function read(exactName: string, signal: AbortSignal): Promise<View> {
    const query = new URLSearchParams({ actor_id: actor, name: exactName });
    const next = await apiFetch<View>(path + '?' + query, { cache: 'no-store', signal });
    signal.throwIfAborted();
    if (next?.actor_id !== actor || next?.location_id !== location || next.name !== exactName ||
        typeof next.revision !== 'string' || !/^[0-9a-f]{64}$/.test(next.revision) ||
        typeof next.revealed !== 'boolean' || typeof next.routed !== 'boolean' || (next.routed && !next.revealed)) throw new Error('Unavailable');
    return next;
  }

  async function run(work: (signal: AbortSignal) => Promise<void>) {
    if (inFlight.current) return;
    const controller = new AbortController();
    inFlight.current = controller;
    setBusy(true); setNotice('');
    try { await work(controller.signal); }
    finally {
      if (!controller.signal.aborted) setBusy(false);
      inFlight.current = null;
    }
  }

  function lookup(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!name || name.trim() !== name || /[\r\n]/.test(name)) return;
    void run(async signal => {
      setView(undefined);
      try { setView(await read(name, signal)); }
      catch { if (!signal.aborted) setNotice('No exact eligible destination could be reviewed from this scene.'); }
    });
  }

  function reviewRoute(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!view?.revealed || view.routed || busy || inFlight.current) return;
    const values = new FormData(event.currentTarget);
    const distance = values.get('distance');
    const terrain = values.get('terrain');
    const road = values.get('road');
    if (typeof distance !== 'string' || !/^\d+$/.test(distance) || !Number.isSafeInteger(Number(distance)) ||
        Number(distance) < 1 || typeof terrain !== 'string' || !terrains.includes(terrain) || (road !== 'yes' && road !== 'no')) return;
    setDraft({ view, facts: { profile: 'travel-route-v1', distance_feet: Number(distance), terrain, good_road: road === 'yes' } });
  }

  async function confirm(choice: Draft) {
    await run(async signal => {
      setDraft(undefined); setView(undefined);
      let submitted = false;
      try {
        const current = await read(choice.view.name, signal);
        if (current.revision !== choice.view.revision || current.revealed !== choice.view.revealed || current.routed !== choice.view.routed) {
          setNotice('The exact destination review changed. Nothing was submitted.');
          return;
        }
        submitted = true;
        await apiFetchVoid(path + (choice.facts ? '/connect' : '/reveal'), { method: 'PUT', signal, body: {
          actor_id: actor, location_id: location, name: choice.view.name, revision: current.revision,
          ...(choice.facts ? { facts: choice.facts } : {}),
        } });
        signal.throwIfAborted();
        setNotice(choice.facts ? 'One-way route approved. Preview Travel separately to choose a destination.' : 'Destination name revealed. Review the route separately.');
      } catch {
        if (signal.aborted) return;
        setNotice(submitted ? 'Delivery was not confirmed. The current route does not show which request was saved. Nothing was sent again.'
          : 'The exact destination could not be verified. Nothing was submitted.');
      } finally {
        if (submitted && !signal.aborted) {
          try { setView(await read(choice.view.name, signal)); } catch { /* No current view, and no write retry. */ }
          if (!signal.aborted) void client.invalidateQueries({ queryKey: ['campaign', campaign, 'local-route-availability'] });
        }
      }
    });
  }

  return <div className="space-y-2">
    <p>Enter one exact existing destination name. This does not list hidden places or start travel.</p>
    <form className="space-y-2" onSubmit={lookup}>
      <label className="block">Exact destination name<input className={field} maxLength={80} value={name} autoComplete="off" required disabled={busy || !!draft}
        onChange={event => { setName(event.target.value); setView(undefined); setNotice(''); }} /></label>
      <button className={button} type="submit" disabled={busy || !!draft}>Check exact destination</button>
    </form>
    {notice && <p role="status">{notice}</p>}
    {view && !busy && !draft && <>
      <p>{view.revealed ? 'Destination name is currently revealed.' : 'Destination name is not currently revealed.'} {view.routed && 'A one-way route is currently approved.'}</p>
      {!view.revealed && <button className={button} type="button" onClick={() => setDraft({ view })}>Review destination name reveal</button>}
      {view.revealed && !view.routed && <form className="space-y-2" onSubmit={reviewRoute}>
        <label className="block">Measured distance (feet)<input className={field} type="number" min={1} step={1} name="distance" required /></label>
        <label className="block">Terrain<select className={field} name="terrain" defaultValue="" required><option value="">Choose terrain</option>
          {terrains.map(terrain => <option key={terrain}>{terrain}</option>)}</select></label>
        <label className="block">Road<select className={field} name="road" aria-label="Road" defaultValue="" required><option value="">Choose road state</option>
          <option value="yes">Good road</option><option value="no">No good road</option></select></label>
        <button className={button} type="submit">Review one-way route</button>
      </form>}
    </>}
    {draft && !busy && <>
      <p>{draft.facts ? `Approve only the route from this scene to “${draft.view.name}”: ${draft.facts.distance_feet} feet, ${draft.facts.terrain}, ${draft.facts.good_road ? 'good road' : 'no good road'}. This does not move the character.`
        : `Share only the name “${draft.view.name}” with the players. This does not approve a route or start travel.`}</p>
      <button className={button} type="button" onClick={() => void confirm(draft)}>{draft.facts ? 'Confirm one-way route' : 'Confirm name reveal'}</button>
      <button className={button} type="button" onClick={() => setDraft(undefined)}>Cancel review</button>
    </>}
  </div>;
}
