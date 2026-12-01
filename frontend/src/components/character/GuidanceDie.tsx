import type { BlessRoll } from '../../api/types';

// The server rolls and adds the d4; this only shows it.
export function GuidanceDie({ guidance }: { readonly guidance?: BlessRoll }) {
  return guidance ? <p>Guidance d4: {guidance.die} (included in the total)</p> : null;
}
