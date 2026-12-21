import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const coordinateLimit = 1_000_000;
const axis = ['East', 'North', 'Up'] as const;
type Floor = { id: string; plane: string; center_feet: [number, number, number]; permanent: boolean };
type Destination = { id: string; label: string };
type FloorScene = { actor_id: string; scene_id: string; actor_revision: string; campaign_calendar_known: boolean;
  floors: Floor[]; destinations?: Destination[] };
type Intent = 'survey' | 'placement' | 'study';
type Draft = { kind: Intent; revision: string; sceneId: string; body: Record<string, unknown>; summary: string; destination?: Destination };

const destinationID = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
function namedDestinations(scene: FloorScene | undefined, known: string[]): Destination[] {
  if (!Array.isArray(scene?.destinations)) return [];
  const rows = scene.destinations;
  if (rows.some(d => !d || typeof d.id !== 'string' || !destinationID.test(d.id) ||
    d.id === '00000000-0000-0000-0000-000000000000' || typeof d.label !== 'string' || !d.label.trim()) ||
    new Set(rows.map(d => d.id)).size !== rows.length) return [];
  // A repeated display label cannot distinguish exact addresses. Never
  // substitute order or disclose UUIDs to make an ambiguous label selectable.
  return rows.filter(d => known.includes(d.id) &&
    rows.filter(other => other.label.trim().toLowerCase() === d.label.trim().toLowerCase()).length === 1);
}

function floorName(floor: Floor, index: number) {
  return `Floor ${index + 1} · ${floor.plane} (${floor.center_feet.join(', ')} ft)`;
}

function refusal(error: unknown) {
  if (error instanceof APIError) {
    if (error.status === 409) return 'Circle facts changed or this floor already exists. Refresh and review before confirming again.';
    if (error.status === 403 || error.status === 404) return 'This character’s Circle ruling is unavailable to you.';
    if (error.status === 422 || error.status === 400) return 'The Circle ruling was not accepted. Check the surveyed ground, range, plane and campaign day.';
  }
  return 'Delivery was not confirmed. Refresh the recorded Circle floors before trying again.';
}

