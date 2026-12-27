import { useEffect, useRef, useState } from 'react';
import { previewCharacterAction } from '../../api/characters';
import type { ActionPreview, CharacterSheetProjection, CheckReceipt as Receipt, DerivedValue } from '../../api/types';
import { advancingFixture, classLevels } from '../../lib/advancement';
import { formatCampaignSeconds } from '../../lib/campaignTime';
import { tradeAction } from '../../lib/coins';
import { concentrationName } from '../../lib/concentrationName';
import { preparedActionProblem } from '../../lib/preparedAction';
import { ActionPreviewPanel } from './ActionPreviewPanel';
import { CheckReceipt } from './CheckReceipt';
import { CoinSection } from './CoinSection';
import { CraftSection } from './CraftSection';
import { TransportSection } from './TransportSection';
import { deathSaveText } from './deathSaveText';

// What each supported concentration spell does; other spells show only their name.
const concentrationEffects: Record<string, string> = { 'detect-magic': ': sensing magic within 30 feet', 'shield-of-faith': ': +2 AC', 'spirit-guardians': ': 15-foot Emanation around you' };

// "4 Fighter", or "5 (Fighter 4, Sorcerer 1)" with several classes.
function levelText(classes: ReturnType<typeof classLevels>): string {
  const total = classes.reduce((sum, held) => sum + held.level, 0);
  return classes.length === 1 ? `${total} ${classes[0].label}` : `${total} (${classes.map(held => `${held.label} ${held.level}`).join(', ')})`;
}
const capitalized = (word: string) => word.charAt(0).toUpperCase() + word.slice(1);

