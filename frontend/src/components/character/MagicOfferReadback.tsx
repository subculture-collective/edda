import { useRef, useState } from 'react';
import { APIError, apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const item = {
  id: 'srd-5.2.1:content/items/potion-of-healing/variant/basic',
  label: 'Potion of Healing (basic)',
};
const idPattern = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
const isID = (value: unknown): value is string => typeof value === 'string' &&
  idPattern.test(value) && value !== '00000000-0000-0000-0000-000000000000';
const maxPriceCP = 1_000_000_000_000; // Mirrors srd521.MaxCoinPriceCP.
const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';

type Direction = 'sells' | 'buys';
type View =
  | { kind: 'unchecked' | 'checking' | 'stale' | 'unavailable' }
  | { kind: 'inactive'; location: string }
  | { kind: 'active'; id: string; location: string };

type Draft = { id: string; location: string; direction: Direction };
type CreationDraft = { location: string; direction: Direction; price: number };
type CreationResult = { kind: 'not-sent' | 'unconfirmed' } | { kind: 'acknowledged'; id: string };

export function MagicOfferReadback({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [open, setOpen] = useState(false);
  return <>
    <button type="button" aria-expanded={open} className={button} onClick={() => setOpen(value => !value)}>
      Check basic magic-item offer
    </button>
    {open && <OfferStatus campaignId={campaignId} actorId={actorId} />}
  </>;
}

function OfferStatus({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [direction, setDirection] = useState<Direction>('sells');
  const [view, setView] = useState<View>({ kind: 'unchecked' });
  const [draft, setDraft] = useState<Draft>();
  const [priceInput, setPriceInput] = useState('');
  const [creation, setCreation] = useState<CreationDraft>();
  const [created, setCreated] = useState<CreationResult>();
  const price = /^[0-9]+$/.test(priceInput) ? Number(priceInput) : 0;
  const validPrice = Number.isSafeInteger(price) && price > 0 && price <= maxPriceCP;
  const [withdrawal, setWithdrawal] = useState<'acknowledged' | 'unconfirmed'>();
  const running = useRef(false);
  const busy = view.kind === 'checking';
  const path = (...segments: string[]) => buildCampaignPath(campaignId, ...segments);

  const selection = (location: string, direction: Direction) => new URLSearchParams({
    actor_id: actorId, location_id: location, direction, identity: item.id,
  });

  async function read(selectedDirection: Direction, expectedLocation?: string): Promise<View> {
    try {
      // The guarded endpoint independently checks the actor and scene.
      const scene = await apiFetch<{ actor_id: string; location_id: string | null }>(
        path('rulings', 'scene') + '?' + new URLSearchParams({ actor_id: actorId }), { cache: 'no-store' });
      if (scene.actor_id !== actorId || !isID(scene.location_id) || (expectedLocation && scene.location_id !== expectedLocation)) {
        return { kind: 'stale' };
      }
      const current = await apiFetch<{ active: boolean; offer_id?: string }>(
        path('economy', 'magic-item-offer') + '?' + selection(scene.location_id, selectedDirection), { cache: 'no-store' });
      if (current.active === true && isID(current.offer_id)) return { kind: 'active', id: current.offer_id, location: scene.location_id };
      if (current.active === false && current.offer_id === undefined) return { kind: 'inactive', location: scene.location_id };
      return { kind: 'unavailable' };
    } catch (error) {
      return { kind: error instanceof APIError && error.status === 404 ? 'stale' : 'unavailable' };
    }
  }

  async function check() {
    if (running.current) return;
    running.current = true;
    setWithdrawal(undefined);
    setCreated(undefined);
    setCreation(undefined);
    setDraft(undefined);
    setView({ kind: 'checking' });
    try { setView(await read(direction)); }
    finally { running.current = false; }
  }

  async function withdraw() {
    if (running.current || !draft) return;
    running.current = true;
    const selected = draft;
    setCreated(undefined);
    setDraft(undefined);
    setView({ kind: 'checking' });
    setWithdrawal(undefined);
    try {
      try {
        await apiFetchVoid(path('economy', 'magic-item-offer', selected.id) + '?' + selection(selected.location, selected.direction),
          { method: 'DELETE', cache: 'no-store' });
        setWithdrawal('acknowledged');
      } catch {
        setWithdrawal('unconfirmed');
      }
      // Never submit a second DELETE, infer success from absence, or adopt a
      // replacement. If the actor moved, require a new explicit scene check.
      setView(await read(selected.direction, selected.location));
    } finally { running.current = false; }
  }

  async function create() {
    if (running.current || !creation) return;
    running.current = true;
    const selected = creation;
    setCreation(undefined);
    setCreated(undefined);
    setWithdrawal(undefined);
    setView({ kind: 'checking' });
    try {
      // Review is inert. Refresh the exact selection again immediately
      // before sending; an already-active or moved scene never gets a POST.
      // The native writer guards scene and duplicate offer under its lock.
      const fresh = await read(selected.direction, selected.location);
      if (fresh.kind !== 'inactive') {
        setCreated({ kind: 'not-sent' });
        setView(fresh);
        return;
      }
      try {
        const response = await apiFetch<{ offer_id: string }>(path('economy', 'magic-item-offer'), {
          method: 'POST', cache: 'no-store', body: {
            actor_id: actorId, location_id: selected.location, direction: selected.direction,
            identity: item.id, price_cp: selected.price,
          },
        });
        if (isID(response.offer_id)) {
          setCreated({ kind: 'acknowledged', id: response.offer_id });
          setPriceInput('');
        } else {
          setCreated({ kind: 'unconfirmed' });
        }
      } catch {
        setCreated({ kind: 'unconfirmed' });
      }
      // Recovery is a separate read. An existing offer does not establish
      // how it got there, its price, or that this submission created it.
      setView(await read(selected.direction, selected.location));
    } finally { running.current = false; }
  }

  return <section aria-label="Basic magic-item offer status" className="my-3 space-y-2">
    <p>Check the saved offer for {item.label} in this character’s current scene. Checking does not change the offer or tell you who created it.</p>
    <label>Offer direction
      <select className="block w-full min-h-11 rounded border border-pewter bg-midnight px-2" disabled={busy} value={direction}
        onChange={event => { setDirection(event.currentTarget.value === 'buys' ? 'buys' : 'sells'); setView({ kind: 'unchecked' }); setDraft(undefined); setWithdrawal(undefined); setCreation(undefined); setCreated(undefined); setPriceInput(''); }}>
        <option value="sells">Vendor sells to the character</option>
        <option value="buys">Vendor buys from the character</option>
      </select>
    </label>
    <button className={button} type="button" disabled={busy} onClick={() => void check()}>Check offer status</button>
    {created?.kind === 'acknowledged' && <p>Creation confirmed. Offer ID: <code className="break-all">{created.id}</code></p>}
    {created?.kind === 'unconfirmed' && <p role="alert">Creation was not confirmed. The current offer status does not identify who created a record or its price.</p>}
    {created?.kind === 'not-sent' && <p role="alert">Creation was not sent because the reviewed selection could not be confirmed inactive.</p>}
    {withdrawal === 'acknowledged'  && <p>Withdrawal confirmed for the reviewed offer.</p>}
    {withdrawal === 'unconfirmed' && <p role="alert">Withdrawal was not confirmed. A later status does not show what happened to that request.</p>}
    {view.kind === 'checking' && <p role="status">Checking the current scene and offer.</p>}
    {view.kind === 'active' && <>
      <p role="status">An open offer was found for this selection. Offer ID: <code className="break-all">{view.id}</code></p>
      {!draft && <button className={button} type="button" onClick={() => {
        setWithdrawal(undefined);
        setCreated(undefined);
        setDraft({ id: view.id, location: view.location, direction });
      }}>Review withdrawal</button>}
    </>}
    {draft && <div role="group" aria-label="Review exact offer withdrawal" className="space-y-2">
      <p>Withdraw this {item.label} offer where the vendor {draft.direction === 'sells' ? 'sells to' : 'buys from'} this character?</p>
      <p>Offer ID: <code className="break-all">{draft.id}</code></p>
      <button className={button} type="button" onClick={() => void withdraw()}>Confirm withdrawal</button>
      <button className={button} type="button" onClick={() => setDraft(undefined)}>Cancel withdrawal</button>
    </div>}
    {view.kind === 'inactive' && <>
      <p role="status">No open offer was found for this selection.</p>
      {!creation && <>
        <label>Price in Copper Pieces (CP)
          <input className="block w-full min-h-11 rounded border border-pewter bg-midnight px-2" inputMode="numeric"
            value={priceInput} onChange={event => setPriceInput(event.currentTarget.value)} />
        </label>
        <p>Enter a whole number from 1 to 1,000,000,000,000 CP. Creating an offer requires the campaign’s magic-item trade policy to be on.</p>
        <button className={button} type="button" disabled={!validPrice} onClick={() => {
          setCreated(undefined);
          setCreation({ location: view.location, direction, price });
        }}>Review new offer</button>
      </>}
    </>}
    {creation && <div role="group" aria-label="Review exact basic offer creation" className="space-y-2">
      <p>In the checked scene, the vendor {creation.direction === 'sells' ? 'sells' : 'buys'} {item.label} for {creation.price.toLocaleString('en-US')} CP.</p>
      <button className={button} type="button" onClick={() => void create()}>Confirm new offer</button>
      <button className={button} type="button" onClick={() => setCreation(undefined)}>Cancel new offer</button>
    </div>}
    {view.kind === 'stale' && <p role="alert">The current scene or owner selection is unavailable. Check again to refresh.</p>}
    {view.kind === 'unavailable' && <p role="alert">Offer status could not be checked.</p>}
  </section>;
}