export function CircleFloorControl({ campaignId, actorId, knownAddresses }: {
  campaignId: string;
  actorId: string;
  knownAddresses: string[];
}) {
  const client = useQueryClient();
  const [draft, setDraft] = useState<Draft>();
  const [attest, setAttest] = useState(false);
  const sending = useRef(false);
  const placement = useRef<AbortController | undefined>(undefined);
  useEffect(() => () => placement.current?.abort(), []);
  const path = buildCampaignPath(campaignId, 'character', 'teleportation-circle');
  const readScene = (signal?: AbortSignal) => apiFetch<FloorScene>(path + '/floors?actor_id=' + encodeURIComponent(actorId), { cache: 'no-store', signal });
  const scene = useQuery({
    queryKey: ['campaign', campaignId, 'circle-floors', actorId],
    queryFn: () => readScene(),
    retry: false, gcTime: 0,
  });
  const save = useMutation({
    mutationFn: async (d: Draft) => {
      if (d.kind === 'placement') {
        const request = new AbortController();
        placement.current = request;
        const latest = await readScene(request.signal).catch(() => undefined);
        if (request.signal.aborted || !latest || latest.actor_id !== actorId || latest.scene_id !== d.sceneId || latest.actor_revision !== d.revision ||
          !latest.campaign_calendar_known || !namedDestinations(latest, knownAddresses).some(
            current => current.id === d.destination?.id && current.label === d.destination.label)) return 'not-sent';
      }
      await (d.kind === 'survey' ? apiFetchVoid(path + '/floors', { method: 'POST', body: d.body })
        : apiFetchVoid(path, { method: 'PUT', body: d.body, ...(d.kind === 'placement' && { signal: placement.current?.signal }) }));
      return 'recorded';
    },
    retry: false,
    onSettled: async () => {
      placement.current = undefined;
      sending.current = false;
      setDraft(undefined);
      await client.invalidateQueries({ queryKey: ['campaign', campaignId] });
    },
  });
  const facts = scene.isSuccess && scene.data?.actor_id === actorId && scene.data.scene_id &&
    scene.data.actor_revision && Array.isArray(scene.data.floors) ? scene.data : undefined;
  const floors = (facts?.floors ?? []).filter(floor => floor.id && floor.plane &&
    floor.center_feet?.length === 3 && floor.center_feet.every(Number.isSafeInteger));
  const studyFloors = floors.filter(floor => floor.permanent && !knownAddresses.includes(floor.id));
  const addressed = knownAddresses.length >= 2;
  const destinations = namedDestinations(facts, knownAddresses);
  const busy = scene.isFetching || save.isPending;
  const review = (kind: Intent) => (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!facts?.campaign_calendar_known || busy) return;
    const values = new FormData(event.currentTarget);
    const read = (key: string) => String(values.get(key) ?? '');
    const revision = facts.actor_revision;
    const sceneId = facts.scene_id;
    if (kind === 'survey') {
      const plane = read('plane');
      const coordinates = axis.map(label => read(label));
      const center = coordinates.map(Number);
      const sigil = attest ? read('private-sigil') : '';
      if (!plane || plane.trim() !== plane || plane.length > 80 ||
          !coordinates.every(Boolean) || !center.every(n => Number.isSafeInteger(n) && Math.abs(n) <= coordinateLimit) ||
          !values.has('solid-ground') || (attest && (!sigil || sigil.length > 120 || sigil.trim() !== sigil))) return;
      setDraft({ kind, revision, sceneId, body: {
        actor_id: actorId, actor_revision: revision,
        floor: { scene_id: sceneId, plane, center_feet: center, solid_ground: true, radius_feet: 5,
          ...(sigil && { preexisting_sigil: sigil }) },
      }, summary: attest ? 'Record this independently surveyed, already permanent circle. This does not create a new circle.'
        : 'Record this verified solid-ground floor for later casts. This does not cast the spell or advance the day.' });
    } else if (kind === 'placement') {
      const floor = floors.find(f => f.id === read('origin'));
      const destination = destinations.find(d => d.id === read('destination'));
      const distance = Number(read('distance'));
      if (!addressed || !floor || !destination || !read('distance') ||
          !Number.isSafeInteger(distance) || distance < 0 || distance > 10 || !values.has('placing-ground')) return;
      setDraft({ kind, revision, sceneId, destination, body: { actor_id: actorId, ruling: { placement: {
        origin_floor_id: floor.id, actor_revision: revision, scene_id: sceneId, plane: floor.plane,
        distance_feet: distance, radius_feet: 5, ground: true, destination_id: destination.id,
      } } }, summary: 'Record the measured placement to ' + destination.label + '. This replaces any current Study observation. The caster still previews and confirms the paid cast separately.' });
    } else {
      const floor = studyFloors.find(f => f.id === read('study-floor'));
      if (!addressed || !floor) return;
      setDraft({ kind, revision, sceneId, body: { actor_id: actorId, ruling: { observed: { world_circle_id: floor.id } } },
        summary: 'Record this currently observed permanent circle. This replaces any current casting placement. The caster must still confirm the separate one-minute Study.' });
    }
    save.reset();
  };

  return <section aria-label="Teleportation Circle floor rulings" className="my-3 space-y-2">
    <h4>Teleportation Circle floor rulings</h4>
    {scene.isPending && <p role="status">Loading this character’s Circle floor survey…</p>}
    {((scene.isError || scene.isSuccess) && !facts) && <p role="alert">Current Circle floor records are unavailable for this character.</p>}
    {facts && !facts.campaign_calendar_known && <p role="status">A known campaign day is required for these Circle rulings.</p>}
    {facts?.campaign_calendar_known && <>
      <p>GM only. This character can have only one current Circle ruling: casting placement or Study observation. Saving either replaces the other; a successful cast or Study uses up the ruling. Surveying a floor does not change the current ruling.</p>
      <p>Recording a ruling does not spend ink or a slot, advance the day, or open a portal.</p>
      {!addressed && <p role="status">This character’s two initial known circles must already be recorded before placing or studying here.</p>}
      {!draft && <>
        <form className="space-y-2" onSubmit={review('survey')}>
          <fieldset className="space-y-1" disabled={busy}>
            <legend>Survey verified solid ground</legend>
            <label>Floor plane<input className={field} required name="plane" maxLength={80} /></label>
            {axis.map(label => <label key={label}>{label} coordinate (feet)
              <input className={field} required name={label} type="number" min={-coordinateLimit} max={coordinateLimit} step={1} />
            </label>)}
            <label><input type="checkbox" required name="solid-ground" /> I verified a solid-ground circle with a 5-foot radius</label>
            <div><label><input type="checkbox" checked={attest} onChange={event => setAttest(event.target.checked)} /> This is an independently verified, already permanent circle</label></div>
            {attest && <label>Private verified sigil<input className={field} autoComplete="off" required name="private-sigil" maxLength={120} /></label>}
            <button className={button} type="submit">Review Circle floor survey</button>
          </fieldset>
        </form>
        {addressed && floors.length > 0 && !destinations.length && <p role="status">No unambiguous known destination names were confirmed for this character.</p>}
        {addressed && floors.length > 0 && destinations.length > 0 && <form className="space-y-2" onSubmit={review('placement')}>
          <fieldset className="space-y-1" disabled={busy}>
            <legend>Rule the current casting placement</legend>
            <label>Surveyed origin floor<select name="origin" className={field} required defaultValue=""><option value="" disabled>Choose the actual floor</option>
              {floors.map((floor, index) => <option value={floor.id} key={floor.id}>{floorName(floor, index)}</option>)}
            </select></label>
            <label>Known Circle destination<select name="destination" className={field} required defaultValue=""><option value="" disabled>Choose a known destination</option>
              {destinations.map(d => <option value={d.id} key={d.id}>{d.label}</option>)}
            </select></label>
            <p>Only this character’s confirmed known destinations are listed. Choose one on this floor’s plane.</p>
            <label>Verified distance from this actor (feet)<input className={field} name="distance" required type="number" min={0} max={10} step={1} /></label>
            <label><input type="checkbox" name="placing-ground" required /> I verified the actor’s distance and current placement on solid ground</label>
            <button className={button} type="submit">Review Circle placement</button>
          </fieldset>
        </form>}
        {addressed && studyFloors.length > 0 && <form className="space-y-2" onSubmit={review('study')}>
          <fieldset className="space-y-1" disabled={busy}>
            <legend>Rule a currently observed permanent circle</legend>
            <label>Permanent floor to study<select className={field} required defaultValue="" name="study-floor"><option value="" disabled>Choose an observed permanent floor</option>
              {studyFloors.map(floor => <option value={floor.id} key={floor.id}>{floorName(floor, floors.indexOf(floor))}</option>)}
            </select></label>
            <button className={button} type="submit">Review Circle Study ruling</button>
          </fieldset>
        </form>}
      </>}
    </>}
    {draft && <div className="space-y-2">
      <p>{draft.summary}</p>
      {facts?.actor_revision !== draft.revision || facts?.scene_id !== draft.sceneId ? <p role="alert">The actor’s position changed. Cancel and review again.</p> : null}
      <button className={button} type="button" disabled={busy || facts?.actor_revision !== draft.revision || facts?.scene_id !== draft.sceneId}
        onClick={() => { if (!sending.current) { sending.current = true; save.mutate(draft); } }}>Confirm Circle ruling</button>
      <button className={button} type="button" disabled={save.isPending} onClick={() => setDraft(undefined)}>Cancel Circle ruling</button>
    </div>}
    {save.isSuccess && save.data === 'not-sent' && <p role="alert">The exact named destination or current Circle scope could not be confirmed. No placement was sent. Review again.</p>}
    {save.isSuccess && save.data === 'recorded' && <p role="status">{save.variables.kind === 'placement' ? 'Casting placement recorded.' : save.variables.kind === 'study' ? 'Study observation recorded.' : 'Circle floor recorded.'} No spell or Study was confirmed.</p>}
    {save.isError && <p role="alert">{refusal(save.error)}</p>}
    {(scene.isError || save.isError) && <button className={button} type="button" disabled={busy}
      onClick={() => { save.reset(); void scene.refetch(); }}>Refresh Circle floor records</button>}
  </section>;
}
