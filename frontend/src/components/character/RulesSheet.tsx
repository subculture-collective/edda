import type { ActionPreview, CharacterSheetProjection, CheckReceipt as Receipt, DerivedValue } from '../../api/types';
import { formatCampaignSeconds } from '../../lib/campaignTime';
import { concentrationName } from '../../lib/concentrationName';
import { ActionPreviewPanel } from './ActionPreviewPanel';
import { CheckReceipt } from './CheckReceipt';
import { CoinSection } from './CoinSection';
import { CraftSection } from './CraftSection';
import { TransportSection } from './TransportSection';
import { deathSaveText } from './deathSaveText';

// What each supported concentration spell does; other spells show only their name.
const concentrationEffects: Record<string, string> = { 'detect-magic': ': sensing magic within 30 feet', 'shield-of-faith': ': +2 AC', 'spirit-guardians': ': 15-foot Emanation around you' };

// The server's scope names each fixture's class and level.
function sheetLevel(scope: string): string {
  return /^(?:fighter|cleric|bard|barbarian|monk|druid|ranger|sorcerer|wizard)-(\d+)-/.exec(scope)?.[1] ?? '1';
}
const capitalized = (word: string) => word.charAt(0).toUpperCase() + word.slice(1);

// The Bard, Barbarian and Monk are projected only as isolated test fixtures.
const classFixtures: Record<string, string> = { barbarian: 'Barbarian fixture', bard: 'Bard fixture', monk: 'Monk fixture' };

