import { PaladinStyle, StyleCantrips, PaladinSpellSwap } from './PaladinStyle';
import { PrayerHealing } from "./PrayerHealing";
import { Druidic } from "./Druidic";
import { BodyAge } from "./BodyAge";
import { BeastSpeech } from "./BeastSpeech";
import { HeroicWarrior } from './HeroicWarrior';
import { ChampionInitiative } from './ChampionInitiative';
import { TacticalMasterAttack } from './TacticalMasterAttack';
import { HunterChoices } from './HunterChoices';
import { DeftExplorer } from './DeftExplorer';
import { ElementalsAttack } from './ElementalsAttack';
import { TrueStrike } from './TrueStrike';
import { DaggerAttack } from './DaggerAttack';
import { OilDousePanel } from './OilDousePanel';
import { MetamagicCast } from './MetamagicCast';
import { SlotRecovery } from './SlotRecovery';
import { BookOfShadows } from './BookOfShadows';
import { MulticlassAdvancement } from './MulticlassAdvancement';
import { LocalRouteControl } from './LocalRouteControl';
import { useLocalRoutePaces } from './useLocalRoutePaces';
import { AuthContext } from '../../context/auth';
import { OwnerRulings } from './OwnerRulings';
import { EquipmentPacks } from './EquipmentPacks';
import { BackpackPanel } from './BackpackPanel';
import { MissileWand } from './MissileWand';
import { useContext } from 'react';
import { useQuery } from '@tanstack/react-query';

import { getCampaignCharacter } from '../../api/characters';
import type { ActionPreview } from '../../api/types';
import { classLevel, fighterMasteries } from '../../lib/advancement';
import { CampaignContext } from '../../context/CampaignContext';
import { cn } from '../../lib/cn';
import { HudPanel } from '../layout/HudPanel';
import { AbilityList } from './AbilityList';
import { FeatBrowser } from './FeatBrowser';
import { RulesSheet } from './RulesSheet';
import { SkillTree } from './SkillTree';

interface CharacterSheetProps {
  readonly campaignId?: string;
  readonly className?: string;
  readonly initialPreview?: ActionPreview;
}

