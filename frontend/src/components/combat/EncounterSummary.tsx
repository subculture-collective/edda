import type { Encounter } from '../../api/types';

const names = (encounter: Encounter, ids: readonly string[]) => encounter.actors.filter(a => ids.includes(a.id)).map(a => a.name).join(', ') || 'none';

type Actor = Encounter['actors'][number];

const capitalized = (word: string) => word.charAt(0).toUpperCase() + word.slice(1);

function conditionText(actor: Actor) {
 const flags = (['prone', 'incapacitated', 'unconscious'] as const).filter(name => actor[name]);
 return [...new Set([...flags, ...(actor.instances?.filter(instance => !instance.quelled).map(instance => instance.condition) ?? [])])].map(capitalized).join(', ');
}

// With only Advantage or Disadvantage two d20s were rolled; with both or neither, one.
function initiativeText({ name, initiative_die, initiative_roll: roll }: Actor) {
 if (!roll) return '';
 const luck = roll.luck ? ` Luck: ${roll.luck.rolled} rerolled to ${roll.luck.new}.` : '';
 if (!roll.advantage?.length && !roll.disadvantage?.length) return `${name} rolled Initiative: d20 ${initiative_die}.${luck}`;
 const dice = roll.dice.map(die => die.value).join(' and ');
 if (roll.mode === 'ordinary') return `${name}'s Advantage (${roll.advantage?.join(', ')}) and Disadvantage (${roll.disadvantage?.join(', ')}) cancel: one d20, ${initiative_die}.${luck}`;
 const sources = (roll.mode === 'advantage' ? roll.advantage : roll.disadvantage)?.join(', ');
 return `${name} rolled Initiative with ${roll.mode === 'advantage' ? 'Advantage' : 'Disadvantage'} (${sources}): d20 ${dice}, kept ${initiative_die}.${luck}`;
}

function wallText(encounter: Encounter, wall: NonNullable<Encounter['walls']>[number]) {
 const hp = wall.hp ? ` The part that is being broken has ${wall.hp} Hit Points left.` : '';
 if (wall.open) return `${wall.label}: a part is broken, so creatures can go through.`;
 return `${wall.label}: ${wall.around ? 'inside it' : 'on its far side'}: ${names(encounter, wall.shut ?? [])}.${hp}`;
}

