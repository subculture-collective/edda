import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import type { ItemResponse } from '../../api/types';

const ordinaryBook = 'srd-5.2.1:content/items/book/variant/standard';
const uuid = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;
const topicPattern = /^[a-z][a-z0-9-]{0,47}$/;
const skills = ['arcana', 'history', 'nature', 'religion'] as const;
const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';

type Book = { id: string; name: string; receipt: string; canConsult: boolean };
type Draft = {
  book: Book; topic: string; skill: typeof skills[number]; dc: number;
  precondition: string; replaces: boolean;
};

function exactBooks(items: ItemResponse[], campaign: string, actor: string): Book[] {
  return items.flatMap(item => {
    if (item.campaign_id !== campaign || item.player_character_id !== actor || item.quantity !== 1 ||
      item.equipped || item.item_type !== 'misc' || item.rarity !== 'common' || !uuid.test(item.id)) return [];
    const props = item.properties;
    if (!props || props.srd521_item !== ordinaryBook ||
      Object.keys(props).some(key => key !== 'srd521_item' && key !== 'srd521_acquisition')) return [];
    const acquisition = props.srd521_acquisition;
    if (!acquisition || typeof acquisition !== 'object' || !('kind' in acquisition) || acquisition.kind !== 'purchase' ||
      !('receipt' in acquisition) || typeof acquisition.receipt !== 'string' || !uuid.test(acquisition.receipt) ||
      !('price_cp' in acquisition) || acquisition.price_cp !== 2500) return [];
    return [{ id: item.id, name: item.name || 'Book', receipt: acquisition.receipt, canConsult: item.can_consult === true }];
  });
}

function sameBook(a: Book, b: Book) {
  return a.id === b.id && a.name === b.name && a.receipt === b.receipt;
}

export function BookStudyControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [open, setOpen] = useState(false);
  return <div className="my-3">
    <button type="button" className={button} aria-expanded={open} onClick={() => setOpen(value => !value)}>
      Book Study ruling
    </button>
    {open && <BookStudyForm campaignId={campaignId} actorId={actorId} />}
  </div>;
}

