export interface CampaignCreateRequest {
  rules_version?: string;
  name: string;
  description: string;
  genre: string;
  tone: string;
  themes: string[];
  rules_mode?: string;
}

export interface FeatResponse {
  id: string;
  feat_id: string;
  name: string;
  description: string;
  bonus_type: string;
  bonus_value: number;
  prerequisites?: string;
}

export interface SkillResponse {
  id: string;
  skill_id: string;
  name: string;
  description: string;
  base_ability: string;
  points: number;
}

export interface CampaignResponse {
  rules_version?: string;
  id: string;
  name: string;
  description: string;
  genre: string;
  tone: string;
  themes: string[];
  status: string;
  rules_mode: string;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface CampaignListResponse {
  campaigns: CampaignResponse[];
}

export interface CharacterAbility {
  name: string;
  description?: string;
}

export interface DerivedValue { value: number; derivation: { label: string; value: number; source_id: string }[] }
export interface BlessRoll { cast_id: string; die: number }
/** A Halfling's Luck: the d20 that showed a 1 and the roll that replaced it. */
export interface LuckReroll { rolled: number; new?: number }

export interface CheckReceipt {
  bless?: BlessRoll;
  luck?: LuckReroll;
  guidance?: BlessRoll;
  burst_of_ingenuity?: number;
  rules_version: string;
  kind: 'ability-check' | 'saving-throw';
  ability: string;
  skill?: string;
  mode: 'ordinary' | 'advantage' | 'disadvantage';
  dice: { sides: number; value: number; kept: boolean }[];
  modifier: DerivedValue;
  total: number;
  dc?: number;
  /** Class features that gave this roll Advantage. */
  advantage_from?: string[];
  disadvantage_from?: string[];
  automatic_failure?: string;
  /** Indomitable Might: the Strength score replaced this rolled total. */
  indomitable_might?: { rolled_total: number; score: number };
  reliable_talent?: { rolled: number; used: number };
  outcome: 'unknown' | 'success' | 'failure';
  source_ids: string[];
}
// One named source of damage Resistance the character holds.
export interface ResistanceSource { id: string; damage_type: string; name: string; origin: string; ends: string }
// The halving in one instance of damage; before and after are the whole instance.
export interface ResistanceReceipt {
  rules_version: string; before: number; after: number; reason: string; source_ids: string[];
  reduced?: { cast_id: string; damage_type: string; die: number; before: number; after: number };
  shared?: string;
  warmed?: { item: string; dice: number[]; before: number; after: number };
  applied: { damage_type: string; before: number; after: number; resistance_id: string; source: string; origin: string }[];
}
// A server-declared saving throw for half damage. dc is absent when unknown to the player.
export interface PendingSaveDamage { id: string; ability?: string; dc?: number; damage_type?: string; dice_count?: number; die_sides?: number }
export interface SaveDamageReceipt {
  rules_version: string; ability: string; dc?: number; check?: CheckReceipt; auto_fail?: string; outcome: 'success' | 'failure';
  damage_type: string; die_sides: number; dice: number[]; rolled: number; evasion: boolean; save_damage: number;
  resistance?: ResistanceReceipt; damage: number; hp_before: number; hp_after: number;
  /** A failed save the Fighter rerolled; `check` is the new roll that stands. */
  indomitable?: { original: CheckReceipt; bonus: number; uses_before: number; uses_after: number };
  /** A failed save the Monk rerolled with Focus; `check` is the new roll that stands. */
  survivor?: { original: CheckReceipt; focus_before: number; focus_after: number };
  /** A failed save whose d20 Heroic Inspiration rerolled; `check` is the new total. */
  heroic?: { original: CheckReceipt; new_d20: number };
  /** A failed save whose d20 the Rogue's Stroke of Luck turned into 20; `check` is the new total. */
  stroke_of_luck?: { original: CheckReceipt };
  /** A Bardic Inspiration die added to the failed save; `check` holds the new total. */
  bardic_inspiration?: { die: number; roll: number; original: number; total: number };
  /** A failed save a worn Ring of Evasion turned into a success. */
  ring?: { item: string; charge: { conserved?: boolean }; before: number; after: number };
  /** The choices of a failed save whose damage waits; no damage applied yet. */
  waiting?: string[];
  concentration?: EffectReceipt; zero_hp?: ZeroHPReceipt; source_ids: string[];
}
export interface Spellcasting {
 ability: string;
 modifier: DerivedValue;
 choices?: { divine_order: string; cantrips: string[]; prepared_spells: string[]; magic_initiate_cantrips: string[]; magic_initiate_spell: string; magic_initiate_ability: string; magic_initiate_uses: number };
 spells: ListedSpell[];
}
export interface ListedSpell { granted_action?: boolean; playable?: boolean; id: string; label: string; known: boolean; prepared: boolean; components: string[]; components_available: boolean; slot_levels: number[]; source_id: string; choices?: { id: string; label: string; slotless?: boolean }[]; choice_required?: boolean }
/** What a Wish can duplicate: a spell-cast action names the spell and item_id. */
export interface WishSpells { item_id: string; spells: ListedSpell[] }
// One saved spell cohort cast. The server words every outcome.
export interface CohortCastReceipt {
  rules_version: string; kind: string; spell: string; label: string; choice?: string; slot_level: number;
  slots_before: number; slots_after: number; time_before: number; time_after: number;
  before?: Concentration; after?: Concentration; dice?: number[]; total?: number;
  results: { target_id?: string; target: string; outcome: string; hp_before?: number; hp_after?: number }[];
  slow_cast?: { somatic: boolean; percent?: number; failed: boolean; cost_spent: boolean; source_ids: string[] };
  reason: string; source_ids: string[];
}
// spell_label is the spell's name. An older API omits it.
export interface Concentration { id: string; spell: string; recipient_ids?: string[]; spell_label?: string; started_at: number; expires_at: number; spirit_guardians?: SpiritGuardiansEffect }
// The committed operands of a Spirit Guardians cast and its designation.
export interface SpiritGuardiansEffect { slot_level: number; save_dc: number; alignment: string; damage_type: string; unaffected_ids: string[] }
export interface LightEffect { id: string; item_id: string; color: string; started_at: number; expires_at: number; bright_feet: number; dim_feet: number; covered?: boolean }
export interface LightReceipt {
 rules_version: string; kind: string; reason: string; item?: string;
 before?: LightEffect; after?: LightEffect; time: number; source_ids: string[];
}
export interface DetectMagicReceipt {
 rules_version: string; kind: 'spell-cast' | 'detect-magic-study'; spell: string; use: string; reason: string;
 magic_initiate_uses_before: number; magic_initiate_uses_after: number; slots_before: number; slots_after: number;
 before?: Concentration; after?: Concentration; time_before: number; time_after: number;
 presence: boolean; auras: { subject_id: string; subject: string; distance_feet: number; school?: string; origin: string }[]; source_ids: string[];
}
export interface PendingFall { id: string; height_feet?: number; landing?: 'solid' | 'water' }
export interface SheetDoor { id: string; name: string; state?: 'open' | 'closed' }
export interface VesselRepair {
  row: string; repaired: number; hit_points_before: number; hit_points_after: number; hit_points_maximum: number;
  abundant: boolean; price_cp: number; seconds: number; time_before: number; time_after: number; expired?: string;
}
/** What copying a scroll's spell into the owner's spellbook takes. */
export interface ScrollCopy { spell: string; name: string; level: number; dc: number; hours: number; price_cp: number }
export interface SpellbookCopyReceipt extends ScrollCopy { check: CheckReceipt; copied: boolean; time_before: number; time_after: number; expired?: string }
export interface BookSpell { id: string; name: string; level: number; hours: number; price_cp: number }
export type BookWorkKind = 'new' | 'backup' | 'add' | 'write' | 'found' | 'use';
export interface BookOffer { work?: BookWorkKind; spells?: BookSpell[]; use?: boolean; holds?: string[]; reason?: string }
export interface BookWorkReceipt { work: BookWorkKind; spells?: BookSpell[]; hours: number; price_cp: number; lacks?: string[]; time_before: number; time_after: number; expired?: string }
export interface CoinReceipt {
  rules_version: string; kind: string; reason: string; item?: string; quantity?: number;
  included?: boolean; period_id?: string; mark_id?: string; repair?: VesselRepair; copy?: SpellbookCopyReceipt; book?: BookWorkReceipt; source_ids: string[];
}
export interface CraftReceipt {
  rules_version: string; kind: string; reason: string; item: string; day: number; hours: number;
  participants: string[]; completed: boolean; source_ids: string[];
}
export interface SheetCraftOption { product: string; name: string; unavailable?: string; cost_cp?: number; days?: number; assistants?: boolean }
export interface SheetCraftProject {
  id: string; name: string; procedure: string; participants: string[]; started_day: number; workdays: number[];
  required_days?: number; completed: boolean;
}
export interface SheetCraftAssistant { id: string; name: string }
export interface SheetCrafting {
  day: number; options: SheetCraftOption[]; projects: SheetCraftProject[];
  assistants?: SheetCraftAssistant[]; rulings?: { product: string; text: string }[];
}
export interface CraftSelection { assistants?: string[]; day?: number; hours?: number }
export interface TransportReceipt { rules_version: string; kind: string; reason: string; row: string; animals?: string[]; source_ids: string[] }
export interface SheetCargo { item_id: string; name: string; quantity: number; weight: string }
export interface SheetCarrier {
  id: string; name: string; row: string; capacity?: string; weight?: string; cargo: SheetCargo[]; total?: string; limit?: string;
  animals: string[]; hitched_to?: string; out_of_date?: string;
}
export interface SheetGear { item_id: string; name: string; quantity: number; weight?: string; loaded_on?: string; unavailable?: string }
export interface SheetVessel {
  id: string; name: string; row: string; party?: boolean; hit_points: number; hit_points_maximum: number;
  damage_threshold?: number; berth: 'unknown' | 'at-sea' | 'berthed' | 'berthed-abundant';
}
export interface SheetTransports { animals: SheetCarrier[]; vehicles: SheetCarrier[]; vessels: SheetVessel[]; gear: SheetGear[] }
export interface LoadSelection { items: string[]; animals: string[] }
export interface DoorReceipt {
 rules_version: string; kind: string; door_id: string; door: string; before: 'open' | 'closed'; after: 'open' | 'closed';
 distance_feet: number; reach_feet: number; reason: string; source_ids: string[];
}
export interface TravelPlan {
 check_label?: string; check_dc?: number; check_skill?: string;
 pace: 'slow' | 'normal' | 'fast'; maximum_pace: string; distance_feet: number; terrain: string; good_road: boolean;
 miles_per_hour: number; seconds: number; effects: string[];
}
export interface TravelReceipt {
 foraging?: { rations_granted: number };
 check?: CheckReceipt;
 rules_version: string; kind: string; reason: string; route_id: string; from_id: string; from: string; to_id: string; to: string;
 plan: TravelPlan; time_before: number; time_after: number; day_travel_before: number; day_travel_after: number;
 expired?: Concentration; source_ids: string[];
}
export interface DeathSaves { successes?: number; failures?: number; stable?: boolean; dead?: boolean }
export interface ZeroHPReceipt {
  bless?: BlessRoll;
  luck?: LuckReroll;
 rules_version: string; event: 'dropped-to-0' | 'massive-damage' | 'turned-to-dust' | 'damage-at-0' | 'death-save' | 'stable-recovery' | 'unconscious-repair' | 'ally-stabilize' | 'ally-healing' | 'death-ward' | 'aura-of-life' | 'hit-point-maximum-0' | 'host-dies' | 'astral-form-ends'; reason: string;
 damage?: number; critical?: boolean; remaining?: number; die?: number; outcome?: string; recovery_hours?: number;
 hp_before: number; hp_after: number; max_hp: number; before: DeathSaves; after: DeathSaves;
 time_before?: number; time_after?: number; source_ids: string[];
 // An ally's aid: the helper, its Wisdom (Medicine) check, and the Death
 // Saving Throw that starts the player's next turn when still dying.
 helper_id?: string; helper?: string; modifier?: number; total?: number; dc?: number; healing?: HealingReceipt; death_save?: ZeroHPReceipt;
}
export interface FallReceipt {
 rules_version: string; height_feet: number; landing: 'solid' | 'water';
 dice_count: number; dice: number[]; rolled: number; halved: boolean; slow_fall?: number; feather_fall?: boolean;
 /** The worn Ring of Feather Falling that softened the fall. */
 ring?: string; damage: number; damage_type: string;
 hp_before: number; hp_after: number; prone_before: boolean; prone_after: boolean;
 resistance?: ResistanceReceipt;
 water_check?: CheckReceipt; concentration?: EffectReceipt; zero_hp?: ZeroHPReceipt; source_ids: string[];
}
export interface EffectReceipt {
 exhaustion?: { before: number; after: number };
 action_surge_before?: number; action_surge_after?: number;
 rules_version: string; kind: string; reason: string;
 before?: Concentration; after?: Concentration;
 time_before: number; time_after: number;
 slots_before: number; slots_after: number; hp_before: number; hp_after: number;
 hit_dice_before: number; hit_dice_after: number; healing_die?: number;
 /** Hit Dice a Short Rest rolled, in order. */
 healing_dice?: number[];
 /** The one event a completed rest emits. */
 recharge?: { event: string; action_id: string; completed_at: number };
 /** Rage uses the rest recovered. */
 rage?: { before: number; after: number };
 /** Other class uses and spell slots the rest recovered. */
 recovered?: { id: string; label: string; before: number; after: number }[];
 /** The Monk's Focus Points and, after a Long Rest, Wholeness of Body uses the rest recovered. */
 focus?: { before: number; after: number };
 wholeness_of_body?: { before: number; after: number };
 /** Interruptions a Long Rest resumed after, or the hours after which it stopped. */
 resumed?: number; stopped_after_hours?: number;
 check?: CheckReceipt; source_ids: string[];
}
export interface SpellReceipt {
 rules_version: string;
 kind: 'spell-cast';
 spell: string;
 target_id: string;
 target: string;
 slot_level: number;
 slots_before: number;
 slots_after: number;
 dice: number[];
 modifier: DerivedValue;
 rolled_healing: number;
 healing: number;
 hp_before: number;
 hp_after: number;
 source_ids: string[];
}
// A casting attempt waiting for a Counterspell decision.
export interface PendingCast { id: string; spell: string; slot_level: number; target_id: string; reactor_id: string; reactor: string; started_at: number }
export interface CounterspellReceipt {
  rules_version: string; status: 'pending' | 'resolved' | 'countered' | 'abandoned'; reason: string; attempt_id: string;
  reactor_id: string; reactor: string; reacted: boolean; slot_level: number; slots_before: number; slots_after: number;
  check?: CheckReceipt; spell?: SpellReceipt; source_ids: string[];
}
export interface ClassAction { kind: string; entry_id?: string; slot_level?: number; label: string }

export interface CharacterSheetProjection {
  starting_scores?: string;
  origin_results?: string[];
  creation_choices?: { kind: string; entry_id: string; label: string }[];
  // Actions the character's species gives, and clockwork devices in reach.
  species_actions?: { kind: string; entry_id: string; label: string }[];
  // Actions the character's class features give; a preview says whether one can be taken now.
  class_actions?: ClassAction[];
  // What the character can do with its adventuring gear, and with what it left within reach.
  gear_actions?: ClassAction[];
  // The Beasts a Druid may learn in place of a known Wild Shape form on a Long Rest.
  wild_shape_options?: { id: string; label: string }[];
  // Cantrips a High Elf may take in place of its own on a Long Rest.
  lineage_cantrips?: { id: string; name: string }[];
  paladin_replacement?: { from: { id: string; label: string }[]; to: { id: string; label: string }[] };
  // The feat selection fixture's grants: the saved feat or why none is open.
  feat_grants?: FeatGrantStatus[];
  spellbook?: { size: string; weight_lb: number; pages: number; appearance?: string; material?: string; cantrips: string[]; book: string[]; prepared: string[]; prepared_max: number; signature?: string[]; savant?: string[]; mastery?: string[]; /** The book isn't with the Wizard. */ away?: boolean; /** Learned while no book was at hand. */ unwritten?: string[]; /** Prepared, but not in the current book. */ remembered?: string[]; source_ids: string[] };
  coverage: RulesCoverage;
  pending_cast?: PendingCast;
 concentration?: Concentration;
  light?: LightEffect;
  light_item?: string;
  fall?: PendingFall;
  save_damage?: PendingSaveDamage;
  resistances?: ResistanceSource[];
  senses?: { id: string; label: string; feet: number; source: string }[];
  economy?: SheetEconomy;
  transports?: SheetTransports;
  crafting?: SheetCrafting;
  death_saves?: DeathSaves;
  prone?: boolean;
  doors?: SheetDoor[];
  travel_paces?: TravelPlan['pace'][];
  spellcasting?: Spellcasting;
  rules_version: string;
  scope: string;
  /** Each class of a character that has more than one. */
  classes?: { class: string; label: string; level: number; subclass?: string; ability?: string; modifier?: DerivedValue }[];
  abilities: Record<string, { score: number; modifier: DerivedValue }>;
  proficiency: DerivedValue;
  saves: Record<string, DerivedValue>;
  skills: Record<string, DerivedValue>;
  passive_perception: DerivedValue & { unavailable?: string[] };
  heroic_inspiration?: boolean;
  // Set only for a build whose walking Speed the server derives.
  speed?: DerivedValue;
  // Temporary Hit Points and a live Fly spell's Fly Speed, when present.
  temporary_hp?: number;
  exhaustion?: number;
  temporary_hp_offer?: number;
  /** A roll that waits for the player's answer: `text` says which, `choices` are the answers the server offers. `ability` and `dc` are only filled in for the character's own saving throw, and `total` is 0 for another creature's roll. */
  failed_save?: { ability: string; total: number; dc?: number; text: string; choices: { kind: string; entry_id: string; label: string }[] };
  fly_speed?: number;
  climb_speed?: number;
  swim_speed?: number;
  // How far and how high the character jumps, in feet.
  jumps?: { ability: string; long: number; high: number; standing_long: number; standing_high: number };
  languages?: string[];
  // Trusted size, one category larger while an Enlarge lasts; the live Enlarge cast.
  size?: string;
  enlarged_by?: string;
  // What the worn armor and Shield cost their wearer, one line each.
  armor_penalties?: string[];
  // The curses on the character and what each does.
  curses?: { name: string; effect: string; source_id: string }[];
  // What a return from the dead still costs on D20 Tests, and what raising the long dead
  // costs the caster.
  raise_dead_penalty?: number;
  strain?: string;
  // The isolated Monk's Focus save DC, from Monk level 2.
  focus_save_dc?: DerivedValue;
  // The creature the isolated Open Hand Monk's Quivering Palm vibrations are in, from Monk level 17.
  quivering_palm?: { target_id: string; target: string; started_at: number; expires_at: number };
  // The isolated Monk's class level, which sets how many strikes a Flurry of Blows makes.
  monk_level?: number;
  hp: DerivedValue;
  max_hp: DerivedValue;
  defenses: Record<string, DerivedValue>;
  resources: { id: string; label: string; current: number; maximum: number; source_id: string }[];
  bard_level_choices?: CasterLevelChoice[];
  /** The classes an earned level can be taken in, the character's own first. */
  class_options?: ClassLevelOption[];
  // Exact, server-offered choices for a Cleric advancement fixture.
  cleric_level_choices?: CasterLevelChoice[];
  // Exact, server-offered choices for a Sorcerer advancement fixture.
  sorcerer_level_choices?: CasterLevelChoice[];
  wizard_level_choices?: CasterLevelChoice[];
  // Exact, server-offered choices for the isolated casting Warlock's next level.
  warlock_level_choices?: CasterLevelChoice[];
  druid_level_choices?: CasterLevelChoice[];
  // Exact, server-offered choices for the isolated casting Ranger's next level.
  ranger_level_choices?: CasterLevelChoice[];
  barbarian_level_choices?: CasterLevelChoice[];
  ranger_swap?: CasterLevelChoice;
  fighter_mastery_options?: string[];
  capabilities: { id: string; label: string; source_id: string; playable: boolean }[];
  // The familiar at the character's scene: what it does in a fight when told to, and the
  // attacks that Pact of the Chain lets it make in the character's place.
  familiar?: { name: string; orders?: { id: string; what: string }[]; strikes?: string[] };
  progression: { current_xp: number; level_xp: number; next_level_xp: number; source_id: string };
}
export interface RulesCoverage {
  rules_version: string;
  status: 'partial';
  full_support: false;
  qualified_register_entries: number;
  register_entries: number;
  planned_character_scopes: number;
  planned_world_scopes: number;
  planned_spell_item_scopes: number;
  supported_scope: string;
}
export interface CharacterResponse {
  rules_version?: string;
  sheet?: CharacterSheetProjection;
  sheet_unavailable?: string;
  id: string;
  campaign_id: string;
  user_id: string;
  name: string;
  description: string;
  stats: Record<string, unknown>;
  hp: number;
  max_hp: number;
  experience: number;
  level: number;
  status: string;
  abilities: CharacterAbility[];
  current_location_id?: string;
  /** The saved name is blank and this server can save a new one. Older servers omit it. */
  needs_name?: boolean;
  /** The check an SRD 5.2.1 storyteller waits for. */
  asked_check?: AskedCheck;
  /** The fight an SRD 5.2.1 storyteller put in front of the character. It lasts until the next story turn. */
  staged_fight?: StagedFight;
}

export interface StagedFight {
  foes: { id: string; name: string }[];
  /** They fight beside the character and join by themselves. */
  allies?: { id: string; name: string }[];
  distance_feet: number;
  light: 'bright' | 'dim';
  /** Set when the fight takes place underwater. */
  underwater?: 'calm' | 'strong-current';
}

/** An ability check or saving throw the story asked for and has not taken up yet. The server never sends its DC. */
export interface AskedCheck {
  kind: 'ability-check' | 'saving-throw';
  ability: string;
  skill?: string;
  label: string;
  reason: string;
  /** What else the player knows about the check, one sentence each. */
  circumstances?: string[];
  status: 'waiting' | 'success' | 'failure';
  /** Absent while waiting, or when a condition failed the check without a roll. */
  total?: number;
}

export interface CharacterRenameRequest {
  character_id: string;
  name: string;
}

export interface LocationConnectionResponse {
  from_location_id?: string;
  to_location_id: string;
  description: string;
  bidirectional: boolean;
  travel_time: string;
}

export interface LocationResponse {
  id: string;
  campaign_id: string;
  name: string;
  description: string;
  region: string;
  location_type: string;
  properties: Record<string, unknown>;
  connections: LocationConnectionResponse[];
}

export interface NPCResponse {
  id: string;
  campaign_id: string;
  name: string;
  description: string;
  personality: string;
  disposition: number;
  faction_id?: string;
  faction?: string;
  alive: boolean;
  hp?: number;
  stats: Record<string, unknown>;
  properties: Record<string, unknown>;
}

export interface QuestObjectiveResponse {
  id: string;
  description: string;
  completed: boolean;
  order_index: number;
}

export interface QuestResponse {
  id: string;
  campaign_id: string;
  parent_quest_id?: string;
  title: string;
  description: string;
  quest_type: string;
  status: string;
  objectives: QuestObjectiveResponse[];
}

export interface ItemResponse {
  can_consult?: boolean;
  can_change_armor?: boolean;
  can_write?: boolean;
  can_unpack?: boolean;
  can_crush_summons?: boolean;
  tool_tasks?: string[];
  clothing_traits?: string[];
  id: string;
  campaign_id: string;
  player_character_id?: string;
  name: string;
  description: string;
  item_type: string;
  rarity: string;
  properties: Record<string, unknown>;
  equipped: boolean;
  quantity: number;
  /** The spells its owner can cast from it; slot_levels holds the levels it casts at. */
  spells?: ListedSpell[];
  /** Set on a scroll its owner, a Wizard, can copy into a spellbook. */
  spellbook_copy?: ScrollCopy;
  /** What its owner, a Wizard, can do with a blank Book, a spellbook or written spells. */
  wizard_book?: BookOffer;
  /** Set for a magic item Edda plays. */
  magic_item?: {
    id: string;
    gives: string;
    worn?: boolean;
    held?: boolean;
    needs_attunement?: boolean;
    attuned?: boolean;
    /** What it has left and holds, known only to whoever is attuned to it. */
    charges?: number;
    max_charges?: number;
    usable?: boolean;
    /** The pounds above which this broom or carpet flies slower. */
    heavy_load?: number;
    /** What an item that stores spells holds, with room for more levels. */
    stores?: { levels: number; room: number; spells: string[] };
  };
}

export interface SessionLogEntry {
  turn_number: number;
  player_input: string;
  input_type: string;
  llm_response: string;
  choices?: string[];
  resolution_events?: ResolutionEvent[];
  created_at: string;
}

export interface SessionHistoryResponse {
  entries: SessionLogEntry[];
}

export interface ActionRequest {
  action_id?: string;
  input: string;
}

export interface StateChange {
  entity_type: string;
  entity_id: string;
  change_type: string;
  details: Record<string, unknown>;
}

export interface ResolutionEvent {
  type: string;
  label: string;
  outcome: string;
  details: Record<string, unknown>;
}

export interface TurnResult {
  action_id?: string;
  recovered?: boolean;
  turn_number?: number;
  narrative: string;
  state_changes: StateChange[];
  resolution_events: ResolutionEvent[];
  combat_active: boolean;
}

export type TurnResponse = TurnResult;

export interface WebSocketMessageEnvelope<TPayload = unknown> {
  type: string;
  payload: TPayload;
  timestamp: string;
}

export interface WebSocketChunkPayload {
  text: string;
}

export interface WebSocketErrorPayload {
  action_id?: string;
  error: string;
}

export interface WebSocketStatusPayload {
  stage: string;
  tool?: string;
  description: string;
}

// Journal types

export interface SessionSummaryResponse {
  id: string;
  campaign_id: string;
  from_turn: number;
  to_turn: number;
  summary: string;
  created_at: string;
}

export interface JournalEntryResponse {
  id: string;
  campaign_id: string;
  title: string;
  content: string;
  created_at: string;
  updated_at: string;
}


export interface CampaignProfile {
  genre: string;
  tone: string;
  themes: string[];
  world_type: string;
  danger_level: string;
  political_complexity: string;
}

// One level 1 character's species and class choices: option IDs from
// CreationCatalogue.
export interface StartingChoices {
  species?: string;
  lineage?: string;
  species_skill?: string;
  spell_ability?: string;
  alignment: string;
  size: string;
  class_skills: string[];
  style?: string;
  masteries?: string[];
  expertise?: string[];
  order?: string;
  instruments?: string[];
  tool?: string;
  language?: string;
  invocation?: string;
  cantrips?: string[];
  book?: string[];
  prepared?: string[];
}

export interface CreationOption {
  id: string;
  name: string;
  summary?: string;
}

export interface CreationPick {
  field: string;
  label: string;
  count: number;
  list: boolean;
  options: CreationOption[];
  within?: string;
  extra?: { option: string; count: number };
}

// GET /campaigns/start/creation-options: what each species and class chooses at
// level 1. A species' spells are the ones it always has, by lineage or under ''
// for every lineage; hit_points is what it adds to the level 1 maximum.
export interface CreationCatalogue {
  species: { id: string; name: string; summary: string; hit_points?: number; picks: CreationPick[]; spells?: Record<string, string[]> }[];
  classes: { id: string; name: string; hit_die: number; background: string; abilities: Record<string, number>; summary: string; picks: CreationPick[] }[];
  backgrounds: { id: string; name: string; skills: string[]; tool?: string; abilities: string[] }[];
  alignments: CreationOption[];
  human_skills: CreationOption[];
  notes: string[];
}

export interface CharacterProfile {
  rules_choices?: { origin: string; class: string; background: string; equipment?: 'a' | 'b'; choices?: StartingChoices };
  name: string;
  concept: string;
  background: string;
  personality: string;
  motivations: string[];
  strengths: string[];
  weaknesses: string[];
}

export interface CampaignProposal {
  name: string;
  summary: string;
  profile: CampaignProfile;
}

export type StartupInterviewResponse<TProfile> =
  | {
      session_id: string;
      message: string;
      done: false;
      profile?: undefined;
    }
  | {
      session_id: string;
      message: string;
      done: true;
      profile: TProfile;
    };

export type CampaignInterviewResponse = StartupInterviewResponse<CampaignProfile>;

export interface CampaignInterviewStepRequest {
  session_id: string;
  input: string;
}

export interface GenerateCampaignProposalsRequest {
  genre: string;
  setting_style: string;
  tone: string;
}

export interface GenerateCampaignProposalsResponse {
  proposals: CampaignProposal[];
}

export interface GenerateCampaignNameRequest {
  campaign_profile: CampaignProfile;
}

export interface GenerateCampaignNameResponse {
  name: string;
}

export type CharacterInterviewResponse = StartupInterviewResponse<CharacterProfile>;

export interface CharacterInterviewStartRequest {
  rules_version?: string;
  campaign_profile: CampaignProfile;
}

export interface CharacterInterviewStepRequest {
  session_id: string;
  input: string;
}

export interface OpeningSceneResponse {
  narrative: string;
  choices: string[];
}

export interface StarterItem {
  name: string;
  description?: string;
  item_type?: string;
  rarity?: string;
  properties?: Record<string, unknown>;
  equipped?: boolean;
  quantity?: number;
}

export interface StarterKnownFact {
  fact: string;
  category?: string;
}

export interface StarterRelationship {
  target_entity_type: string;
  target_entity_id: string;
  relationship_type: string;
  description?: string;
  strength?: number;
}

export interface CharacterSpawnPackage {
  items?: StarterItem[];
  known_facts?: StarterKnownFact[];
  relationships?: StarterRelationship[];
}

export interface BuildWorldRequest {
  rules_version?: string;
  name: string;
  summary: string;
  profile: CampaignProfile;
  character_profile: CharacterProfile;
  rules_mode?: string;
  spawn_package?: CharacterSpawnPackage;
  // Takes the saved creation trinket roll; omit it to take none.
  trinket?: CreationTrinketSelection;
}

export interface CreationChoiceReceipt {
  rules_version: string;
  kind: string;
  class: string;
  class_level: number;
  choice: string;
  name: string;
  items?: { id: string; name: string; item_type: string; quantity: number }[];
  gold_pieces?: number;
  grant_ids?: string[];
  source_ids: string[];
  reason: string;
  feat?: FeatSelection;
}

export interface InitiateOption { id: string; name: string }
/** Magic Initiate spells of one list. `chosen` holds a saved feat's two cantrips, then its level 1 spell. */
export interface InitiateOptions { list: string; cantrips: InitiateOption[]; spells: InitiateOption[]; chosen?: InitiateOption[] }
export interface FeatGrantStatus { initiate_spells?: InitiateOptions[]; grant: string; label: string; feat?: string; name?: string; category?: string; increases?: string; detail?: string; compose?: string[]; source_id: string; unavailable?: string }
export interface FeatSelection {
  grant: string; grant_label: string; feat: string; category: string; increases?: Record<string, number>;
  proficiencies?: string[]; magic_initiate?: { list: string; ability: string; cantrips: string[]; spell: string };
  scores_before?: Record<string, number>; scores_after?: Record<string, number>; max_hp_before: number; max_hp_after: number;
}

export interface CreationTrinketSelection {
  roll_id: string;
  expected_revision: string;
  choice?: string;
}

export interface TrinketReceipt {
  rules_version: string;
  die: number;
  printed: string;
  id: string;
  description: string;
  size: string;
  choices?: string[];
  choice?: string;
  source_ids: string[];
}

export interface CreationTrinketRoll {
  roll_id: string;
  expected_revision: string;
  receipt: TrinketReceipt;
}

export interface CreationTrinketOffer {
  rules_version: string;
  can_roll: boolean;
  reason?: string;
  expected_revision: string;
  roll?: CreationTrinketRoll;
  source_ids: string[];
}

export interface BuildWorldResponse {
  campaign: CampaignResponse;
  opening_scene: OpeningSceneResponse;
}

// NPC Panel types
export interface EncounteredNPCResponse {
  id: string;
  campaign_id: string;
  name: string;
  description: string;
  disposition?: number;
  alive: boolean;
  faction_id?: string;
}

export interface DialogueEntry {
  turn_number: number;
  player_input: string;
  llm_response: string;
  created_at: string;
}

// Facts/Lore types
export interface FactResponse {
  id: string;
  campaign_id: string;
  fact: string;
  category: string;
  source: string;
  superseded_by?: string;
  player_known: boolean;
  created_at: string;
}

// Codex types
export interface LanguageResponse {
  id: string;
  campaign_id: string;
  name: string;
  description: string;
  player_known: boolean;
  created_at: string;
}

export interface CultureResponse {
  id: string;
  campaign_id: string;
  name: string;
  language_id?: string;
  belief_system_id?: string;
  player_known: boolean;
  created_at: string;
}

export interface BeliefSystemResponse {
  id: string;
  campaign_id: string;
  name: string;
  player_known: boolean;
  created_at: string;
}

export interface EconomicSystemResponse {
  id: string;
  campaign_id: string;
  name: string;
  player_known: boolean;
  created_at: string;
}

// Relationships types
export interface RelationshipResponse {
  id: string;
  campaign_id: string;
  source_entity_type: string;
  source_entity_id: string;
  target_entity_type: string;
  target_entity_id: string;
  relationship_type: string;
  description: string;
  strength?: number;
  player_aware: boolean;
  created_at: string;
}

export interface QuestNoteResponse {
  id: string;
  quest_id: string;
  content: string;
  created_at: string;
  updated_at: string;
}

export interface QuestHistoryEntry {
  id: string;
  quest_id: string;
  snapshot: string;
  created_at: string;
}

// Map types
export interface MapLocationResponse {
  id: string;
  campaign_id: string;
  name: string;
  description: string;
  region: string;
  location_type: string;
  player_visited: boolean;
  player_known: boolean;
}

export interface MapDataResponse {
  locations: MapLocationResponse[];
  connections: LocationConnectionResponse[];
}

export interface SavePointResponse {
  id: string;
  campaign_id: string;
  name: string;
  turn_number: number;
  is_auto: boolean;
  created_at: string;
}

export interface CampaignTimeResponse {
  day: number;
  hour: number;
  minute: number;
}

export type CoinDenomination = 'pp' | 'gp' | 'ep' | 'sp' | 'cp';
export type Coins = Record<CoinDenomination, number>;
export interface CoinTender { paid: Coins; change: Coins; received: Coins }
export interface CoinPurse { coins: Coins; value_cp: number; count: number; weight_pounds_numerator: number; weight_pounds_denominator: number }
// story marks what the storyteller asked for or put on offer, not the owner.
export interface PendingCharge { id: string; label: string; price_cp: number; story?: boolean }
export interface SheetOffer { id: string; direction: 'sells' | 'buys'; name: string; price_cp?: number; unavailable?: string; story?: boolean }
export interface Provision { id: string; name: string; price_cp: number; inclusion?: boolean }
export interface SheetLifestyle {
  period_id: string; unit: 'week' | 'month'; days: number; choice?: string;
  options: { id: string; name: string; daily_price_cp: number; period_price_cp?: number }[];
  included_rows?: string[];
}
export interface SheetEconomy {
  purse?: CoinPurse; purse_unavailable?: string; charge?: PendingCharge;
  offers?: SheetOffer[]; lifestyle?: SheetLifestyle; provisions?: Provision[];
}
export interface ActionIntent {
  actor_id: string;
  kind: string;
  ability?: string;
  skill?: string;
  entry_id?: string;
  /** The owned item a spell is cast from. */
  item_id?: string;
  /** The linked companion whose space a spell is cast from; the caster's own when absent. */
  cast_from?: string;
  /** The owned item that takes the spell instead of its effect, such as a Ring of Spell Storing. */
  into_item?: string;
  /** Uses the item with the Bonus Action of a Thief's Fast Hands. */
  fast_hands?: boolean;
  slot_level?: number;
  quantity?: number;
  coins?: CoinTender;
  load?: LoadSelection;
  craft?: CraftSelection;
}
// What the campaign owner answers about the scene so a spell can resolve.
export interface SceneForm {
  actor_id: string;
  location_id: string;
  // The spell, or another power such as Nature's Sanctuary, and what the caster
  // chose for it.
  spell: string;
  choice?: string;
  slot_level?: number;
  // The item the spell is cast from, when it changes the size of the area.
  item_id?: string;
  // The linked companion whose space the spell is cast from.
  cast_from?: string;
  title: string;
  help: string;
  revision: string;
  // The spell can't be used until these are answered.
  needed: boolean;
  fields: {
    id: string; label: string; kind: 'many' | 'one' | 'number' | 'text';
    // Only options also chosen for this field apply.
    within?: string;
    // Asked only while this option of that field is chosen.
    when?: { field: string; option: string };
    options?: { id: string; label: string; detail?: string }[];
    min?: number; max?: number; optional?: boolean; value?: string[];
    // The text names one of stat_blocks.
    stat_block?: boolean;
    // The player decides this, such as what a corpse is asked. The storyteller doesn't answer it.
    player?: boolean;
  }[];
  stat_blocks?: string[];
  // What the player has to tell the storyteller before it can answer.
  asks?: string;
}

export interface ActionPreview {
  scene_form?: SceneForm;
  heightened_recipients?: { limit: number; targets: { id: string; label: string }[] };
  careful_recipients?: { limit: number; targets: { id: string; label: string }[] };
  // What an Evoker may still add to this cast.
  evoker?: { sculpt?: { limit: number; targets: { id: string; label: string }[] }; overchannel?: string };
  encounter?: Encounter;
  intent: ActionIntent;
  rules_version: string;
  expected_revision: string;
  available: boolean;
  reason?: string;
  modifier?: DerivedValue;
  targets: { id: string; label: string; distance_feet?: number; reach_feet?: number; unavailable_reason?: string; prayer_hit_dice?: number }[];
  // Set when the action takes several of the offered targets.
  max_targets?: number;
  /** The spaces this spell can be cast from, when there is more than the caster's own. */
  origins?: { id: string; label: string; unavailable_reason?: string }[];
  // Whether the confirmation names one of the targets; absent on an action without one.
  target_choice?: 'required' | 'optional';
  // Hit Points the entry divides among the offered targets: Preserve Life.
  share_pool?: number;
  // Other entries for the same action, each with its own preview.
  choices?: { kind: string; entry_id: string; label: string }[];
  // Creatures a Hunter's Superior Hunter's Prey may also harm on this attack.
  prey_targets?: { id: string; label: string }[];
  options: string[];
  costs: { resource_id: string; amount: number }[];
  cost_status: 'requires-adjudication' | 'fixture-only' | 'encounter' | 'coins' | 'none';
  source_ids: string[];
}

export interface ChapterTurn {
  log_id: string;
  attempt_id?: string;
  turn_number: number;
  player_input: string;
  narrative: string;
}
export interface ChapterRevisionResponse {
  id: string;
  chapter_id: string;
  request_id: string;
  revision: number;
  status: 'generating' | 'completed' | 'failed';
  content: string;
  error: string;
  prompt_version: string;
  created_at: string;
}
export interface ChapterResponse {
  id: string;
  campaign_id: string;
  from_turn: number;
  to_turn: number;
  source_hash: string;
  source_turns: ChapterTurn[];
  knowledge_boundary: string;
  rules_version: string;
  rules_mode: string;
  created_at: string;
  revisions: ChapterRevisionResponse[];
}

export interface AttackReceipt {
  bless?: BlessRoll;
  /** The Bardic Inspiration die a creature added to its missed roll, included in the total. */
  inspiration?: { die: number; sides: number };
  luck?: LuckReroll;
 rules_version: string;
 kind: 'martial-attack';
 weapon: string;
 target_id: string;
 target: string;
 die: number;
 modifier: DerivedValue;
 total: number;
 outcome: string;
 damage_dice: number[];
 damage_modifier: number;
 /** Rage Damage included in damage_modifier. */
 rage_damage?: number;
 damage: number;
 damage_type: string;
 resistance?: ResistanceReceipt;
 mastery?: MasteryReceipt;
 /** Extra damage dice included in damage. */
 sneak_attack?: ExtraDamagePart;
 /** Separate damage parts, not included in damage. */
 radiant_strikes?: ExtraDamagePart;
 true_strike?: ExtraDamagePart;
 enlarge?: ExtraDamagePart;
 minor_elementals?: ExtraDamagePart;
 divine_strike?: ExtraDamagePart;
 hunters_mark?: ExtraDamagePart;
 cunning_strike?: CunningStrikeReceipt;
 knock_out?: KnockOutReceipt;
 /** The weapon dice Great Weapon Fighting counted 1s and 2s as 3s on (raw is what was rolled), and the two rolls of Savage Attacker; chosen is 0 while the choice waits. Both are included in damage. */
 great_weapon_fighting?: WeaponDamageRoll;
 savage_attacker?: { rolls: WeaponDamageRoll[]; chosen: number };
 disadvantage?: string[];
 source_ids: string[];
}

export interface WeaponDamageRoll { dice: number[]; raw?: number[] }

export interface ExtraDamagePart {
 dice: number[];
 damage: number;
 damage_type?: string;
 taken?: number;
}

export interface MasteryReceipt {
 property: 'sap' | 'graze' | 'push' | 'slow' | 'topple' | 'vex';
 weapon: string;
 applied: boolean;
 effect: string;
 /** A Graze miss's damage. */
 damage?: number;
 damage_type?: string;
 /** Topple's Constitution saving throw. */
 dc?: number;
 source_ids: string[];
}

export interface CunningStrikeReceipt {
 /** The chosen effects, joined with +, the first one's fields below. */
 effect: string;
 forgone: number;
 dc?: number;
 applied: boolean;
 moved_feet?: number;
 note: string;
 source_ids: string[];
 effects?: { effect: string; applied: boolean; moved_feet?: number; note: string }[];
}

/** A melee hit that left its target at 1 Hit Point instead of 0. applied is false for a creature immune to the Unconscious condition. */
export interface KnockOutReceipt {
 applied: boolean;
 immune?: boolean;
 /** Campaign second the creature's Short Rest started. */
 rest_started_at?: number;
 effect: string;
 source_ids: string[];
}

export interface HealingReceipt {
 rules_version: string;
 kind: 'consumable-use';
 item_id: string;
 item: string;
 target_id: string;
 target: string;
 dice: number[];
 bonus: number;
 rolled_healing: number;
 healing: number;
 hp_before: number;
 hp_after: number;
 quantity_before: number;
 quantity_after: number;
 source_ids: string[];
}

export interface DelayedDamage {
  cast_id: string; spell: string; caster_id: string; target_id: string; target: string; phase: 'target-turn-end';
  due_round: number; due_turn: number; status: 'pending' | 'due' | 'resolved' | 'unavailable';
  dice?: number[]; damage?: number; damage_type: string; reason?: string; resistance?: ResistanceReceipt;
}
export interface AcidArrowReceipt {
  rules_version: string; kind: 'spell-cast'; spell: 'acid-arrow'; slot_level: number; slots_before: number; slots_after: number;
  attack: Omit<AttackReceipt, 'kind'> & { kind: 'spell-cast' }; delayed?: DelayedDamage;
}
export interface Emanation {
 cast_id: string; caster_id: string; unaffected_ids: string[]; expires_at: number;
 save_dc: number; damage_type: string; damage_dice: number; inside: string[]; revision: number;
}
// A creature's saving throw. It carries no creature die, modifier, total or HP.
export interface EmanationSaveReceipt {
 rules_version: string; spell: 'spirit-guardians'; cast_id: string;
 trigger: 'emanation-reaches-creature' | 'creature-enters' | 'creature-ends-turn-inside';
 turn: { encounter_id: string; round: number; turn_owner_id: string; turn_sequence: number };
 creature_id: string; creature: string; save_dc: number; outcome: 'success' | 'failure';
 damage_type: string; damage_dice: number[]; rolled_damage: number; damage: number; reason: string; source_ids: string[];
 resistance?: ResistanceReceipt;
}
export interface SpeedReceipt {
 rules_version: string; cast_id: string; creature_id: string; creature: string; halved: boolean; base_speed: number;
 speed: DerivedValue; speeds: Record<string, number>; moved_feet: number; feet_left: number; reason: string; source_ids: string[];
}
// Recorded only when Advantage or Disadvantage touched the player's Initiative roll.
export interface InitiativeRoll {
 mode: 'ordinary' | 'advantage' | 'disadvantage'; dice: { sides: number; value: number; kept: boolean }[];
 advantage?: string[]; disadvantage?: string[]; luck?: LuckReroll; source_ids: string[];
}
/** The player's open Savage Attacker choice: no damage has applied yet. */
export interface SavageWindow {
 target_id: string; entry: string; weapon: string;
 attack: { weapon: string; outcome: string; total: number; damage_modifier: number; savage_attacker: { rolls: WeaponDamageRoll[]; chosen: number } };
}
/** The player's open choice on its own failed roll: the miss or failure has no effect yet. */
export interface RollWindow {
 action: 'weapon-attack' | 'spell-attack' | 'spell-damage' | 'hide' | 'escape' | 'landing' | 'sleight'; options: string[]; target_id?: string;
 seeking?: { cast_id: string; spell_id: string; slot: number; level: number; range_feet: number };
 empowered?: { cast_id: string; spell_id: string; slot: number; level: number; range_feet: number; limit: number; sides: number };
 attack?: { weapon: string; outcome: string; total: number; die: number; d20s?: number[]; damage_dice?: number[]; damage_type?: string };
 check?: { total: number; outcome: string; skill?: string };
}
export interface Encounter {
 emanation?: Emanation;
 delayed?: DelayedDamage[];
 /** Why the player's last Rage ended. */
 rage_ended?: string;
 /** The turns Time Stop still gives after this one. Running: this turn is one of them. */
 time_stop?: { left: number; running?: boolean };
 /** Alert's Initiative Swap waits between rolling Initiative and the first turn. */
 alert_swap?: boolean;
 // A pending reaction is an opportunity attack, or with deflect or cutting_words an NPC hit waiting for Deflect Attacks or Cutting Words,
 // or with shield an NPC hit waiting for Shield, or with improve_fate an NPC hit waiting for Boon of Fate's Improve Fate, or with damaged an NPC hit already taken that Hellish Rebuke or Retaliation can answer,
 // or with familiar_ward a hit on the player's familiar waiting for Investment of the Chain Master's Resistance,
 // or with charm an effect the player failed to save against, which waits for a Bard's Countercharm.
 // With leaving, the hit is the Opportunity Attack the player's own step provoked, on the player's turn and before that step.
 reaction?: { available: boolean; pending?: { id: string; target_id: string; weapon_id: string; form?: string; space_revision: string; leaving?: boolean; /** Gloves of Missile Snaring can answer the hit that waits. */ snare?: boolean; damaged?: { index: number; taken: number; hellish_rebuke?: boolean; retaliation?: boolean; hunters_defense?: boolean; storms_thunder?: boolean; attack: { weapon: string; outcome: string; die: number; total: number; damage: number; damage_type: string } }; deflect?: { index: number; feature?: string; attack: { weapon: string; outcome: string; die: number; total: number; damage: number; damage_type: string } }; cutting_words?: { index: number; armor_class: number; attack: { weapon: string; outcome: string; die: number; total: number; damage: number; damage_type: string } }; shield?: { index: number; armor_class: number; attack: { weapon: string; outcome: string; die: number; total: number; damage: number; damage_type: string } }; improve_fate?: { index: number; armor_class: number; attack: { weapon: string; outcome: string; die: number; total: number; damage: number; damage_type: string } }; foe_spell?: { spell: string; shield?: boolean; uncountered?: boolean; /** The Ioun Stone that can cancel it, and the spell's level. */ stone?: string; level?: number }; familiar_ward?: { index: number; ally_id: string; /** An Arrow-Catching Shield can turn the hit to the player. */ arrow_shield?: boolean; attack: { weapon: string; outcome: string; die: number; total: number; damage: number; damage_type: string; target: string } }; charm?: { effect: string; condition: string; ability: string; hindered?: boolean; save: { total: number; dc: number } } } };
 npc_tactic?: string;
 /** Walls a spell of the player keeps between creatures: shut are those inside it (around) or on its far side; a broken one is open. */
 walls?: { cast_id: string; label: string; shut?: string[]; around?: boolean; hp?: number; open?: boolean }[];
 space?: { distance_feet: number | null; line_of_sight: boolean | null; cover: string; revision: string };
 id: string;
 status: 'active' | 'completed';
 round: number;
 turn: number;
 actors: { id: string; name: string; player: boolean; ally?: boolean; hp?: number; max_hp?: number; initiative: number; initiative_die: number; initiative_roll?: InitiativeRoll; prone?: boolean; incapacitated?: boolean; unconscious?: boolean; /** Inside the player's Antimagic Field, which suppresses the instances marked so too. */ quelled?: boolean; instances?: { id: string; condition: string; quelled?: boolean }[]; rage?: { id: string; start_round: number; round: number }; reckless?: boolean; savage?: SavageWindow; roll?: RollWindow; height_feet?: number; depth_feet?: number; wrested?: { label: string; feet: number }; shape?: { form: string; wild?: boolean } }[];
 budget: { attacks?: number; surge_action?: boolean; surge_used?: boolean; spell_slot_spent?: boolean; action: boolean; bonus_action: boolean; movement: number; moved?: number; returned?: boolean };
}

export interface CasterLevelChoice {
  verb: string;
  label: string;
  count: number;
  options: string[];
  replace?: string[];
}

/** A class for the next level. At level 1 it is new to the character. */
export interface ClassLevelOption {
  class: string;
  label: string;
  level: number;
  hit_die: number;
  /** The proficiencies a new class gives. */
  gives?: string;
  /** Why the class isn't open, such as a low ability score. */
  reason?: string;
  /** `needs` names another choice, such as "order/magician", that this one depends on. */
  choices: (CasterLevelChoice & { needs?: string })[];
}

export interface AdvancementReceipt { bard_choices?: string; warlock_choices?: string; class_choices?: string; cleric_choices?: string; wizard_choices?: string; sorcerer_choices?: string; fighter_choices?: string; rules_version: string; kind: string; class?: string; level?: number; entered?: string; choice: string; die: number; hp_gain: number; level_before: number; level_after: number; max_hp_before: number; max_hp_after: number; source_ids: string[]; }

export interface EquipmentReceipt {
 rules_version: string; kind: string; item_id: string; equipment: string; name?: string; held?: string;
 equipped_before: boolean; equipped_after: boolean; ac_before: number; ac_after: number;
 speed_before?: number; speed_after?: number;
 time_before: number; time_after: number; expired?: Concentration;
 source_ids: string[];
}

export interface ActionSurgeReceipt { rules_version: string; kind: string; uses_before: number; uses_after: number; additional_actions: number; excluded_action: string; source_ids: string[]; }
