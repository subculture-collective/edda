import { useState, useRef, type FormEvent } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

interface Contact { token: string; label: string; distance_feet: number }
type Draft = { npc_id: string; distance_feet: number } | { revoke: string };
const btn = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block min-h-11 w-full rounded border border-pewter bg-midnight px-2';
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

// Explicit owner-only controls; no shared history or NPC directory is read.
export function PrivateHearingContacts(props: { campaign: string; actor: string; location: string }) {
  const [open, setOpen] = useState(false);
  return <section aria-label="Private hearing contacts" className="my-3 space-y-2">
    <button type="button" className={btn} aria-expanded={open} onClick={() => setOpen(!open)}>Private hearing contacts</button>
    {open && <ContactForm {...props} />}
  </section>;
}

function ContactForm({ campaign, actor, location }: { campaign: string; actor: string; location: string }) {
  const queryClient = useQueryClient();
  const key = ['campaign', campaign, 'private-hearing', actor, location];
  const path = (...segments: string[]) => buildCampaignPath(campaign, ...segments);
  const listener = '?listener_id=' + encodeURIComponent(actor);
  const contacts = useQuery({
    queryKey: key,
    queryFn: () => apiFetch<Contact[]>(path('character', 'hearing-contacts') + listener, { cache: 'no-store' }),
    gcTime: 0, retry: false,
  });
  const [draft, setDraft] = useState<Draft>();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const sending = useRef(false);
  function review(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const npc = String(data.get('npc') ?? '').trim();
    const distance = Number(data.get('distance'));
    if (!uuid.test(npc) || !Number.isInteger(distance) || distance < 0 || distance > 60 || data.get('heard') !== 'on') {
      setNotice('An exact NPC identifier, distance and clear sound path are required.');
      return;
    }
    setNotice('');
    setDraft({ npc_id: npc, distance_feet: distance });
    event.currentTarget.reset();
  }
  async function confirm() {
    if (!draft || sending.current) return;
    sending.current = true; setBusy(true); setNotice('');
    try {
      if ('revoke' in draft) {
        await apiFetchVoid(path('rulings', 'hearing', draft.revoke) + listener, { method: 'DELETE' });
      } else {
        await apiFetch<{ token: string }>(path('rulings', 'hearing'), {
          method: 'POST', body: { listener_id: actor, location_id: location, npc_id: draft.npc_id, distance_feet: draft.distance_feet, clear_sound_path: true },
        });
      }
      setNotice('Private hearing ruling recorded.');
    } catch {
      setNotice('Delivery unconfirmed. Refresh the private contacts; no campaign history was written.');
    } finally {
      setDraft(undefined); setBusy(false); sending.current = false;
      void queryClient.invalidateQueries({ queryKey: key, exact: true });
    }
  }
  return <div className="space-y-2 text-sm">
    <p>These observations belong only to this listener and expire when the current facts change. This does not grant a spell target or reveal a creature's identity.</p>
    <button type="button" className={btn} disabled={busy || contacts.isFetching} onClick={() => void contacts.refetch()}>Refresh private contacts</button>
    {contacts.isError ? <p role="alert">Private contacts unavailable.</p> : contacts.isFetching ? <p role="status">Checking private contacts…</p> :
      contacts.data?.length ? <ul aria-label="Current private contacts" className="space-y-2">{contacts.data.map(c => <li key={c.token} className="wrap-anywhere">
        <p>{c.label}</p><p>Token: {c.token}</p>
        <button type="button" className={btn} disabled={busy || !!draft} onClick={() => { setNotice(''); setDraft({ revoke: c.token }); }}>Revoke contact</button>
      </li>)}</ul> : <p>No current private hearing contacts.</p>}
    {notice && <p role="status">{notice}</p>}
    {draft ? <div className="space-y-2"><p>{'revoke' in draft ? 'Revoke only this listener’s private contact.' : `Record an audible contact at ${draft.distance_feet} feet for this listener.`}</p>
      <p>No identity or ruling will be added to shared history.</p>
      <button type="button" className={btn} disabled={busy} onClick={() => void confirm()}>Confirm private hearing ruling</button>
      <button type="button" className={btn} disabled={busy} onClick={() => setDraft(undefined)}>Cancel private hearing ruling</button>
    </div> : <form onSubmit={review} className="space-y-2">
      <label className="block">GM creature identifier<input type="password" autoComplete="off" name="npc" className={field} required /></label>
      <label className="block">Audible distance in feet<input type="number" min={0} max={60} step={1} name="distance" className={field} required /></label>
      <label className="flex items-center gap-2"><input type="checkbox" name="heard" required /> This listener hears the creature through a clear sound path now.</label>
      <button type="submit" className={btn}>Review private hearing ruling</button>
    </form>}
  </div>;
}