export function RulesSheet({ sheet, receipts = [], campaignId, actorId, initialPreview }: { readonly campaignId?: string; readonly actorId?: string; readonly sheet: CharacterSheetProjection; readonly receipts?: readonly Receipt[]; readonly initialPreview?: ActionPreview }) {
  // Until its starting equipment is chosen, a new character has no class features.
  const isUnfinished = sheet.scope.endsWith('-creation-choices-isolated-fixture');
  const hasClassFeatures = sheet.scope.endsWith('-features-isolated-fixture');
  const classes = classLevels(sheet);
  const level = classes.reduce((sum, held) => sum + held.level, 0);
  const levelWaiting = hasClassFeatures && level < 20 && sheet.progression.current_xp >= sheet.progression.next_level_xp && !advancingFixture(sheet) && !sheet.classes?.length;
  const equipmentChoice = sheet.creation_choices?.some(choice => choice.kind === 'starting-equipment');
  // A trade or payment chosen in the Coins section, prepared in the action menu.
  const actions = useRef<HTMLDivElement>(null);
  const [trade, setTrade] = useState<{ preview?: ActionPreview; error?: string; busy: boolean; sequence: number }>({ busy: false, sequence: 0 });
  useEffect(() => {
    if (trade.sequence === 0) return;
    actions.current?.scrollIntoView({ block: 'start' });
    // The preview's confirm button counts most when the panel is taller than the view.
    actions.current?.querySelector('[role="status"]')?.scrollIntoView({ block: 'nearest' });
    actions.current?.focus({ preventScroll: true });
  }, [trade.sequence]);
  const prepareTrade = campaignId && actorId ? (action: { kind: string; entry_id: string }) => {
    const problem = preparedActionProblem(campaignId, actorId);
    setTrade(current => ({ ...current, busy: !problem, error: problem ?? undefined }));
    if (problem) return;
    previewCharacterAction(campaignId, { actor_id: actorId, ...action }).then(
      preview => setTrade(current => ({ preview, busy: false, sequence: current.sequence + 1 })),
      (error: unknown) => setTrade(current => ({ ...current, busy: false, error: error instanceof Error ? error.message : 'Could not prepare this trade.' })),
    );
  } : undefined;
  return <section aria-label="SRD character sheet" className="space-y-5 text-champagne">
    <p className="text-sm text-pewter">SRD 5.2.1 · Level {levelText(classes)} · Sheet values and previews</p>
    <section aria-label="Rules coverage" className="border border-gold/40 bg-ink/40 p-3 text-sm">
      <h3 className="font-heading text-gold">What the rules cover</h3>
      <p>{sheet.coverage.supported_scope}</p>
      <p className="mt-2 text-pewter">This is part of the SRD 5.2.1 rules, not all of them.</p>
    </section>
    <p>HP {sheet.hp.value} / {sheet.max_hp.value}{sheet.temporary_hp ? ` (+${sheet.temporary_hp} temporary)` : ''}{sheet.temporary_hp_offer ? ` · ${sheet.temporary_hp_offer} new temporary waiting for your choice` : ''}{sheet.fly_speed ? ` · Fly ${sheet.fly_speed} ft.` : ''}{sheet.size ? ` · Size ${sheet.size}${sheet.enlarged_by ? ' (enlarged)' : ''}` : ''}{sheet.exhaustion ? ` · Exhaustion ${sheet.exhaustion} (−${2 * sheet.exhaustion} to D20 Tests, −${5 * sheet.exhaustion} ft. Speed)` : ''} · XP {sheet.progression.current_xp} / {sheet.progression.next_level_xp}</p>
    {levelWaiting && <p className="text-sm">You have the experience for level {level + 1}. Make your open choices in the action menu first.</p>}
    <p className="text-sm text-pewter">Inspect a value to see its calculation and source identifiers.</p>
    {sheet.passive_perception.unavailable?.map(reason => <p key={reason} className="text-sm text-pewter">Passive Perception leaves out an unavailable contributor. {reason}</p>)}
    {!!sheet.raise_dead_penalty && <p className="text-sm text-ruby">Back from the dead: −{sheet.raise_dead_penalty} to D20 Tests. Each finished Long Rest takes 1 off.</p>}
    {sheet.strain && <p className="text-sm text-ruby">{sheet.strain}</p>}
    {sheet.curses?.map(curse => <p key={curse.source_id} className="text-sm text-ruby">Curse ({curse.name}): {curse.effect}</p>)}
    {sheet.armor_penalties?.map(line => <p key={line} className="text-sm text-ruby">{line}</p>)}
    {!!sheet.feat_grants?.length && <section aria-label="Feats" className="space-y-1 text-sm">
      <h3 className="font-heading text-gold">Feats</h3>
      <ul>{sheet.feat_grants?.map(grant => <li key={grant.grant} className="wrap-break-word">{grant.label}: {grant.name ? `${grant.name}${grant.increases ? ` (${grant.increases})` : ''}${grant.detail ? ` (${grant.detail})` : ''}` : grant.unavailable ? `unavailable. ${grant.unavailable}` : 'open. Choose it in the action menu below.'}</li>)}</ul>
    </section>}
    {isUnfinished && (equipmentChoice
      ? <p className="border border-gold/40 bg-gold/10 p-3 text-sm">Choose your starting equipment to finish this character. Pick a package under “Creation choices” in the action menu below, read the preview, then confirm it. You choose once. Until then the sheet has no Armor Class, attacks, spells or class features.</p>
      : <p className="text-sm text-pewter">{sheet.creation_choices?.length ? 'Preview and confirm the open choice from the action menu; it is taken once.' : 'Its choice is saved and can’t be changed.'} This sheet has no Armor Class, attacks, spells or class features yet.</p>)}
    <dl className="grid gap-3 sm:grid-cols-2">
      <RuleValue label="Proficiency" value={sheet.proficiency} />
      <RuleValue label="Maximum HP" value={sheet.max_hp} />
      <RuleValue label="Passive Perception" value={sheet.passive_perception} score />
      {sheet.speed && <RuleValue label="Speed in feet" value={sheet.speed} score />}
      {Object.entries(sheet.defenses).map(([name,value]) => <RuleValue key={name} label={name} value={value} />)}
    </dl>
    {!!sheet.climb_speed && <p>Climb Speed {sheet.climb_speed} feet</p>}
    {!!sheet.swim_speed && <p>Swim Speed {sheet.swim_speed} feet</p>}
    {sheet.jumps && <p>Long Jump {sheet.jumps.long} feet and High Jump {sheet.jumps.high} feet after a 10-foot run; {sheet.jumps.standing_long} and {sheet.jumps.standing_high} feet standing.</p>}
    {!!sheet.languages?.length && <p>Languages: {sheet.languages.join(', ')}</p>}
    <h3 className="font-heading text-gold">Abilities and saves</h3>
    {sheet.starting_scores && <p>{sheet.starting_scores}</p>}
    <dl className="grid gap-3 sm:grid-cols-2">{Object.entries(sheet.abilities).map(([name,ability]) => <div key={name}>
      <p className="capitalize">{name}: {ability.score}</p>
      <RuleValue label={`${name} modifier`} value={ability.modifier} />
      <RuleValue label={`${name} save`} value={sheet.saves[name]} />
    </div>)}</dl>
    {sheet.death_saves && <section aria-label="0 HP state">
      <h3 className="font-heading text-ruby">{sheet.death_saves.dead ? 'Dead' : 'At 0 HP: Unconscious'}</h3>
      <p>{deathSaveText(sheet.death_saves)}</p>
      {!sheet.death_saves.dead && <p className="text-sm text-pewter">In an encounter the server rolls the Death Saving Throw at the start of your turn. Outside one, roll it from the action menu; each save is one 6-second round. A prepared ally next to you can also try to stabilize you or give you a Potion of Healing from the action menu.</p>}
    </section>}
    {sheet.fall && <section aria-label="Declared fall">
      <h3 className="font-heading text-gold">Declared fall</h3>
      <p>{sheet.fall.height_feet === undefined ? 'A declared fall is waiting. Preview it to see why it needs a GM ruling.' : `A fall of ${sheet.fall.height_feet} feet onto ${sheet.fall.landing === 'water' ? 'water' : 'solid ground'} is waiting.`}</p>
      <p className="text-sm text-pewter">Resolve it from the action menu. The server holds the declaration and rolls the dice.</p>
    </section>}
    {sheet.save_damage && <section aria-label="Declared saving throw">
      <h3 className="font-heading text-gold">Declared saving throw</h3>
      <p>{sheet.save_damage.ability === undefined ? 'A declared effect is waiting. Preview it to see why it needs a GM ruling.' : `${capitalized(sheet.save_damage.ability)} save against ${sheet.save_damage.dc === undefined ? 'a DC you don’t know' : `DC ${sheet.save_damage.dc}`} for half of ${sheet.save_damage.dice_count}d${sheet.save_damage.die_sides} ${capitalized(sheet.save_damage.damage_type ?? '')} damage is waiting.`}</p>
      <p className="text-sm text-pewter">Make the save from the action menu. The server holds the effect and rolls the dice.</p>
    </section>}
    {!!sheet.resistances?.length && <section aria-label="Damage Resistances" className="wrap-break-word">
      <h3 className="font-heading text-gold">Damage Resistances</h3>
      {sheet.resistances.map(source => <p key={source.id}>{capitalized(source.damage_type)}: {source.name} (ends: {source.ends})<small className="block break-all text-pewter">{source.origin}</small></p>)}
      <p className="text-sm text-pewter">The server halves damage of a resisted type once, rounded down, however many sources you have.</p>
    </section>}
    {!!sheet.senses?.length && <section aria-label="Senses">
      <h3 className="font-heading text-gold">Senses</h3>
      {sheet.senses.map(sense => <p key={sense.id} className="wrap-break-word">{sense.label}: {sense.feet} feet</p>)}
    </section>}
    {hasClassFeatures && <p className="text-sm text-pewter">Your class uses and spell slots are listed under Resources, and Capabilities shows which features Edda can play. Use a playable one from the action menu. A Short Rest can spend Hit Dice and restores the uses its rules allow; a Long Rest restores Hit Points, uses and spell slots.</p>}
    {sheet.prone && <section aria-label="Conditions">
      <h3 className="font-heading text-gold">Conditions</h3>
      <p>Prone.</p>
      <p className="text-sm text-pewter">Saved outside encounters. Stand up from the action menu; travel waits until you do. An encounter that starts now begins with you Prone.</p>
    </section>}
    {!!sheet.doors?.length && <section aria-label="Known doors">
      <h3 className="font-heading text-gold">Doors here</h3>
      {sheet.doors.map(door => <p key={door.id} className="wrap-break-word">{door.name}{door.state && ` · ${door.state}`}</p>)}
      <p className="text-sm text-pewter">Open a door from the action menu. The preview says why a door cannot be opened.</p>
    </section>}
    {sheet.travel_paces && <section aria-label="Travel">
      <h3 className="font-heading text-gold">Travel</h3>
      <p>A known route with declared facts leads from here.</p>
      <p className="text-sm text-pewter">Choose a pace in the action menu, then a destination from the preview. Each preview covers at most one hour.</p>
    </section>}
    {sheet.economy && <CoinSection economy={sheet.economy} disabled={trade.busy}
      onPay={prepareTrade && (() => prepareTrade({ kind: 'coin-payment', entry_id: sheet.economy?.charge?.id ?? '' }))}
      onTrade={prepareTrade && (offer => prepareTrade(tradeAction(offer)))} />}
    {trade.error && <p role="alert" className="text-ruby">{trade.error}</p>}
    {sheet.transports && <TransportSection transports={sheet.transports} />}
    {sheet.crafting && <CraftSection crafting={sheet.crafting} />}
    {sheet.spellcasting && <section aria-label="Spellcasting" className="space-y-2">
      <h3 className="font-heading text-gold">Spellcasting</h3>
      {sheet.spellcasting.ability && <p>Casting ability: {sheet.spellcasting.ability} ({sheet.spellcasting.modifier.value >= 0 ? '+' : ''}{sheet.spellcasting.modifier.value})</p>}
      {sheet.spellcasting.spells.map(spell => spell.granted_action
        ? <p key={spell.id}>{spell.label} · Granted action{spell.choices?.length === 1 && ` · ${spell.choices[0].label}`}</p>
        : <p key={spell.id}>{spell.label} · {spell.known ? 'Known' : 'Unknown'} · {spell.prepared ? 'Prepared' : 'Not prepared'} · Components: {spell.components.join(', ')} ({spell.components_available ? 'available' : 'unavailable'}) · {spell.playable === false ? 'Effect unavailable' : spell.slot_levels.length ? `Supported slots: ${spell.slot_levels.join(', ')}` : 'Cantrip: no slot'}</p>)}
      {sheet.spellcasting.choices && <p>Divine Order: {sheet.spellcasting.choices.divine_order} · Magic Initiate ({sheet.spellcasting.choices.magic_initiate_ability}): {sheet.spellcasting.choices.magic_initiate_spell}</p>}
      {sheet.spellcasting.ability && <p className="text-sm text-pewter">Cast a spell from the action menu. The preview says who or what it can target and why it may be unavailable.</p>}
    </section>}
    {(sheet.light || sheet.spellcasting?.spells.some(spell => spell.id === 'light' && spell.playable)) && <section aria-label="Active Light">
      <h3 className="font-heading text-gold">Light</h3>
      <p>{sheet.light ? `Light on ${sheet.light_item || 'an object you no longer carry'} (${sheet.light.color}): bright light ${sheet.light.bright_feet} feet and dim light ${sheet.light.dim_feet} feet further. Expires ${formatCampaignSeconds(sheet.light.expires_at)}.` : 'No Light active.'}{sheet.light?.covered && ' Covered: it sheds no light until uncovered.'}</p>
      <p className="text-sm text-pewter">Cast, cover, uncover or dismiss it from the action menu. Edda's sight checks use it only while you carry the uncovered object.</p>
    </section>}
    {sheet.spellcasting && <section aria-label="Concentration and recovery">
      <h3 className="font-heading text-gold">Concentration and recovery</h3>
      <p>{sheet.concentration ? `${concentrationName(sheet.concentration)}${concentrationEffects[sheet.concentration.spell] ?? ''}. Started ${formatCampaignSeconds(sheet.concentration.started_at)}; expires ${formatCampaignSeconds(sheet.concentration.expires_at)}.` : 'No concentration effect active.'}</p>
      <p className="text-sm text-pewter">Confirm quiet downtime or an uninterrupted rest from the action menu. One hour permits spending Hit Dice; a Long Rest of {sheet.capabilities.some(c => c.id === 'trance' && c.playable) ? 'four' : 'eight'} hours restores spell slots.</p>
    </section>}
    <h3 className="font-heading text-gold">Skills</h3>
    <dl className="grid gap-3 sm:grid-cols-2">{Object.entries(sheet.skills).map(([name,value]) => <RuleValue key={name} label={name} value={value} />)}</dl>
    {campaignId && actorId && <div ref={actions} tabIndex={-1}>
      <ActionPreviewPanel key={`${campaignId}:${actorId}:${trade.sequence}`} campaignId={campaignId} actorId={actorId} sheet={sheet} initialPreview={trade.preview ?? initialPreview} />
    </div>}
    <h3 className="font-heading text-gold">Resources</h3>
    {sheet.resources.map(resource => <p key={resource.id}>{resource.label}: {resource.current} / {resource.maximum}<small className="block break-all text-pewter">{resource.source_id}</small></p>)}
    {sheet.focus_save_dc && <dl><RuleValue label="Focus save DC" value={sheet.focus_save_dc} score /></dl>}
    {sheet.quivering_palm && <p>Quivering Palm: vibrations in {sheet.quivering_palm.target} until {formatCampaignSeconds(sheet.quivering_palm.expires_at)}. You can end them harmlessly with no action.</p>}
    {sheet.spellbook && <section aria-label="Spellbook">
      <h3 className="font-heading text-gold">Spellbook</h3>
      <p>{sheet.spellbook.size} spellbook, {sheet.spellbook.weight_lb} lb, {sheet.spellbook.pages} pages{sheet.spellbook.appearance ? `; ${sheet.spellbook.appearance}` : ''}{sheet.spellbook.material ? `; ${sheet.spellbook.material}` : ''}. Only you or a creature that casts Identify on it can read it.</p>
      <p>Cantrips: {sheet.spellbook.cantrips.join(', ')}</p>
      {sheet.spellbook.away
        ? <><p>Your spellbook isn’t with you. Until you have it back, or write a new one in a blank Book, you can’t cast Rituals you haven’t prepared, prepare other spells, or use Memorize Spell or Arcane Recovery.</p><p>In the missing book: {sheet.spellbook.book.join(', ')}</p></>
        : <p>Book: {sheet.spellbook.book.join(', ')}</p>}
      {!!sheet.spellbook.unwritten?.length && <p>Learned since, to write once you have a book: {sheet.spellbook.unwritten.join(', ')}</p>}
      {!!sheet.spellbook.remembered?.length && <p>Prepared, but not in your spellbook: {sheet.spellbook.remembered.join(', ')}</p>}
      <p>Prepared ({sheet.spellbook.prepared.length} of {sheet.spellbook.prepared_max}): {sheet.spellbook.prepared.join(', ') || 'none'}</p>
      {sheet.spellbook.signature && <p>Signature Spells (always prepared): {sheet.spellbook.signature.join(', ')}</p>}
      {sheet.spellbook.savant && <p>Evocation Savant (added free): {sheet.spellbook.savant.join(', ')}</p>}
      {sheet.spellbook.mastery && <p>Spell Mastery (always prepared): {sheet.spellbook.mastery.join(', ')}</p>}
      {!sheet.spellcasting && <p className="text-sm text-pewter">Casting these spells is not playable yet.</p>}
    </section>}
    <h3 className="font-heading text-gold">Capabilities</h3>
    {sheet.capabilities.map(capability => <p key={capability.id}>{capability.label} ({capability.id === 'tactical-mind' ? 'offered when an ability check fails' : capability.playable ? 'supported' : 'read only'})<small className="block break-all text-pewter">{capability.source_id}</small></p>)}
    {receipts.length > 0 && <section aria-label="Check receipts" className="space-y-3">
      <h3 className="font-heading text-gold">Check receipts</h3>
      {receipts.map((receipt, index) => <CheckReceipt key={index} receipt={receipt} />)}
    </section>}
    <a className="text-gold underline" href="https://media.dndbeyond.com/compendium-images/srd/5.2/SRD_CC_v5.2.1.pdf">SRD 5.2.1 reference</a>
  </section>;
}
// A score, such as Passive Perception or Speed, shows no sign; a modifier does.
function RuleValue({ label, value, score = false }: { readonly label: string; readonly value: DerivedValue; readonly score?: boolean }) {
  return <div><dt className="capitalize text-pewter">{label.replaceAll('-', ' ')}</dt><dd><details>
    <summary className="min-h-11 cursor-pointer py-2 text-jade">{!score && value.value >= 0 ? '+' : ''}{value.value}</summary>
    <ul className="space-y-2 text-sm">{value.derivation.map((term,index) => <li key={index}>{term.label}: {term.value}<small className="block break-all text-pewter">{term.source_id}</small></li>)}</ul>
  </details></dd></div>;
}
