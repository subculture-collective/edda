import { VesselDeckhandControl } from './VesselDeckhandControl';
import { useEffect, useRef, useState } from 'react';
import { APIError, apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import type { SheetVessel } from '../../api/types';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const isID = (value: unknown): value is string => typeof value === 'string' &&
  /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(value) && value !== '00000000-0000-0000-0000-000000000000';

type Binding = { actor_id: string; location_id: string; vessel_revision: number };
type Readback = { vessel_id?: string; vessel_name?: string; actor_id?: string; current_scene_id?: string;
  vessel_revision?: number; binding: Binding | null };
type Scope = Binding & { vessel: string; name: string };
type View = { scope: Scope; bound: boolean };

export function VesselBerthControl({ campaignId, actorId, vessels }: {
  campaignId: string; actorId: string; vessels: readonly SheetVessel[];
}) {
  const eligible = vessels.filter(v => !v.party && isID(v.id) && !!v.name.trim() &&
    (v.berth === 'berthed' || v.berth === 'berthed-abundant'));
  if (!eligible.length || !isID(actorId)) return null;
  return <BerthForm key={campaignId + ':' + actorId + ':' + JSON.stringify(eligible.map(v => [v.id, v.name]))}
    campaignId={campaignId} actorId={actorId} vessels={eligible} />;
}

function sameScope(a: Scope, b: Scope) {
  return a.vessel === b.vessel && matchesBinding(a, b);
}

function matchesBinding(binding: Binding, scope: Scope) {
  return binding.actor_id === scope.actor_id && binding.location_id === scope.location_id &&
    binding.vessel_revision === scope.vessel_revision;
}

function BerthForm({ campaignId, actorId, vessels }: {
  campaignId: string; actorId: string; vessels: SheetVessel[];
}) {
  const [selected, setSelected] = useState('');
  const [view, setView] = useState<View>();
  const [draft, setDraft] = useState<Scope>();
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const running = useRef<AbortController | undefined>(undefined);
  useEffect(() => () => running.current?.abort(), []);

  const vessel = vessels.find(item => item.id === selected);
  const path = (...segments: string[]) => buildCampaignPath(campaignId, ...segments);
  const vesselPath = (id: string) => path('transport', 'vessels', id, 'berth-location');
  const actor = '?' + new URLSearchParams({ actor_id: actorId });

  async function read(chosen: SheetVessel, signal: AbortSignal): Promise<View | undefined> {
    const init = { cache: 'no-store' as const, signal };
    const scene = await apiFetch<{ actor_id: string; location_id: string | null }>(path('rulings', 'scene') + actor, init);
    if (scene.actor_id !== actorId || !isID(scene.location_id)) return undefined;
    const current = await apiFetch<Readback>(vesselPath(chosen.id) + actor, init);
    const revision = current.vessel_revision;
    if (current.vessel_id !== chosen.id || typeof current.vessel_name !== 'string' || !current.vessel_name.trim() || current.actor_id !== actorId ||
      current.current_scene_id !== scene.location_id || typeof revision !== 'number' ||
      !Number.isSafeInteger(revision) || revision < 1) return undefined;
    const scope = { vessel: chosen.id, name: current.vessel_name, actor_id: actorId, location_id: scene.location_id, vessel_revision: revision };
    if (current.binding === null) return { scope, bound: false };
    if (current.binding && matchesBinding(current.binding, scope)) return { scope, bound: true };
    return undefined;
  }

  async function run(chosen: SheetVessel, reviewed?: Scope) {
    if (running.current) return;
    const request = new AbortController();
    running.current = request;
    setBusy(true);
    setMessage('');
    setDraft(undefined);
    setView(undefined);
    try {
      const fresh = await read(chosen, request.signal);
      if (request.signal.aborted) return;
      if (!fresh) {
        setMessage('No current eligible vessel and actor scene were confirmed.');
        return;
      }
      setView(fresh);
      if (!reviewed) return;
      if (!sameScope(fresh.scope, reviewed) || fresh.bound) {
        setMessage('The vessel, scene or binding changed. Nothing was sent. Review the current status before trying again.');
        return;
      }
      const { actor_id, location_id, vessel_revision } = reviewed;
      let acknowledged = false;
      let refused = false;
      try {
        const result = await apiFetch<{ binding: Binding | null }>(vesselPath(reviewed.vessel), {
          method: 'PUT', body: { actor_id, location_id, vessel_revision }, signal: request.signal, cache: 'no-store',
        });
        acknowledged = !!result.binding && matchesBinding(result.binding, reviewed);
      } catch (error) {
        refused = error instanceof APIError && [400, 401, 403, 404, 409, 422].includes(error.status);
      }
      // After any attempted write, only read. An observed binding is current
      // state, not proof that an unacknowledged request saved it.
      const current = await read(chosen, request.signal).catch(() => undefined);
      if (request.signal.aborted) return;
      setView(current && sameScope(current.scope, reviewed) ? current : undefined);
      setMessage(acknowledged ? 'The server acknowledged the reviewed binding.'
        : refused ? 'The reviewed binding request was refused. No retry was sent.'
          : 'Delivery was not confirmed. The current status does not say who saved a binding. No retry was sent.');
    } catch {
      if (!request.signal.aborted) setMessage('Vessel berth status could not be checked. Nothing was sent.');
    } finally {
      if (!request.signal.aborted) setBusy(false);
      running.current = undefined;
    }
  }

  return <section aria-label="Vessel berth location" className="my-3 space-y-2">
    <h4>Vessel berth location</h4>
    <p>Record where an already-berthed vessel is berthed. This does not dock or board it, move it, or make it ready to travel.</p>
    <label>Individually owned vessel
      <select className="block min-h-11 w-full rounded border border-pewter bg-midnight px-2" value={selected} disabled={busy}
        onChange={event => { setSelected(event.target.value); setView(undefined); setDraft(undefined); setMessage(''); }}>
        <option value="" disabled>Choose a berthed vessel</option>
        {vessels.map(v => <option key={v.id} value={v.id}>{v.name} ({v.row}, {v.id.slice(-8)})</option>)}
      </select>
    </label>
    <button className={button} type="button" disabled={!vessel || busy} onClick={() => vessel && void run(vessel)}>Check berth binding</button>
    {busy && <p role="status">Checking vessel berth location…</p>}
    {message && <p role="status">{message}</p>}
    {view && !busy && <p role="status">{view.bound
      ? `${view.scope.name} has a current berth binding for the actor’s current scene at vessel revision ${view.scope.vessel_revision}.`
      : 'No current berth binding was confirmed for this scene.'}</p>}
    {view?.bound && !busy && <VesselDeckhandControl campaignId={campaignId} vesselName={view.scope.name}
      scope={{ vessel_id: view.scope.vessel, actor_id: view.scope.actor_id, location_id: view.scope.location_id, vessel_revision: view.scope.vessel_revision }} />}
    {view && !view.bound && !draft && !busy && <button className={button} type="button"
      onClick={() => setDraft(view.scope)}>Review berth binding</button>}
    {draft && <div role="group" aria-label="Review exact vessel berth binding" className="space-y-2">
      <p>Confirm that {draft.name} is already berthed at the actor’s current scene ({draft.location_id}, vessel revision {draft.vessel_revision}).</p>
      <button className={button} type="button" disabled={!vessel || busy} onClick={() => vessel && void run(vessel, draft)}>Confirm berth binding</button>
      <button className={button} type="button" onClick={() => setDraft(undefined)}>Cancel berth binding</button>
    </div>}
  </section>;
}