export function RulesSheet({ sheet, receipts = [], campaignId, actorId, initialPreview }: { readonly campaignId?: string; readonly actorId?: string; readonly sheet: CharacterSheetProjection; readonly receipts?: readonly Receipt[]; readonly initialPreview?: ActionPreview }) {
  const className = sheet.scope.split('-')[0];
  const isFeatFixture = sheet.scope.endsWith('-feat-selection-isolated-fixture');
  const isChoiceFixture = sheet.scope.endsWith('-creation-choices-isolated-fixture') || isFeatFixture;
  const classFixture = isChoiceFixture ? `${capitalized(className)} fixture` : classFixtures[className];
  // Two Barbarian fixtures exist, so each note follows the scope's suffix.
  const isFeatureFixture = sheet.scope.endsWith('-features-isolated-fixture');
  return <section aria-label="SRD character sheet" className="space-y-5 text-champagne">
    <p className="text-sm text-pewter">SRD 5.2.1 · Level {sheetLevel(sheet.scope)} {classFixture ?? (sheet.spellcasting ? 'Cleric fixture' : 'Fighter')} · Sheet values and previews</p>
    <section aria-label="Rules coverage" className="border border-gold/40 bg-ink/40 p-3 text-sm">
      <h3 className="font-heading text-gold">Supported SRD slice</h3>
      <p>{sheet.coverage.supported_scope}</p>
      <p className="mt-2 text-pewter">Status: partial. {sheet.coverage.qualified_register_entries} of {sheet.coverage.register_entries} register scopes have full conformance evidence. The roadmap still tracks {sheet.coverage.planned_character_scopes} character/advancement scopes, {sheet.coverage.planned_world_scopes} world scopes and {sheet.coverage.planned_spell_item_scopes} spell/item source families separately. Edda does not claim Full Rules support.</p>
    </section>
    <p>HP {sheet.hp.value} / {sheet.max_hp.value}{sheet.temporary_hp ? ` (+${sheet.temporary_hp} temporary)` : ''}{sheet.temporary_hp_offer ? ` · ${sheet.temporary_hp_offer} new temporary waiting for your choice` : ''}{sheet.fly_speed ? ` · Fly ${sheet.fly_speed} ft.` : ''}{sheet.size ? ` · Size ${sheet.size}${sheet.enlarged_by ? ' (enlarged)' : ''}` : ''}{sheet.exhaustion ? ` · Exhaustion ${sheet.exhaustion} (−${2 * sheet.exhaustion} to D20 Tests, −${5 * sheet.exhaustion} ft. Speed)` : ''} · XP {sheet.progression.current_xp} / {sheet.progression.next_level_xp}</p>
    <p className="text-sm text-pewter">Inspect a value to see its calculation and source identifiers.</p>
    {sheet.passive_perception.unavailable?.map(reason => <p key={reason} className="text-sm text-pewter">Passive Perception leaves out an unavailable contributor. {reason}</p>)}
    {sheet.untrained_armor && <p className="text-sm text-ruby">{sheet.untrained_armor}</p>}
    {isFeatFixture && <section aria-label="Feats" className="space-y-1 text-sm">
      <p className="text-pewter">Isolated feat selection test fixture. Its class levels, background and species grant these feats; character creation and advancement never produce it. {sheet.creation_choices?.some(choice => choice.entry_id.startsWith('human/')) ? 'Choose a size and one skill before selecting the Versatile feat.' : sheet.creation_choices?.some(choice => choice.entry_id.startsWith('background/')) ? 'Choose one background package from the action menu. Review the equipment, gold and proficiencies before confirming.' : sheet.creation_choices?.some(choice => choice.kind === 'select-feat') ? 'Preview and confirm the open feat from the action menu; each grant is taken once.' : 'Its feats are saved and can’t be changed.'} Ability score increases and the effects of Skilled, Alert, Defense, Archery and Two-Weapon Fighting apply to the sheet; Magic Initiate’s spells are recorded; other feat benefits aren’t playable yet.</p>
      <ul>{sheet.feat_grants?.map(grant => <li key={grant.grant} className="wrap-break-word">{grant.label}: {grant.name ? `${grant.name}${grant.increases ? ` (${grant.increases})` : ''}${grant.detail ? ` (${grant.detail})` : ''}` : grant.unavailable ? `unavailable. ${grant.unavailable}` : grant.compose?.length ? `open. Its linked choices aren’t offered in the web app yet; the terminal takes ${grant.compose.map(entry => `/choose ${entry}`).join(' or ')}` : 'open'}</li>)}</ul>
    </section>}
    {isChoiceFixture && !isFeatFixture && <p className="text-sm text-pewter">Isolated creation choice test fixture for a starting equipment package or a subclass. {sheet.creation_choices?.length ? 'Preview and confirm the open choice from the action menu; it is taken once.' : 'Its choice is saved and can’t be changed.'} It derives no Armor Class and has no supported attack, spell or class feature effect. Character creation and advancement never produce it.</p>}
    {classFixture && !isFeatureFixture && !isChoiceFixture && <p className="text-sm text-pewter">{sheet.scope.startsWith('bard-') ? 'Isolated Jack of All Trades test fixture. Skill values include the bonus where it applies; confirm a skill check from the action menu.' : 'Isolated Fast Movement test fixture. Its entitlement supplies the unarmored Armor Class. Encounter movement and removing worn chain mail are in the action menu; weapon attacks are unavailable.'} Character creation and advancement never produce it.</p>}
    <dl className="grid gap-3 sm:grid-cols-2">
      <RuleValue label="Proficiency" value={sheet.proficiency} />
      <RuleValue label="Maximum HP" value={sheet.max_hp} />
      <RuleValue label="Passive Perception" value={sheet.passive_perception} score />
      {sheet.speed && <RuleValue label="Speed in feet" value={sheet.speed} score />}
      {Object.entries(sheet.defenses).map(([name,value]) => <RuleValue key={name} label={name} value={value} />)}
    </dl>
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
      <p>{sheet.fall.height_feet === undefined ? 'A declared fall is waiting. Preview it to see why it requires adjudication.' : `A fall of ${sheet.fall.height_feet} feet onto ${sheet.fall.landing === 'water' ? 'water' : 'solid ground'} is waiting.`}</p>
      <p className="text-sm text-pewter">Resolve it from the action menu. The server holds the declaration and rolls the dice.</p>
    </section>}
    {sheet.save_damage && <section aria-label="Declared saving throw">
      <h3 className="font-heading text-gold">Declared saving throw</h3>
      <p>{sheet.save_damage.ability === undefined ? 'A declared effect is waiting. Preview it to see why it requires adjudication.' : `${capitalized(sheet.save_damage.ability)} save against ${sheet.save_damage.dc === undefined ? 'a DC you don’t know' : `DC ${sheet.save_damage.dc}`} for half of ${sheet.save_damage.dice_count}d${sheet.save_damage.die_sides} ${capitalized(sheet.save_damage.damage_type ?? '')} damage is waiting.`}</p>
      <p className="text-sm text-pewter">Make the save from the action menu. The server holds the effect and rolls the dice.</p>
    </section>}
    {!!sheet.resistances?.length && <section aria-label="Damage Resistances" className="wrap-break-word">
      <h3 className="font-heading text-gold">Damage Resistances</h3>
      {sheet.resistances.map(source => <p key={source.id}>{capitalized(source.damage_type)}: {source.name} (ends: {source.ends})<small className="block break-all text-pewter">{source.origin}</small></p>)}
      <p className="text-sm text-pewter">The server halves damage of a resisted type once, rounded down, however many sources you have.</p>
    </section>}
    {isFeatureFixture && <p className="text-sm text-pewter">Isolated class feature test fixture. Its entitlement supplies the Armor Class; character creation and advancement never produce it. It has no supported attack or Focus action. A Barbarian’s Rage can be entered and extended on its encounter turn; while it lasts it gives Resistance, Rage Damage and Advantage on Strength checks and saves. A Fighter, Bard, Cleric or Druid fixture lists its class uses and spell slots; a Fighter’s Second Wind, Action Surge and Indomitable are playable, and a Bard’s Bardic Inspiration and a Druid’s Wild Shape only count and recover. A Short Rest spends Hit Dice and regains one Rage, Second Wind or Wild Shape use, every Action Surge use and, from Bard level 5, every Bardic Inspiration use; a Long Rest regains everything, including Indomitable and spell slots.</p>}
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
    {sheet.economy && <CoinSection economy={sheet.economy} />}
    {sheet.transports && <TransportSection transports={sheet.transports} />}
    {sheet.crafting && <CraftSection crafting={sheet.crafting} />}
    {sheet.spellcasting && <section aria-label="Spellcasting" className="space-y-2">
      <h3 className="font-heading text-gold">Spellcasting</h3>
      {sheet.spellcasting.ability && <p>Casting ability: {sheet.spellcasting.ability} ({sheet.spellcasting.modifier.value >= 0 ? '+' : ''}{sheet.spellcasting.modifier.value})</p>}
      {sheet.spellcasting.spells.map(spell => spell.granted_action
        ? <p key={spell.id}>{spell.label} · Granted action · {spell.choices?.[0]?.label}</p>
        : <p key={spell.id}>{spell.label} · {spell.known ? 'Known' : 'Unknown'} · {spell.prepared ? 'Prepared' : 'Not prepared'} · Components: {spell.components.join(', ')} ({spell.components_available ? 'available' : 'unavailable'}) · {spell.playable === false ? 'Effect unavailable' : spell.slot_levels.length ? `Supported slots: ${spell.slot_levels.join(', ')}` : 'Cantrip: no slot'}</p>)}
      {sheet.spellcasting.choices && <p>Divine Order: {sheet.spellcasting.choices.divine_order} · Magic Initiate ({sheet.spellcasting.choices.magic_initiate_ability}): {sheet.spellcasting.choices.magic_initiate_spell}</p>}
      {!sheet.spellcasting.ability ? null : sheet.scope.endsWith('-spirit-guardians-isolated-fixture') ? <p className="text-sm text-pewter">Isolated Spirit Guardians test fixture. Its entitlement supplies the spell save DC and alignment; character creation and advancement never produce it. Cast it from the action menu on your turn in an encounter.</p> : <p className="text-sm text-pewter">Human Acolyte Cleric creation is supported. Recorded spell choices are listed here; Cure Wounds on self or a prepared willing, conscious adjacent ally outside encounters and Shield of Faith on self are playable with level 1 slots; Detect Magic is playable once per Long Rest through the recorded Magic Initiate free use. A recorded Light cantrip is playable on one object you carry or that is unattended outside encounters. Other effects, conditions and targets remain unavailable.</p>}
    </section>}
    {(sheet.light || sheet.spellcasting?.spells.some(spell => spell.id === 'light' && spell.playable)) && <section aria-label="Active Light">
      <h3 className="font-heading text-gold">Light</h3>
      <p>{sheet.light ? `Light on ${sheet.light_item || 'an object you no longer carry'} (${sheet.light.color}): bright light ${sheet.light.bright_feet} feet and dim light ${sheet.light.dim_feet} feet further. Expires ${formatCampaignSeconds(sheet.light.expires_at)}.` : 'No Light active.'}{sheet.light?.covered && ' Covered: it sheds no light until uncovered.'}</p>
      <p className="text-sm text-pewter">Cast, cover, uncover or dismiss it from the action menu. Edda's sight checks use it only while you carry the uncovered object.</p>
    </section>}
    {sheet.spellcasting && <section aria-label="Concentration and recovery">
      <h3 className="font-heading text-gold">Concentration and recovery</h3>
      <p>{sheet.concentration ? `${concentrationName(sheet.concentration)}${concentrationEffects[sheet.concentration.spell] ?? ''}. Started ${formatCampaignSeconds(sheet.concentration.started_at)}; expires ${formatCampaignSeconds(sheet.concentration.expires_at)}.` : 'No concentration effect active.'}</p>
      <p className="text-sm text-pewter">Confirm quiet downtime or an uninterrupted rest from the action menu. One hour permits spending a d8 Hit Die; only an eight-hour Long Rest restores Cleric slots. Rest interruptions and wider effects remain unavailable.</p>
    </section>}
    <h3 className="font-heading text-gold">Skills</h3>
    <dl className="grid gap-3 sm:grid-cols-2">{Object.entries(sheet.skills).map(([name,value]) => <RuleValue key={name} label={name} value={value} />)}</dl>
    {campaignId && actorId && <ActionPreviewPanel key={`${campaignId}:${actorId}`} campaignId={campaignId} actorId={actorId} sheet={sheet} initialPreview={initialPreview} />}
    {!classFixture && <p className="text-sm text-pewter">Fighter advancement supports level 1 to 2 at 300 earned XP. Choose fixed or rolled HP and retain Defense and the recorded mastery choices. Action Surge supports one extra Action except Magic on your owned active ordinary encounter turn. Select Edda’s bounded Easy Strength (Athletics) DC 10 fixture to open Tactical Mind after a failed check. Ordinary sheet checks still need adjudication; later levels remain unavailable.</p>}
    <h3 className="font-heading text-gold">Resources</h3>
    {sheet.resources.map(resource => <p key={resource.id}>{resource.label}: {resource.current} / {resource.maximum}<small className="block break-all text-pewter">{resource.source_id}</small></p>)}
    {sheet.focus_save_dc && <dl><RuleValue label="Focus save DC" value={sheet.focus_save_dc} score /></dl>}
    {sheet.quivering_palm && <p>Quivering Palm: vibrations in {sheet.quivering_palm.target} until {formatCampaignSeconds(sheet.quivering_palm.expires_at)}. You can end them harmlessly with no action.</p>}
    {sheet.spellbook && <section aria-label="Spellbook">
      <h3 className="font-heading text-gold">Spellbook</h3>
      <p>{sheet.spellbook.size} spellbook, {sheet.spellbook.weight_lb} lb, {sheet.spellbook.pages} pages{sheet.spellbook.appearance ? `; ${sheet.spellbook.appearance}` : ''}{sheet.spellbook.material ? `; ${sheet.spellbook.material}` : ''}. Only you or a creature that casts Identify on it can read it.</p>
      <p>Cantrips: {sheet.spellbook.cantrips.join(', ')}</p>
      <p>Book: {sheet.spellbook.book.join(', ')}</p>
      <p>Prepared ({sheet.spellbook.prepared.length} of {sheet.spellbook.prepared_max}): {sheet.spellbook.prepared.join(', ') || 'none'}</p>
      {sheet.spellbook.signature && <p>Signature Spells (always prepared): {sheet.spellbook.signature.join(', ')}</p>}
      {sheet.spellbook.savant && <p>Evocation Savant (added free): {sheet.spellbook.savant.join(', ')}</p>}
      {sheet.spellbook.mastery && <p>Spell Mastery (always prepared): {sheet.spellbook.mastery.join(', ')}</p>}
      <p className="text-sm text-pewter">Casting these spells is not playable yet.</p>
    </section>}
    <h3 className="font-heading text-gold">Capabilities</h3>
    {sheet.capabilities.map(capability => <p key={capability.id}>{capability.label} ({capability.id === 'tactical-mind' ? 'saved failed-check window only' : capability.playable ? 'supported' : 'read only'})<small className="block break-all text-pewter">{capability.source_id}</small></p>)}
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