function BookStudyForm({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const path = buildCampaignPath(campaignId, 'character', 'inventory');
  const reviewPath = buildCampaignPath(campaignId, 'character', 'book-study-review');
  const read = async (signal?: AbortSignal) =>
    exactBooks(await apiFetch<ItemResponse[]>(path, { cache: 'no-store', signal }), campaignId, actorId);

  const inventory = useQuery({
    queryKey: ['campaign', campaignId, 'book-study-ruling-inventory', actorId],
    queryFn: ({ signal }) => read(signal), retry: false, gcTime: 0,
  });
  const [draft, setDraft] = useState<Draft>();
  const [uncertain, setUncertain] = useState<Book>();
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const inFlight = useRef<AbortController | null>(null);
  useEffect(() => () => { inFlight.current?.abort(); }, []);
  const choices = inventory.isSuccess ? inventory.data : [];
  const blocked = busy || inventory.isFetching;
  const current = !!draft && choices.some(book => sameBook(book, draft.book));

  async function review(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (inFlight.current || blocked || uncertain) return;
    const fields = new FormData(event.currentTarget);
    const book = choices.find(item => item.id === fields.get('book'));
    const topic = String(fields.get('topic') ?? '');
    const skill = skills.find(candidate => candidate === fields.get('skill'));
    const dc = Number(fields.get('dc'));
    if (!book || !topicPattern.test(topic) || !skill || !Number.isInteger(dc) || dc < 1 || dc > 30 ||
      !fields.has('verified')) {
      setNotice('Use a lowercase topic with letters, numbers or hyphens, choose a skill and public DC, and verify the Book first.');
      return;
    }
    const controller = new AbortController();
    inFlight.current = controller;
    const { signal } = controller;
    setBusy(true);
    setNotice('');
    try {
      const query = new URLSearchParams({ actor_id: actorId, item_id: book.id });
      const checked = await apiFetch<{ precondition?: unknown; replaces?: unknown }>(
        `${reviewPath}?${query}`, { cache: 'no-store', signal },
      );
      signal.throwIfAborted();
      if (typeof checked?.precondition !== 'string' || !/^[A-Za-z0-9_-]{43}$/.test(checked.precondition) ||
          typeof checked.replaces !== 'boolean') throw new Error('Missing exact review');
      setDraft({ book, topic, skill, dc, precondition: checked.precondition, replaces: checked.replaces });
    } catch {
      if (!signal.aborted) setNotice('The exact Book ruling could not be reviewed. Nothing was submitted.');
    } finally {
      inFlight.current = null;
      if (!signal.aborted) setBusy(false);
    }
  }

  async function confirm(choice: Draft) {
    if (inFlight.current || !current || uncertain || blocked) return;
    const controller = new AbortController();
    inFlight.current = controller;
    const { signal } = controller;
    setBusy(true);
    let sent = false;
    try {
      const latest = await read(signal);
      signal.throwIfAborted();
      if (!latest.some(book => sameBook(book, choice.book))) {
        setNotice('The exact Book could not be verified. No ruling was submitted.');
        await inventory.refetch();
        return;
      }
      sent = true;
      await apiFetchVoid(reviewPath, { method: 'POST', signal, body: {
        actor_id: actorId, item_id: choice.book.id, subject: choice.topic, topic: choice.topic,
        skill: choice.skill, dc: choice.dc, accurate: true, nonfiction: true, precondition: choice.precondition,
      } });
      if (signal.aborted) return;
      setNotice('Book Study ruling recorded. No check was rolled. Use Consult book in inventory when the Book is carried and no encounter is active.');
      await client.invalidateQueries({ queryKey: ['campaign', campaignId] });
    } catch (error) {
      if (signal.aborted) return;
      if (sent && error instanceof APIError && error.status === 409) {
        setNotice('The Book Study review is no longer current. Review it again before submitting a ruling.');
      } else if (sent) {
        setUncertain(choice.book);
        setNotice('Delivery was not confirmed. Check campaign history and current Consult availability before considering a new ruling.');
      } else {
        setNotice('The exact Book could not be verified. No ruling was submitted.');
      }
    } finally {
      inFlight.current = null;
      if (!signal.aborted) {
        setDraft(undefined);
        setBusy(false);
      }
    }
  }

  async function checkConsult(book: Book) {
    if (inFlight.current) return;
    setBusy(true);
    try {
      const checked = await inventory.refetch({ cancelRefetch: false });
      if (!checked.isSuccess) {
        setNotice('Current Consult availability could not be checked. No write was retried.');
        return;
      }
      const exact = checked.data.find(item => sameBook(item, book));
      setNotice(exact?.canConsult
        ? 'Consult is currently offered for this Book. That does not confirm which ruling request was saved. No write was retried.'
        : 'Consult is not currently offered for this Book. That does not establish whether the ruling was recorded. No write was retried.');
    } finally {
      setBusy(false);
    }
  }

  return <section aria-label="Purchased Book Study ruling" className="space-y-2">
    <h4>Purchased Book Study ruling</h4>
    <p>Approve one matching Intelligence check after verifying an accurate nonfiction Book. The topic, skill and DC are public in campaign history. Review shows whether confirmation would replace a pending Book ruling for this character.</p>
    {inventory.isPending && <p role="status">Checking this character’s owned books…</p>}
    {inventory.isError && <p role="status">The owned inventory could not be checked.</p>}
    {inventory.isSuccess && choices.length === 0 && <p role="status">No exact purchased Book was found for this character.</p>}
    {!draft && !uncertain && choices.length > 0 && <form onSubmit={event => void review(event)}>
      <fieldset className="space-y-2" disabled={blocked}>
        <legend>Choose one Book and a public question</legend>
        <label>Purchased Book<select name="book" className={field} defaultValue="" required>
          <option value="" disabled>Choose a Book</option>
          {choices.map((book, index) => <option key={book.id} value={book.id}>{book.name} (copy {index + 1})</option>)}
        </select></label>
        <label>Public topic and matching subject<input name="topic" className={field} maxLength={48}
          placeholder="occult-lore" required /></label>
        <label>Intelligence skill<select name="skill" className={field} defaultValue="" required>
          <option value="" disabled>Choose a skill</option>
          {skills.map(skill => <option key={skill}>{skill}</option>)}
        </select></label>
        <label>Public DC<input name="dc" className={field} type="number" min={1} max={30} step={1} required /></label>
        <label><input name="verified" type="checkbox" required /> I verified this Book is accurate nonfiction on the exact topic</label>
        <button type="submit" className={button}>Review Book Study ruling</button>
      </fieldset>
    </form>}
    {draft && <div className="space-y-2">
      <p>Approve {draft.book.name} on {draft.topic} for one Intelligence ({draft.skill}) check, DC {draft.dc}. {draft.replaces
        ? 'Confirming replaces the currently pending Book ruling for this character.'
        : 'There is no pending Book ruling for this character.'} Published history will include that topic, skill and DC. No check is rolled now.</p>
      {!current && <p role="status">The selected Book is no longer verified. Cancel and review again.</p>}
      <button type="button" className={button} disabled={!current || blocked} onClick={() => void confirm(draft)}>Confirm Book Study ruling</button>
      <button type="button" className={button} disabled={busy} onClick={() => setDraft(undefined)}>Cancel Book Study ruling</button>
    </div>}
    {uncertain && <button type="button" className={button} disabled={blocked} onClick={() => void checkConsult(uncertain)}>Check current Consult availability</button>}
    {notice && <p role="status">{notice}</p>}
  </section>;
}
