import { useEffect, useRef, useState } from 'react';
import { apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const isID = (value: unknown): value is string => typeof value === 'string' &&
  /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(value) && value !== '00000000-0000-0000-0000-000000000000';
type Binding = { actor_id: string; location_id: string; vessel_revision: number };
type Scope = Binding & { vessel_id: string };
type Deckhand = { payment_id: string; npc_name: string; assignment_id?: string };
type Draft = { method: 'PUT' | 'DELETE'; hand: Deckhand };

function matches(candidate: Binding | null | undefined, scope: Scope) {
  return candidate?.actor_id === scope.actor_id && candidate.location_id === scope.location_id &&
    candidate.vessel_revision === scope.vessel_revision;
}

export function VesselDeckhandControl({ campaignId, scope, vesselName }: {
  campaignId: string; scope: Scope; vesselName: string;
}) {
  const [rows, setRows] = useState<Deckhand[]>();
  const [draft, setDraft] = useState<Draft>();
  const [observation, setObservation] = useState('');
  const [outcome, setOutcome] = useState('');
  const [busy, setBusy] = useState(false);
  const running = useRef<AbortController | undefined>(undefined);
  useEffect(() => () => running.current?.abort(), []);
  const base = buildCampaignPath(campaignId, 'transport', 'vessels', scope.vessel_id);
  const query = '?' + new URLSearchParams({ actor_id: scope.actor_id });

  async function read(signal: AbortSignal): Promise<Deckhand[] | undefined> {
    const options = { signal, cache: 'no-store' as const };
    const berth = await apiFetch<{ vessel_id?: string; actor_id?: string; current_scene_id?: string; vessel_revision?: number;
      binding: Binding | null }>(base + '/berth-location' + query, options);
    if (berth.vessel_id !== scope.vessel_id || berth.actor_id !== scope.actor_id ||
      berth.current_scene_id !== scope.location_id || berth.vessel_revision !== scope.vessel_revision ||
      !matches(berth.binding, scope)) return undefined;
    const list = await apiFetch<{ scope: Scope | null; deckhands: Deckhand[] }>(base + '/deckhands' + query, options);
    if (list.scope?.vessel_id !== scope.vessel_id || !matches(list.scope, scope) || !Array.isArray(list.deckhands)) return undefined;
    const payments = new Set<string>();
    const assignments = new Set<string>();
    for (const hand of list.deckhands) {
      if (!isID(hand?.payment_id) || payments.has(hand.payment_id) || typeof hand.npc_name !== 'string' || !hand.npc_name.trim() ||
        (hand.assignment_id !== undefined && (!isID(hand.assignment_id) || assignments.has(hand.assignment_id)))) return undefined;
      payments.add(hand.payment_id);
      if (hand.assignment_id) assignments.add(hand.assignment_id);
    }
    return list.deckhands;
  }

  async function run(reviewed?: Draft) {
    if (running.current) return;
    const request = new AbortController();
    running.current = request;
    setBusy(true);
    setDraft(undefined);
    setRows(undefined);
    setObservation('');
    setOutcome('');
    try {
      const fresh = await read(request.signal);
      if (request.signal.aborted) return;
      if (!fresh) {
        setObservation('No matching current berth scope was confirmed. Check the berth binding again.');
        return;
      }
      setRows(fresh);
      if (!reviewed) return;
      const exact = fresh.find(hand => hand.payment_id === reviewed.hand.payment_id &&
        hand.assignment_id === reviewed.hand.assignment_id && hand.npc_name === reviewed.hand.npc_name);
      if (!exact || (reviewed.method === 'DELETE') !== Boolean(exact.assignment_id)) {
        setOutcome('The reviewed deckhand choice changed. Nothing was sent.');
        return;
      }
      const event_id = crypto.randomUUID();
      const { actor_id, location_id, vessel_revision } = scope;
      let acknowledged = false;
      try {
        const result = await apiFetch<{ recorded: boolean }>(base + '/deckhands', {
          method: reviewed.method, body: { actor_id, location_id, vessel_revision, payment_id: exact.payment_id,
            event_id, assignment_id: exact.assignment_id ?? event_id },
          signal: request.signal, cache: 'no-store',
        });
        acknowledged = result.recorded === true;
      } catch {
        // Read back only. We never re-send an unacknowledged assignment or release.
      }
      const observed = await read(request.signal).catch(() => undefined);
      if (request.signal.aborted) return;
      setRows(observed);
      if (!observed) setObservation('No matching current berth scope was confirmed. Check the berth binding again.');
      setOutcome(acknowledged ? `The server acknowledged the reviewed ${reviewed.method === 'PUT' ? 'assignment' : 'release'}.`
        : 'Delivery was not confirmed. Current status does not say who changed an assignment. No retry was sent.');
    } catch {
      if (!request.signal.aborted) setObservation('Current paid deckhand choices could not be checked. Nothing was sent.');
    } finally {
      if (!request.signal.aborted) setBusy(false);
      running.current = undefined;
    }
  }

  return <section aria-label="Vessel deckhand assignments" className="my-3 space-y-2">
    <h5>Paid deckhand assignments for {vesselName}</h5>
    <p>Review current paid deckhand assignments for this berth. An assignment does not board a deckhand, establish occupancy, or make the vessel ready to travel.</p>
    <button className={button} type="button" disabled={busy} onClick={() => void run()}>Check paid deckhands</button>
    {busy && <p role="status">Checking current deckhand assignments…</p>}
    {observation && <p role="status">{observation}</p>}
    {outcome && <p role="status">{outcome}</p>}
    {!busy && rows?.length === 0 && <p role="status">No current eligible paid deckhand was shown for this berth.</p>}
    {!busy && !draft && !!rows?.length && <ul aria-label="Current paid deckhands" className="space-y-2">
      {rows.map(hand => <li key={hand.payment_id}>
        <p>{hand.npc_name} ({hand.payment_id.slice(-8)}): {hand.assignment_id ? 'current assignment recorded' : 'eligible for assignment'}</p>
        <button className={button} type="button"
          onClick={() => setDraft({ method: hand.assignment_id ? 'DELETE' : 'PUT', hand })}>
          {hand.assignment_id ? 'Review release' : 'Review assignment'} for {hand.npc_name} ({hand.payment_id.slice(-8)})
        </button>
      </li>)}
    </ul>}
    {draft && <div role="group" aria-label="Review exact deckhand change" className="space-y-2">
      <p>{draft.method === 'DELETE' ? 'Release the current assignment of' : 'Record an assignment for'} {draft.hand.npc_name} for {vesselName}, at this scene’s berth (vessel revision {scope.vessel_revision}).</p>
      <button className={button} type="button" onClick={() => void run(draft)}>{draft.method === 'DELETE' ? 'Confirm release' : 'Confirm assignment'}</button>
      <button className={button} type="button" onClick={() => setDraft(undefined)}>Cancel deckhand change</button>
    </div>}
  </section>;
}
