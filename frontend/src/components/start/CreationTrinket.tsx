import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';

import { APIError } from '../../api/client';
import { readCreationTrinket, rollCreationTrinket } from '../../api/startup';
import type { CreationTrinketSelection } from '../../api/types';

export interface CreationTrinketChoice {
  // What creation takes; null takes nothing.
  readonly selection: CreationTrinketSelection | null;
  // Set while a taken roll still needs a choice.
  readonly blocked: string | null;
}

const needsChoice = 'Choose what the can sounds like it holds before you begin, or leave the trinket.';
const button = 'min-h-11 border border-gold/40 px-4 text-gold focus:outline-none focus:ring-2 focus:ring-sapphire disabled:opacity-50';

// The optional creation trinket. The server rolls and saves the die; beginning
// the adventure grants it. Nothing here is rolled or chosen by the browser.
export function CreationTrinket({ disabled = false, onChange }: { readonly disabled?: boolean; readonly onChange: (choice: CreationTrinketChoice) => void }) {
  const offer = useQuery({ queryKey: ['creation-trinket'], queryFn: readCreationTrinket, gcTime: 0, refetchOnMount: 'always', retry: false });
  const [confirming, setConfirming] = useState(false);
  const [take, setTake] = useState(true);
  const [choice, setChoice] = useState('');
  // A retry sends the same ID, so a lost response never rolls a second die.
  const requestId = useRef<string | null>(null);
  const roll = useMutation({
    mutationFn: (revision: string) => rollCreationTrinket(requestId.current ??= crypto.randomUUID(), revision),
    onSuccess: async () => {
      setConfirming(false);
      await offer.refetch();
    },
    onError: error => {
      if (error instanceof APIError && error.status === 409) {
        requestId.current = null;
        setConfirming(false);
        void offer.refetch();
      }
    },
  });

  const saved = offer.data?.roll;
  const choices = saved?.receipt.choices;
  const taken = !!saved && take;
  const missing = taken && !!choices && !choices.includes(choice);
  const rollId = taken && !missing ? saved.roll_id : '';
  const revision = saved?.expected_revision ?? '';
  const chosen = choices ? choice : '';
  useEffect(() => {
    onChange({
      selection: rollId ? { roll_id: rollId, expected_revision: revision, ...(chosen ? { choice: chosen } : {}) } : null,
      blocked: missing ? needsChoice : null,
    });
  }, [rollId, revision, chosen, missing, onChange]);

  return <section aria-label="Creation trinket" className="space-y-3 border-2 border-gold/20 bg-obsidian p-4 text-sm text-champagne">
    <h3 className="font-heading text-lg font-semibold uppercase tracking-wide text-gold">Trinket (optional)</h3>
    <p className="text-pewter">When you make your character, you can roll once on the SRD 5.2.1 Trinkets table for a Tiny trinket. It has no game effect, price or weight.</p>
    {offer.isPending && <p role="status">Checking for a saved roll…</p>}
    {offer.isError && <div className="space-y-2">
      <p role="alert" className="text-ruby">Could not load the trinket roll. You can begin without one.</p>
      <button type="button" className={button} onClick={() => void offer.refetch()}>Try again</button>
    </div>}
    {offer.data?.can_roll && !confirming && <button type="button" className={button} disabled={disabled || offer.isFetching} onClick={() => { roll.reset(); setConfirming(true); }}>Roll for a trinket</button>}
    {offer.data?.can_roll && confirming && <div role="group" aria-label="Confirm trinket roll" className="space-y-2">
      <p>Roll one d100? The server saves the result, and it can’t be rolled again.</p>
      <div className="flex flex-wrap gap-3">
        <button type="button" className={button} disabled={disabled || roll.isPending} onClick={() => roll.mutate(offer.data.expected_revision)}>{roll.isPending ? 'Rolling…' : roll.isError ? 'Retry the same roll' : 'Confirm roll'}</button>
        <button type="button" className={button} disabled={roll.isPending} onClick={() => setConfirming(false)}>Cancel</button>
      </div>
    </div>}
    {roll.isError && <p role="alert" className="text-ruby">{roll.error instanceof APIError && roll.error.status === 409 ? roll.error.message : 'The roll was not confirmed. Retry: the same request never rolls twice.'}</p>}
    {offer.data && !offer.data.can_roll && offer.data.reason && <p className="text-pewter">{offer.data.reason}</p>}
    {saved && <div className="space-y-3">
      <p role="status" className="wrap-break-word">Rolled {saved.receipt.printed}: {saved.receipt.description}</p>
      <label className="flex min-h-11 items-center gap-3">
        <input type="checkbox" className="h-5 w-5" checked={take} disabled={disabled} onChange={event => setTake(event.target.checked)} />
        Give this trinket to this character
      </label>
      {take && choices && <label className="block">The can sounds as if it is filled with
        <select className="mt-1 block min-h-11 w-full bg-midnight p-2" value={choice} disabled={disabled} onChange={event => setChoice(event.target.value)}>
          <option value="">Choose one</option>
          {choices.map(option => <option key={option} value={option}>{option}</option>)}
        </select>
      </label>}
      {missing && <p className="text-gold">{needsChoice}</p>}
    </div>}
  </section>;
}
