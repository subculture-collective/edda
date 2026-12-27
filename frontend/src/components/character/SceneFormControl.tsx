import { useId, useState, type FormEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import type { SceneForm } from '../../api/types';

type Answers = Record<string, string[]>;

const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';

// What the campaign owner answers about the scene for one spell, or has the
// storyteller answer. The server names the questions and choices, and checks the
// answers against them.
export function SceneFormControl({ campaignId, form, onSaved }: { readonly campaignId: string; readonly form: SceneForm; readonly onSaved?: () => void }) {
  const client = useQueryClient();
  const blocks = useId();
  const [answers, setAnswers] = useState<Answers>(() => Object.fromEntries(form.fields.map(f => [f.id, f.value ?? []])));
  const [reviewing, setReviewing] = useState(false);
  const [note, setNote] = useState('');
  const subject = { actor_id: form.actor_id, location_id: form.location_id, spell: form.spell, choice: form.choice, slot_level: form.slot_level, item_id: form.item_id, cast_from: form.cast_from, revision: form.revision };
  const settled = {
    retry: false,
    onSuccess: () => { onSaved?.(); },
    onSettled: () => { setReviewing(false); void client.invalidateQueries({ queryKey: ['campaign', campaignId] }); },
  };
  const save = useMutation({ ...settled, mutationFn: (values: Answers) => apiFetchVoid(buildCampaignPath(campaignId, 'rulings', 'spell-scene'), { method: 'POST', body: { ...subject, values } }) });
  const ask = useMutation({ ...settled, mutationFn: (values: Answers) => apiFetchVoid(buildCampaignPath(campaignId, 'rulings', 'spell-scene', 'ask'), { method: 'POST', body: { ...subject, values, note } }) });
  const busy = save.isPending || ask.isPending;
  const failed = save.error ?? ask.error;
  // A question about creatures in the area lists only those chosen for it, and
  // one about a single creature is asked only when that creature is chosen. What
  // hangs on a question that isn't asked isn't asked either.
  const asked = (f: SceneForm['fields'][number]): boolean => {
    const { when } = f;
    return !when || (!!answers[when.field]?.includes(when.option) && form.fields.every(other => other.id !== when.field || asked(other)));
  };
  const fields = form.fields.map(f => f.within ? { ...f, options: f.options?.filter(o => answers[f.within ?? '']?.includes(o.id)) } : f)
    .filter(f => (!f.within || f.options?.length) && asked(f));
  const values = Object.fromEntries(fields.map(f => [f.id, (answers[f.id] ?? []).filter(v => v !== '' && (!f.options || f.options.some(o => o.id === v)))]));
  const reset = () => { save.reset(); ask.reset(); };
  const set = (id: string, value: string[]) => { reset(); setAnswers(a => ({ ...a, [id]: value })); };
  const review = (event: FormEvent<HTMLFormElement>) => { event.preventDefault(); reset(); setReviewing(true); };
  // What the player decides, such as the questions for a corpse, comes first.
  const own = form.fields.filter(f => f.player).map(f => f.id);
  // Some forms ask only the player.
  const teller = form.fields.some(f => !f.player) && <form className="space-y-2" aria-label="Ask the storyteller" onSubmit={event => { event.preventDefault(); reset(); ask.mutate(Object.fromEntries(own.map(id => [id, values[id] ?? []]))); }}>
    <label className="block">{form.asks ?? 'Tell the storyteller your aim (optional)'}
      <input className={field} type="text" maxLength={400} required={!!form.asks} disabled={busy} value={note} onChange={e => { reset(); setNote(e.target.value); }} />
    </label>
    <button type="submit" className={button} disabled={busy}>{ask.isPending ? 'The storyteller is deciding…' : 'Ask the storyteller'}</button>
    <p className="text-pewter">{own.length ? 'Fill in your own part above. The storyteller answers the rest from the story so far and saves it.' : 'The storyteller answers from the story so far and saves it. You can also answer yourself:'}</p>
  </form>;
  const said = (f: SceneForm['fields'][number]) => {
    const names = values[f.id].map(v => f.options?.find(o => o.id === v)?.label ?? v);
    return names.length ? names.join(', ') : f.kind === 'many' ? 'none' : 'left blank';
  };
  const body = <div className="space-y-2">
    <p>{form.help}</p>
    {failed && <p role="alert">{failed.message}</p>}
    {!reviewing && !own.length && teller}
    {reviewing ? <div className="space-y-2">
      <ul aria-label="Your answers">{fields.map(f => <li key={f.id}>{f.label}: {said(f)}</li>)}</ul>
      <button type="button" className={button} disabled={busy} onClick={() => save.mutate(values)}>Confirm answers</button>{' '}
      <button type="button" className={button} disabled={busy} onClick={() => setReviewing(false)}>Change answers</button>
    </div> : <form className="space-y-2" onSubmit={review}>
      {fields.map(f => {
        const value = values[f.id];
        if (f.kind === 'many') return <fieldset key={f.id}><legend>{f.label}</legend>
          {f.options?.length ? f.options.map(o => <label key={o.id} className="flex min-h-11 items-center gap-2">
            <input type="checkbox" checked={value.includes(o.id)} onChange={e => set(f.id, e.target.checked ? [...value, o.id] : value.filter(v => v !== o.id))} />
            {o.label}{o.detail && ` (${o.detail})`}
          </label>) : <p className="text-pewter">Nobody is near enough.</p>}
        </fieldset>;
        if (f.kind === 'one') return <label key={f.id} className="block">{f.label}
          <select className={field} required={!f.optional} value={value[0] ?? ''} onChange={e => set(f.id, [e.target.value])}>
            <option value="">{f.optional ? 'None' : 'Choose…'}</option>
            {f.options?.map(o => <option key={o.id} value={o.id}>{o.label}{o.detail && ` (${o.detail})`}</option>)}
          </select>
        </label>;
        return <label key={f.id} className="block">{f.label}
          {f.kind === 'number'
            ? <input className={field} type="number" min={f.min ?? 0} max={f.max} step={1} required={!f.optional} value={value[0] ?? ''} onChange={e => set(f.id, [e.target.value])} />
            : <input className={field} type="text" maxLength={f.max} list={f.stat_block ? blocks : undefined} required={!f.optional} value={value[0] ?? ''} onChange={e => set(f.id, [e.target.value])} />}
        </label>;
      })}
      {form.stat_blocks && <datalist id={blocks}>{form.stat_blocks.map(b => <option key={b} value={b} />)}</datalist>}
      <button type="submit" className={button} disabled={busy}>Review answers</button>
    </form>}
    {!reviewing && own.length > 0 && teller}
  </div>;
  if (form.needed) return <section aria-label={form.title} className="my-3 space-y-2 text-sm"><h3 className="font-semibold">{form.title}</h3>{body}</section>;
  return <details className="my-3 text-sm"><summary className="min-h-11 cursor-pointer py-2">{form.title}</summary>{body}</details>;
}
