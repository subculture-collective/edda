// The class feature a Barbarian, a Monk or a Druid adds to an attack.
export function StrikeChoice({ choices, value, disabled, onChange }: { choices: [string, string][]; value: string; disabled?: boolean; onChange: (value: string) => void }) {
  return <label className="block text-sm">Class feature on this attack<select value={value} disabled={disabled} onChange={event => onChange(event.target.value)} className="block min-h-11 w-full bg-midnight p-2">
    <option value="">None</option>
    {choices.map(([id, label]) => <option key={id} value={id}>{label}</option>)}
  </select></label>;
}