/** Public, server-derived initiative and the active actor's remaining budget. */
export function EncounterSummary({ encounter }: { readonly encounter: Encounter }) {
 const actor = encounter.actors[encounter.turn];
 return <section aria-label="Encounter turns" className="shrink-0 border border-ruby/40 bg-obsidian/75 p-2 text-xs">
   <p className="font-heading text-gold">Round {encounter.round} · {encounter.status === 'active' ? `${actor.name}'s turn` : 'Encounter complete'}</p>
   <ol aria-label="Initiative order" className="flex flex-wrap gap-x-4 gap-y-1">
    {encounter.actors.map(a => <li key={a.id} aria-current={encounter.status === 'active' && a.id === actor.id ? 'step' : undefined}>{a.name}: initiative {a.initiative} (d20 {a.initiative_die})</li>)}
   </ol>
   {encounter.actors.filter(a => a.initiative_roll).map(a => <p key={a.id} className="wrap-break-word">{initiativeText(a)}</p>)}
   {encounter.actors.filter(conditionText).map(a => <p key={a.id}>{a.name}: {conditionText(a)}</p>)}
   {encounter.actors.some(a => a.quelled) && <p>Inside the Antimagic Field: {names(encounter, encounter.actors.filter(a => a.quelled).map(a => a.id))}</p>}
   {encounter.actors.filter(a => a.height_feet).map(a => <p key={a.id}>{a.name}: {a.height_feet} feet up in the air</p>)}
   {encounter.actors.filter(a => a.depth_feet).map(a => <p key={a.id}>{a.name}: {a.depth_feet} feet down in a fissure</p>)}
   {encounter.actors.filter(a => a.wrested).map(a => <p key={a.id}>{a.name}: its {a.wrested!.label} lies {a.wrested!.feet} feet beyond it</p>)}
   {encounter.actors.filter(a => a.shape).map(a => <p key={a.id}>{a.name}: in the shape of a Beast ({a.shape!.form.replaceAll('-', ' ')})</p>)}
   {encounter.space && <p>Distance: {encounter.space.distance_feet === null ? 'needs clarification' : `${encounter.space.distance_feet} ft`} · Sight: {encounter.space.line_of_sight === null ? 'needs clarification' : encounter.space.line_of_sight ? 'clear' : 'blocked'} · Cover: {encounter.space.cover || 'needs clarification'}</p>}
   {encounter.delayed?.filter(event => event.status === 'pending').map(event => <p key={event.cast_id}>Pending Acid Arrow damage: end of {event.target}&apos;s turn in round {event.due_round}.</p>)}
   {encounter.emanation && <p className="wrap-break-word">Spirit Guardians: DC {encounter.emanation.save_dc} Wisdom · {encounter.emanation.damage_dice}d8 {encounter.emanation.damage_type} · Inside: {names(encounter, encounter.emanation.inside)} · Unaffected by choice: {names(encounter, encounter.emanation.unaffected_ids)}</p>}
   {encounter.actors.filter(a => a.rage).map(a => <p key={a.id}>{a.name} is raging until the end of their turn in round {a.rage!.round + 1}.</p>)}
   {encounter.rage_ended && <p>Rage ended: {encounter.rage_ended}.</p>}
   {encounter.walls?.map(wall => <p key={wall.cast_id} className="wrap-break-word">{wallText(encounter, wall)}</p>)}
   {encounter.time_stop && <p>{encounter.time_stop.running ? 'Time stands still for the others.' : 'Time stops when this turn ends.'} Turns that follow this one: {encounter.time_stop.left}.</p>}
   {encounter.status === 'active' && encounter.budget.returned && <p>Back from the Ethereal Plane: under Blink you can come back in another space first.</p>}
   {encounter.actors.filter(a => a.reckless).map(a => <p key={a.id}>{a.name} is attacking recklessly until their next turn starts: attack rolls against them have Advantage.</p>)}
   {encounter.reaction && <p>Reaction: {encounter.reaction.available ? 'available' : 'spent'}{encounter.reaction.pending ? encounter.reaction.pending.improve_fate ? ' · a hit is waiting for your Improve Fate choice' : encounter.reaction.pending.cutting_words ? ' · a hit is waiting for your Cutting Words choice' : encounter.reaction.pending.shield ? ' · a hit is waiting for your Shield choice' : encounter.reaction.pending.familiar_ward?.arrow_shield ? ' · a hit on a companion is waiting for your Arrow-Catching Shield choice' : encounter.reaction.pending.familiar_ward ? ' · a hit on your familiar is waiting for your choice' : encounter.reaction.pending.charm ? ' · a failed save is waiting for your Countercharm choice' : encounter.reaction.pending.foe_spell ? ' · a spell is waiting for your answer' : encounter.reaction.pending.deflect?.feature === 'gloves-of-missile-snaring' ? ' · a hit is waiting for your Gloves of Missile Snaring choice' : encounter.reaction.pending.deflect ? ' · a hit is waiting for your Deflect Attacks choice' : encounter.reaction.pending.damaged ? ' · a hit you took is waiting for your answer' : ' · awaiting your choice before the foe leaves reach' : ''}</p>}
   {encounter.budget.surge_used && <p>Action Surge: {encounter.budget.surge_action ? 'one Action available (except Magic)' : 'extra Action spent'}</p>}
   {encounter.status === 'active' && <p>Action: {encounter.budget.action ? 'available' : 'spent'} · Bonus action: {encounter.budget.bonus_action ? 'available' : 'spent'} · Movement: {encounter.budget.movement} ft</p>}
   {encounter.status === 'active' && !!encounter.budget.attacks && <p>Extra Attack: {encounter.budget.attacks} attack left in this Attack action.</p>}
 </section>;
}
