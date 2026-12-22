import type { LuckReroll } from '../../api/types';

// The server rerolls the 1; this only shows it.
export function LuckLine({ luck }: { readonly luck?: LuckReroll }) {
  return luck ? <p>Luck: {luck.rolled} rerolled to {luck.new}</p> : null;
}