export function CharacterSheet({ campaignId, className, initialPreview }: CharacterSheetProps) {
  const campaign = useContext(CampaignContext);
  const auth = useContext(AuthContext);
  const activeCampaignId = campaignId ?? campaign?.campaignId ?? '';

  const characterQuery = useQuery({
    queryKey: ['campaign', activeCampaignId, 'character'],
    queryFn: () => getCampaignCharacter(activeCampaignId),
    enabled: activeCampaignId.length > 0,
  });

  const selected = characterQuery.isSuccess && !characterQuery.isFetching ? characterQuery.data : undefined;
  const localCampaign = campaign?.campaign;
  const ownsCurrentSheet = localCampaign?.id === activeCampaignId && localCampaign.status === 'active' &&
    localCampaign.rules_version === 'srd-5.2.1' && selected?.status === 'active' && !!selected.sheet &&
    selected.rules_version === 'srd-5.2.1' && selected.campaign_id === activeCampaignId &&
    selected.user_id === auth?.user?.id && localCampaign.created_by === auth?.user?.id;
  const localPaces = useLocalRoutePaces({
    campaign: activeCampaignId, actor: selected?.id ?? '', location: selected?.current_location_id,
    owner: ownsCurrentSheet ? auth?.user?.id : undefined,
  });

  if (!activeCampaignId) {
    return (
      <HudPanel title="Character" accent="empty" className={className}>
        <p className="text-sm leading-6 text-pewter">Open a campaign before loading the character sheet.</p>
      </HudPanel>
    );
  }

  if (characterQuery.isPending) {
    return (
      <HudPanel title="Character" accent="loading" className={className}>
        <p className="text-sm leading-6 text-pewter">Fetching the latest character sheet…</p>
      </HudPanel>
    );
  }

  if (characterQuery.isError) {
    return (
      <HudPanel title="Character" accent="error" className={className}>
        <p className="text-sm leading-6 text-ruby">{queryErrorMessage(characterQuery.error)}</p>
      </HudPanel>
    );
  }

  const character = characterQuery.data;
  if (character.rules_version === 'srd-5.2.1') {
    const prayer = character.sheet?.spellcasting?.spells.find(spell => spell.id === "prayer-of-healing" && spell.playable);
    return <HudPanel title={character.name} accent="vitals" className={className}>
      <p className="mb-3 text-sm text-pewter">{character.description} · HP {character.hp} / {character.max_hp}</p>
      {character.status === "active" && campaign?.campaign?.id === activeCampaignId && <OwnerRulings key={'ownerrulings:' + activeCampaignId + ':' + character.id} campaign={campaign.campaign} actor={character.id} sheet={character.sheet} localRoute={ownsCurrentSheet && selected?.current_location_id ? <LocalRouteControl key={`local-route:${activeCampaignId}:${character.id}:${selected.current_location_id}`} campaign={activeCampaignId} actor={character.id} location={selected.current_location_id} /> : undefined} />}
      {character.sheet && character.status === "active" && <Druidic key={activeCampaignId + ":" + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {character.sheet?.capabilities.some(entry => entry.id === "archdruid" && entry.playable) && <BodyAge key={"body-age:" + activeCampaignId + ":" + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {character.sheet && <BeastSpeech key={"beast-speech:" + activeCampaignId + ":" + character.id} campaignId={activeCampaignId} actorId={character.id} active={character.sheet.capabilities.some(entry => entry.id === "speak-with-animals" && entry.playable)} />}
      {character.sheet && activeCampaignId && <EquipmentPacks key={"pack" + activeCampaignId + character.id} campaignId={activeCampaignId} actorId={character.id} dying={!!character.sheet.death_saves && !character.sheet.death_saves.dead && !character.sheet.death_saves.stable} />}
      {character.sheet && activeCampaignId && <BackpackPanel key={"backpack" + activeCampaignId + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {(['arcane-recovery', 'natural-recovery'] as const).filter(feature => character.sheet?.capabilities.some(entry => entry.id === feature && entry.playable)).map(feature =>
        <SlotRecovery key={feature + ':' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} feature={feature} />)}
      {character.sheet?.capabilities.some(entry => entry.id === 'pact-of-the-tome' && entry.playable) &&
        <BookOfShadows key={'bookofshadows:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {character.sheet && activeCampaignId && <MissileWand key={'missilewand:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} fastHands={character.sheet.capabilities.some(entry => entry.id === 'fast-hands' && entry.playable)} />}
      {character.sheet && activeCampaignId && <ElementalsAttack key={'elementals:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} live={character.sheet.concentration?.spell === 'conjure-minor-elementals'} />}
      {activeCampaignId && character.sheet?.spellcasting &&
        <TrueStrike key={'true-strike:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} known={character.sheet.spellcasting.spells.some(spell => spell.id === 'true-strike' && spell.playable)} />}
      {activeCampaignId && classLevel(character.sheet, 'paladin') >= 2 &&
        <PaladinStyle key={'paladin-style:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {activeCampaignId && classLevel(character.sheet, 'paladin') > 0 && character.sheet?.capabilities.some(entry => entry.id === 'blessed-warrior') &&
        <StyleCantrips key={'blessed:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} source="blessed"
          swap={!character.sheet.creation_choices?.some(choice => choice.kind === 'paladin-style-choice')} />}
      {activeCampaignId && character.sheet?.paladin_replacement &&
        <PaladinSpellSwap key={'paladin-spell-swap:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} replacement={character.sheet.paladin_replacement} />}
      {activeCampaignId && classLevel(character.sheet, 'ranger') > 0 && character.sheet && (character.sheet.capabilities.some(entry => entry.id === 'druidic-warrior') || character.sheet.creation_choices?.some(choice => choice.kind === 'ranger-style-choice')) &&
        <StyleCantrips key={'druidic:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} source="druidic"
          swap={character.sheet.capabilities.some(entry => entry.id === 'druidic-warrior')} />}
      {character.sheet && activeCampaignId && <DaggerAttack key={'dagger:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {character.sheet && activeCampaignId && <OilDousePanel key={'oil-douse:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {prayer && <PrayerHealing key={"prayer:" + activeCampaignId + ":" + character.id} campaignId={activeCampaignId} actorId={character.id} slots={prayer.slot_levels} />}
      {character.sheet?.spellcasting && character.sheet.capabilities.some(entry => entry.id === 'metamagic-options') &&
        <MetamagicCast key={'metamagic:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} casting={character.sheet.spellcasting} apotheosis={["arcane-apotheosis", "innate-sorcery-active"].every(id => character.sheet!.capabilities.some(entry => entry.id === id))} incarnate={["sorcery-incarnate", "innate-sorcery-active"].every(id => character.sheet!.capabilities.some(entry => entry.id === id))} />}
      {activeCampaignId && character.sheet?.capabilities.some(c => c.id === 'heroic-warrior' && c.playable) &&
        <HeroicWarrior key={'heroic-warrior:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {activeCampaignId && character.sheet?.capabilities.some(c => c.id === 'remarkable-athlete' && c.playable) &&
        <ChampionInitiative key={'champion:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {character.sheet?.scope.startsWith('multiclass-') && activeCampaignId && <MulticlassAdvancement key={'multiclassadvancement:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {activeCampaignId && character.sheet?.capabilities.some(c => c.id === 'tactical-master' && c.playable) &&
        <TacticalMasterAttack key={'tactical-master:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {activeCampaignId && classLevel(character.sheet, 'fighter') > 0 && character.sheet?.capabilities.some(entry => entry.id === 'weapon-mastery' && (character.sheet?.classes?.length || entry.source_id?.endsWith('/fighter/weapon-mastery'))) &&
        <HunterChoices mastery masteryClass="Fighter" fighterMasteryCount={fighterMasteries(classLevel(character.sheet, 'fighter'))} key={'fighter-mastery:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {classLevel(character.sheet, 'paladin') > 0 && character.sheet?.scope.endsWith('-features-isolated-fixture') &&
        character.sheet.capabilities.some(entry => entry.id === 'weapon-mastery') &&
        <HunterChoices mastery masteryClass="Paladin" key={'paladin-mastery:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {activeCampaignId && (['Barbarian', 'Rogue'] as const).filter(name => classLevel(character.sheet, name.toLowerCase()) > 0 && character.sheet?.scope.endsWith('-features-isolated-fixture') &&
        character.sheet.capabilities.some(entry => entry.id === 'weapon-mastery')).map(name =>
        <HunterChoices mastery masteryClass={name} key={`${name}-mastery:${activeCampaignId}:${character.id}`} campaignId={activeCampaignId} actorId={character.id} />)}
      {classLevel(character.sheet, 'ranger') > 0 && character.sheet?.scope.endsWith('-features-isolated-fixture') &&
        character.sheet.capabilities.some(entry => entry.id === 'weapon-mastery') &&
        <HunterChoices mastery key={'mastery:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {classLevel(character.sheet, 'ranger') > 0 && character.sheet?.scope.endsWith('-features-isolated-fixture') &&
        character.sheet.capabilities.some(entry => entry.id === 'hunters-prey') &&
        <HunterChoices key={'hunter:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id}
          choices={['colossus-slayer', 'horde-breaker', ...(character.sheet.capabilities.some(entry => entry.id === 'defensive-tactics') ? ['escape-the-horde', 'multiattack-defense'] : [])]} />}
      {classLevel(character.sheet, 'ranger') > 0 && character.sheet?.capabilities.some(entry => entry.id === 'deft-explorer') &&
        <DeftExplorer key={'deft:' + activeCampaignId + ':' + character.id} campaignId={activeCampaignId} actorId={character.id} />}
      {character.sheet ? <RulesSheet sheet={localPaces && !character.sheet.travel_paces?.length ? { ...character.sheet, travel_paces: localPaces } : character.sheet} campaignId={activeCampaignId} actorId={character.id} initialPreview={initialPreview} /> : <p role="status">{character.sheet_unavailable ?? 'Edda can’t work out this character’s rules sheet.'}</p>}
    </HudPanel>;
  }
  const statEntries = Object.entries(character.stats);

  return (
    <div className={cn('grid gap-6 xl:grid-cols-[minmax(0,1.35fr)_minmax(18rem,0.95fr)]', className)}>
      <div className="space-y-6">
        <HudPanel title="Character" accent="vitals" className="deco-corners deco-corners-jade deco-pattern" bodyClassName="p-6">
          <div className="flex flex-wrap items-start justify-between gap-4 border-b border-jade/15 pb-5">
            <div className="space-y-3">
              <div>
                <p className="font-heading text-xs font-semibold uppercase tracking-[0.2em] text-jade">Character</p>
                <h2 className="font-heading mt-2 text-2xl font-semibold uppercase tracking-[0.1em] text-champagne">{character.name}</h2>
              </div>
              <p className="max-w-2xl text-sm leading-7 text-champagne/70">
                {character.description.trim().length > 0 ? character.description : 'No character description has been recorded yet.'}
              </p>
            </div>
            <div className="inline-flex rounded-sm border border-jade/30 bg-jade/10 px-3 py-1 text-xs font-semibold uppercase tracking-[0.2em] text-jade">
              {humanizeInlineValue(character.status)}
            </div>
          </div>

          <div className="mt-5 grid gap-5 xl:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)]">
            <div className="space-y-4">
              <VitalMeter label="HP" value={character.hp} max={character.max_hp} tone="jade" />
              <XPProgressLine level={character.level} experience={character.experience} />

              <dl className="space-y-2 border-t border-jade/15 pt-4 text-sm text-champagne/70">
                <InfoLine label="Level" value={String(character.level)} />
                <InfoLine label="Status" value={humanizeInlineValue(character.status)} />
                <InfoLine
                  label="Location"
                  value={character.current_location_id ? character.current_location_id : 'Location not recorded'}
                  mono={Boolean(character.current_location_id)}
                />
                <InfoLine label="Character ID" value={character.id} mono />
              </dl>
            </div>

            <div className="border-l border-jade/15 pl-5">
              <p className="font-heading text-xs font-semibold uppercase tracking-[0.2em] text-jade/80">Stats</p>
              {statEntries.length > 0 ? (
                <dl className="mt-3 grid gap-x-5 gap-y-2 sm:grid-cols-2">
                  {statEntries.map(([key, value]) => (
                    <div key={key} className="flex items-baseline justify-between gap-3 border-b border-jade/10 pb-2 text-sm">
                      <dt className="text-pewter/80">{humanizeStatKey(key)}</dt>
                      <dd className="font-semibold text-champagne">{formatStatValue(value)}</dd>
                    </div>
                  ))}
                </dl>
              ) : (
                <p className="mt-3 text-sm leading-6 text-pewter">No stats have been recorded for this character yet.</p>
              )}
            </div>
          </div>
        </HudPanel>
      </div>

      <div className="space-y-6">
        <AbilityList abilities={character.abilities} />

        {campaign?.campaign?.rules_mode === 'crunch' && (
          <>
            <FeatBrowser campaignId={activeCampaignId} />
            <SkillTree campaignId={activeCampaignId} />
          </>
        )}
      </div>
    </div>
  );
}

/** Returns cumulative XP needed to reach the next level. Mirrors progression/leveling.go. */
function nextLevelThreshold(level: number): number {
  return 1000 * level * (level + 1) / 2;
}

function XPProgressLine({ level, experience }: { readonly level: number; readonly experience: number }) {
  const threshold = nextLevelThreshold(level);
  const prevThreshold = level > 1 ? nextLevelThreshold(level - 1) : 0;
  const xpInLevel = experience - prevThreshold;
  const xpNeeded = threshold - prevThreshold;
  const pct = xpNeeded > 0 ? Math.min(100, Math.round((xpInLevel / xpNeeded) * 100)) : 100;

  return (
    <div>
      <div className="flex items-baseline justify-between gap-3">
        <p className="text-xs font-semibold uppercase tracking-[0.2em] text-pewter/80">Experience</p>
        <p className="text-sm font-semibold text-sapphire">
          {experience} <span className="text-pewter">/ {threshold}</span>
        </p>
      </div>
      <div className="mt-2 h-2 w-full overflow-hidden bg-midnight/50">
        <div
          className="h-full bg-sapphire transition-all duration-500"
          style={{ width: `${pct}%` }}
        />
      </div>
      <p className="mt-1 text-[10px] uppercase tracking-[0.15em] text-pewter/70">{pct}% to level {level + 1}</p>
    </div>
  );
}

function VitalMeter({
  label,
  value,
  max,
  tone,
}: {
  readonly label: string;
  readonly value: number;
  readonly max: number;
  readonly tone: 'jade' | 'sapphire';
}) {
  const pct = max > 0 ? Math.min(100, Math.round((value / max) * 100)) : 0;

  return (
    <div>
      <div className="flex items-baseline justify-between gap-3">
        <p className="text-xs font-semibold uppercase tracking-[0.2em] text-pewter/80">{label}</p>
        <p className={cn('text-sm font-semibold', tone === 'jade' ? 'text-jade' : 'text-sapphire')}>
          {value} <span className="text-pewter">/ {max}</span>
        </p>
      </div>
      <div className="mt-2 h-2 w-full overflow-hidden bg-midnight/50">
        <div
          className={cn('h-full transition-all duration-500', tone === 'jade' ? 'bg-jade' : 'bg-sapphire')}
          style={{ width: `${pct}%` }}
        />
      </div>
    </div>
  );
}

function InfoLine({ label, value, mono = false }: { readonly label: string; readonly value: string; readonly mono?: boolean }) {
  return (
    <div className="flex items-baseline justify-between gap-4">
      <dt className="text-pewter">{label}</dt>
      <dd className={cn('max-w-[65%] truncate text-right text-champagne/80', mono ? 'font-mono text-xs' : '')}>{value}</dd>
    </div>
  );
}

function queryErrorMessage(error: unknown): string {
  return error instanceof Error ? error.message : 'Unable to load the character sheet.';
}

function humanizeInlineValue(value: string): string {
  return value
    .replace(/[_-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function humanizeStatKey(key: string): string {
  return key
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/[_-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function formatStatValue(value: unknown): string {
  if (typeof value === 'number') {
    return Number.isFinite(value) ? value.toLocaleString() : String(value);
  }

  if (typeof value === 'string') {
    return value.trim().length > 0 ? value : '—';
  }

  if (typeof value === 'boolean') {
    return value ? 'True' : 'False';
  }

  if (value === null || value === undefined) {
    return '—';
  }

  if (Array.isArray(value)) {
    const parts = value.map((item) => formatStatValue(item)).filter((item) => item !== '—');
    return parts.length > 0 ? parts.join(', ') : '—';
  }

  return JSON.stringify(value);
}
