import type { BlessRoll } from '../../api/types';

// The server rolls and adds the d4; this only shows it.
export function BlessDie({ bless }: { readonly bless?: BlessRoll }) {
  return bless ? <p>Bless d4: {bless.die} (included in the total)</p> : null;
}
