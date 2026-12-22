// The option a melee attack adds to knock its target out instead of killing it.
export const knockOutOption = '+knock-out';

export function KnockOutChoice({ checked, disabled, onChange }: { checked: boolean; disabled?: boolean; onChange: (checked: boolean) => void }) {
  return <label className="flex min-h-11 items-center gap-2 text-sm"><input type="checkbox" checked={checked} disabled={disabled} onChange={event => onChange(event.target.checked)} />Knock the creature out instead of killing it (melee only)</label>;
}
