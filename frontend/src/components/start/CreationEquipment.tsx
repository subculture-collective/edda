import { clericEquipment, type ClericEquipment } from '../../lib/creationEquipment';

export function CreationEquipment({ value, disabled, onChange }: { readonly value: ClericEquipment; readonly disabled: boolean; readonly onChange: (value: ClericEquipment) => void }) {
  return <fieldset className="space-y-2 border border-gold/30 p-4 text-sm text-champagne">
    <legend className="px-1 font-heading uppercase tracking-wide text-gold">Cleric starting equipment</legend>
    <p className="text-pewter">Take exactly one package. Both keep Acolyte’s calligrapher’s supplies, prayer book, Holy Symbol, 10 parchment sheets, robe and 8 GP. It is granted once, when you begin.</p>
    {(Object.keys(clericEquipment) as ClericEquipment[]).map(id => <label key={id} className="flex min-h-11 items-center gap-3">
      <input type="radio" name="cleric-equipment" value={id} checked={value === id} disabled={disabled} onChange={() => onChange(id)} />
      <span className="wrap-break-word">{clericEquipment[id].label}</span>
    </label>)}
  </fieldset>;
}
