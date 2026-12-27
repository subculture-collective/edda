export interface CountercharmReceipt {
  creature: string;
  condition: string;
  dice: number[];
  die: number;
  total: number;
  success: boolean;
  immune?: boolean;
  source_ids: string[];
}

// Countercharm's receipt deliberately renders only its player-safe fields.
// The server holds the original modifier, DC, trigger identity, and effect.
export function CountercharmReceipt({ receipt }: { readonly receipt: CountercharmReceipt }) {
  return <section aria-label="Saved Countercharm receipt" className="space-y-2 border border-jade/20 p-3 wrap-break-word">
    <p>With Countercharm, {receipt.creature} rerolls a failed {receipt.condition} save{receipt.dice.length > 1 ? ' with Advantage' : ', its Advantage canceled by Disadvantage'}.</p>
    <p>d20 {receipt.dice.length > 1 ? 'rolls' : 'roll'} of {receipt.dice.join(' and ')}. Kept {receipt.die} for a total of {receipt.total}. {receipt.success ? 'The replacement save succeeds.' : receipt.immune ? 'The save fails, but the creature is immune.' : 'The replacement save fails.'}</p>
    {receipt.source_ids.map(source => <p className="break-all" key={source}>{source}</p>)}
  </section>;
}
