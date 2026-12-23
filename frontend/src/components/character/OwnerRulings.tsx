import { TerrainDiscoveryControl } from './TerrainDiscoveryControl';
import { GazeControl } from './GazeControl';
import { InkMaterialControl, inkCraftProduct } from './InkMaterialControl';
import { SpectralPackControl } from './SpectralPackControl';
import { PotionHelperControl } from './PotionHelperControl';
import { KitHelperControl } from './KitHelperControl';
import { MedicineHelperControl } from './MedicineHelperControl';
import { OwnedMagicValueControl } from './OwnedMagicValueControl';
import { MagicTradePolicyControl } from './MagicTradePolicyControl';
import { FaithRecipientControl } from './FaithRecipientControl';
import { BanditAdmissionControl } from './BanditAdmissionControl';
import { VesselBerthControl } from './VesselBerthControl';
import { VesselDeckIdentityControl } from './VesselDeckIdentityControl';
import { VesselGangwayAccessControl } from './VesselGangwayAccessControl';
import { MagicOfferReadback } from './MagicOfferReadback';
import { CircleFloorControl } from './CircleFloorControl';
import { DimensionDoorControl } from './DimensionDoorControl';
import {TravelMountControl} from './TravelMountControl';
import { SpaceRulingControl } from './SpaceRulingControl';
import { LiveAreasControl } from './LiveAreasControl';
import { CreatureBetweenControl } from './CreatureBetweenControl';
import { useContext, useEffect, useRef, useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { SeemingControl } from './SeemingControl';
import { DisguiseSelfControl } from './DisguiseSelfControl';
import { MajorImageControl } from './MajorImageControl';
import { DispelDepictionControl } from './DispelDepictionControl';
import { ScriptReadControl } from './ScriptReadControl';
import { SunburstOverlapControl } from './SunburstOverlapControl';
import { ProgrammedDiscoveryControl } from './ProgrammedDiscoveryControl';
import { IllusionSoundControl } from './IllusionSoundControl';
import { PrivateHearingContacts } from './PrivateHearingContacts';
import { AuthContext } from '../../context/auth';
import { apiFetch } from '../../api/client';
import { getCampaignCharacterInventory } from '../../api/characters';
import { buildCampaignPath } from '../../api/routes';
import { BurningHazardControl } from './BurningHazardControl';
import type { CampaignResponse, CharacterSheetProjection } from '../../api/types';
import { BookStudyControl } from './BookStudyControl';
import { DeepWaterSwim } from './DeepWaterSwim';
import { NutritionDayControl } from './NutritionDayControl';
import { ScaledTravel } from './ScaledTravel';

interface Scene {
  actor_id: string;
  name: string;
  location_id: string | null;
  exits: { id: string; name: string }[];
  movement_revision?: string;
  bullseye_revision?:string;
  bullseye_lanterns?:{id:string;name:string}[];
  bullseye_targets?:{id:string;name:string}[];
  tinderbox_fire_revision?:string;
  tinderbox_fire_choices?:{id:string;name:string}[];
  oil_square_revision?:string;
  oil_square_id?:string;
  oil_square_lit?:boolean;
  oil_square_choices?:{id:string;name:string}[];
  flaming_sphere_revision?:string;
  flaming_sphere_objects?:{id:string;name:string}[];
  flaming_sphere_targets?:{id:string;name:string}[];
  ice_revision?:string;
  ice_tracked?:boolean;
  ice_occupied?:boolean;
  weather_revision?:string;
  weather_mode?:string;
  weather_flames?:{id:string;name:string;mode?:string}[];
  rain_ready?:boolean;
  ground_revision?:string;
  ground_mode?:string;
 burning_revision?: string;
 air_revision?: string;
 air_active_turn?: boolean;
 air_recovery_available?: boolean;
 air?: {mode:string;breath_seconds:number;remaining_seconds:number};
 burning_objects?: { id:string;name:string }[];
 burning_active?: boolean;
 burning_ground_available?: boolean;

  travel_party?: { revision: string; location_id: string; member_ids: string[] };
  travel_party_choices?: { id: string; name: string }[];
  swim_revision?: string;
 altitude_revision?: string;
 altitude_residence?: { feet:number; native:boolean };
 altitude_acclimated?: boolean;
 altitude_residence_days?: number;
}
interface Draft {
  path: string;
  method: 'POST' | 'PUT';
  body: Record<string, unknown>;
  summary: string;
  route?: { origin: string; destination: string; name: string };
}
const terrains = ['arctic', 'coastal', 'desert', 'forest', 'grassland', 'hill', 'mountain', 'swamp', 'underdark', 'urban'];
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';

export function OwnerRulings({ campaign, actor, sheet, localRoute }: { campaign: CampaignResponse; actor: string; sheet?: CharacterSheetProjection; localRoute?: React.ReactNode }) {
  const auth = useContext(AuthContext);
  const [open, setOpen] = useState(false);
  if (!auth?.user?.id || auth.user.id !== campaign.created_by || campaign.status !== 'active' || campaign.rules_version !== 'srd-5.2.1') return null;
  const faith = sheet?.scope === 'cleric-1-cure-wounds-self-fixture' &&
    sheet.spellcasting?.spells.some(spell => spell.id === 'shield-of-faith' && spell.known && spell.prepared && spell.playable);
  const has = (id: string) => !!sheet?.capabilities.some(cap => cap.id === id && cap.playable);
  const zeroHP = sheet?.hp.value === 0 && sheet.death_saves && !sheet.death_saves.dead &&
    ['fighter-1-chain-mail-defense-read-only', 'fighter-1-unarmored-defense-fixture', 'cleric-1-cure-wounds-self-fixture'].includes(sheet.scope);
  const medicine = zeroHP && !sheet.death_saves?.stable;
  const circle = sheet?.spellcasting?.spells.some(spell => spell.id === 'teleportation-circle' && spell.known && spell.prepared && spell.playable);
  const knownCircles = [...new Set((sheet?.capabilities ?? []).flatMap(cap => {
    const id = /^known-circle:([0-9a-f-]{36})$/.exec(cap.id)?.[1];
    return id ? [id] : [];
  }))];
  return <section aria-label="GM rulings" className="my-3">
    <button type="button" className={button} aria-expanded={open} onClick={() => setOpen(!open)}>GM rulings</button>
    {open && <RulingForm campaign={campaign.id} actor={actor} />}
    {open && localRoute}
    {open && <BookStudyControl key={"book-study:" + campaign.id + ":" + actor} campaignId={campaign.id} actorId={actor} />}
    {open && zeroHP && <PotionHelperControl campaignId={campaign.id} actorId={actor} />}
    {open && sheet?.hp.value === 0 && sheet.death_saves && !sheet.death_saves.stable && !sheet.death_saves.dead &&
      <KitHelperControl key={"kit:" + campaign.id + ":" + actor} campaignId={campaign.id} actorId={actor} />}
    {open && !!sheet?.transports?.vessels.length && <VesselBerthControl campaignId={campaign.id} actorId={actor} vessels={sheet.transports.vessels} />}
    {open && !!sheet?.transports?.vessels.length && <VesselDeckIdentityControl campaignId={campaign.id} actorId={actor} vessels={sheet.transports.vessels} />}
    {open && !!sheet?.transports?.vessels.length && <VesselGangwayAccessControl campaignId={campaign.id} actorId={actor} vessels={sheet.transports.vessels} />}
    {open && <MagicTradePolicyControl campaignId={campaign.id} />}
    {open && <OwnedMagicValueControl campaignId={campaign.id} actorId={actor} />}
    {open && medicine && <MedicineHelperControl campaignId={campaign.id} actorId={actor} />}
    {open && faith && <FaithRecipientControl campaignId={campaign.id} actorId={actor} />}
    {open && <BanditAdmissionControl key={"bandit-admission:" + campaign.id + ":" + actor} campaignId={campaign.id} actorId={actor} />}
    {open && <MagicOfferReadback key={"magic-offer:" + campaign.id + ":" + actor} campaignId={campaign.id} actorId={actor} />}
    {open && circle && <CircleFloorControl key={"circle-floor:" + campaign.id + ":" + actor} campaignId={campaign.id} actorId={actor} knownAddresses={knownCircles} />}
    {open && sheet?.scope === 'cleric-1-cure-wounds-self-fixture' &&
      sheet.crafting?.options.some(option => option.product === inkCraftProduct) &&
      <InkMaterialControl key={"ink-material:" + campaign.id + ":" + actor} campaignId={campaign.id} actorId={actor} />}
    {open && <SpectralPackControl key={"pack:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>}
    {open && <DimensionDoorControl key={"dimension-door:" + campaign.id + ":" + actor} campaignId={campaign.id} actorId={actor} />}
    {open && <DispelDepictionControl key={"dispel-image:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>}
    {open && <ScriptReadControl key={"script-read:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>}
    {open && <SunburstOverlapControl key={"sunburst:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>}
    {open && <NutritionDayControl campaignId={campaign.id} actorId={actor}/>}
    {open && <TravelMountControl campaignId={campaign.id} actorId={actor} />}
    {open && (has('clouds-jaunt') || has('large-form')) && <SpaceRulingControl key={"space:" + campaign.id + ":" + actor} campaignId={campaign.id} actorId={actor} teleport={has('clouds-jaunt')} large={has('large-form')} />}
    {open && <LiveAreasControl key={"areas:" + campaign.id + actor} campaignId={campaign.id} actorId={actor} />}
    {open && <CreatureBetweenControl key={"between:" + campaign.id + actor} campaignId={campaign.id} actorId={actor} />}
    <ScaledTravel key={"segment-travel:" + campaign.id + ":" + actor} campaignId={campaign.id} actorId={actor} />
    <ScaledTravel key={campaign.id + actor + "extended"} campaignId={campaign.id} actorId={actor} mode="extended" />
    <ScaledTravel key={campaign.id+actor+"mounted"} campaignId={campaign.id} actorId={actor} mode="mounted"/>
    <ScaledTravel key={campaign.id + actor + "special"} campaignId={campaign.id} actorId={actor} mode="special" />
    <DeepWaterSwim key={campaign.id + actor + "swim"} campaignId={campaign.id} actorId={actor} />
 <TerrainDiscoveryControl key={"terrain:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>
 <GazeControl key={"gaze:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>
 <MajorImageControl key={"major:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>
 <SeemingControl key={"seeming:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>
 <DisguiseSelfControl key={"disguise:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>
 <MajorImageControl key={"silent:"+campaign.id+actor} campaignId={campaign.id} actorId={actor} source="silent"/>
 <ProgrammedDiscoveryControl key={"programmed:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>
 <IllusionSoundControl key={"sound:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>
 <BurningHazardControl key={"burning:"+campaign.id+actor} campaignId={campaign.id} actorId={actor}/>
  </section>;
}

function RulingForm({ campaign, actor }: { campaign: string; actor: string }) {
  const client = useQueryClient();
  const [kind, setKind] = useState('door');
  const [forest, setForest] = useState(false);
  const [scale, setScale] = useState('');
  const [paceCheck, setPaceCheck] = useState('');
  const [tracking, setTracking] = useState(false);
  const [draft, setDraft] = useState<Draft>();
  const sending = useRef(false);
  const pendingRoute = useRef<AbortController | undefined>(undefined);
  useEffect(() => () => pendingRoute.current?.abort(), []);
  const path = (...segments: string[]) => buildCampaignPath(campaign, ...segments);
  const readScene = (signal?: AbortSignal) => apiFetch<Scene>(path('rulings', 'scene') + '?' + new URLSearchParams({ actor_id: actor }), {
    cache: 'no-store', signal,
  });
  const scene = useQuery({
    queryKey: ['campaign', campaign, 'gm-scene', actor],
    queryFn: () => readScene(),
    retry: false, gcTime: 0,
  });
  const gear=useQuery({queryKey:['campaign',campaign,'inventory'],queryFn:()=>getCampaignCharacterInventory(campaign),enabled:kind==='backpack-volume'});
  const save = useMutation({
    mutationFn: async (d: Draft) => {
      if (!d.route) return apiFetch<{kind?:string;reason?:string}|null>(d.path, { method: d.method, body: d.body });
      // This Web form authors only a route from the actor's present scene.
      // The existing native owner route writer itself is not actor-scoped.
      const request = new AbortController();
      pendingRoute.current = request;
      const latest = await readScene(request.signal).catch(() => undefined);
      if (request.signal.aborted || latest?.actor_id !== actor || latest.location_id !== d.route.origin ||
        !Array.isArray(latest.exits)) return 'route-not-sent';
      const matches = latest.exits.filter(exit => exit?.id === d.route?.destination);
      if (matches.length !== 1 || matches[0].name !== d.route.name) return 'route-not-sent';
      return apiFetch<{kind?:string;reason?:string}|null>(d.path, { method: d.method, body: d.body, signal: request.signal });
    },
    retry: false,
    onSettled: () => {
      pendingRoute.current = undefined;
      sending.current = false;
      setForest(false); setTracking(false); setScale(''); setPaceCheck('');
      setDraft(undefined);
      void client.invalidateQueries({ queryKey: ['campaign', campaign] });
    },
  });
  if (scene.isPending) return <p role="status">Loading the scene…</p>;
  if (scene.isError || scene.data.actor_id !== actor) return <p role="alert">GM scene unavailable.</p>;
  const { location_id, exits, name, travel_party, travel_party_choices, movement_revision, swim_revision, altitude_revision, altitude_residence, altitude_acclimated, altitude_residence_days, burning_revision, burning_objects, burning_active, burning_ground_available, air_revision, air_active_turn, air_recovery_available, air, weather_revision, weather_mode, weather_flames, rain_ready, ground_revision, ground_mode, ice_revision, ice_tracked, ice_occupied, oil_square_revision, oil_square_id, oil_square_lit, oil_square_choices, flaming_sphere_revision, flaming_sphere_objects, flaming_sphere_targets, tinderbox_fire_revision, tinderbox_fire_choices, bullseye_revision, bullseye_lanterns, bullseye_targets } = scene.data;
  function review(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const values = new FormData(event.currentTarget);
    const value = (key: string) => String(values.get(key) ?? '');
    const feet = Number(value('feet'));
    const state = value('state');
    const door = value('door').trim();
    const landing = value('landing');
    const to = exits.find(exit => exit.id === value('exit'));
    const terrain = value('terrain');
    const road = value('road') === 'yes';
    const check = value('forest_check');
    const dc = Number(value('tracking_dc'));
    const exactScale = value('scale');
    const specialHours = Number(value('special_hours'));
 const elevation=value('route_altitude');
    const special = exactScale === 'special';
    const paceSkill = value('pace_skill');
    const paceDC = Number(value('pace_dc'));
    const checkSummary = check === 'track-known-trail' ? `Track a known trail at DC ${dc} (Survival).`
      : check === 'navigation' ? 'Navigation at DC 15 (Survival).'
      : check === 'search-known-trail' ? 'Search a known trail at DC 15 (Perception).' : 'No route check.';
    save.reset();
    if(kind==='backpack-volume'){
      const item=gear.data?.find(i=>i.player_character_id===actor&&i.quantity>0&&i.id===value('measured_item'));
      const v=Number(value('unit_volume'));
      if(item&&Number.isInteger(v)&&v>0&&v<=1000000){
        setDraft({method:'POST',path:path('rulings','backpack-volume'),body:{actor_id:actor,item_id:item.id,unit_volume_milli_cuft:v},summary:`Record actual occupied unit volume for ${item.name}: ${v} thousandths of one cubic foot.`});
      }
    } else if (kind === 'door' && location_id && door) {
      setDraft({ method: 'POST', path: path('rulings', 'doors'),
        body: { actor_id: actor, location_id, name: door, state, locked: false, hidden: false, distance_feet: feet },
        summary: `Declare ${door} for ${name}, ${state}, known and unlocked, ${feet} feet away.` });
    } else if (kind === 'route' && to && location_id) {
      setDraft({ method: 'PUT', path: path('locations', location_id, 'routes', to.id),
        route: { origin: location_id, destination: to.id, name: to.name },
        body: { profile: 'travel-route-v1', distance_feet: feet, terrain, good_road: road,
          ...(check && { forest_check: check }), ...(check === 'track-known-trail' && { tracking_dc: dc }),
          ...(elevation!=='' && !exactScale && { altitude_feet: Number(elevation) }), ...(special && { special_hours: specialHours }), ...(exactScale && !special && { scale: exactScale }), ...(exactScale && !special && paceSkill && { pace_check: { skill: paceSkill, dc: paceDC } }) },
        summary: `Set the route to ${to.name} to ${feet} feet of ${terrain}, ${road ? 'with' : 'without'} a good road.  ${elevation!=='' && !exactScale ? `Entire route and both endpoints at ${elevation} feet altitude. ` : ''}${special ? `Special movement: exact ${specialHours}-hour leg; actual sustained source and terrain effects required.` : exactScale ? `Exact ${exactScale} scale; enrolled walking party only. ${paceSkill ? `Departure ${paceSkill} check at DC ${paceDC}.` : 'No route check.'}` : checkSummary}` });
    } else if (kind === 'movement' && location_id && movement_revision) {
      const mode = value('mode'), check = value('movement_check');
      setDraft({ method: 'POST', path: path('rulings', 'movement-step'),
        body: { actor_id: actor, location_id, revision: movement_revision, mode, check },
        summary: mode === 'acrobatic-wall' || mode === 'acrobatic-liquid'
          ? `For ${name}, cross 10 feet of ${mode === 'acrobatic-wall' ? 'wall' : 'liquid'} and end on safe ground. Check ${check}. The player confirms movement separately.`
          : `For ${name}, the next 5-foot ${mode} step: check ${check}. The movement is resolved separately.` });

    } else if(kind==='bullseye'&&location_id&&bullseye_revision){
      const lantern=bullseye_lanterns?.find(l=>l.id===value('bullseye_lantern')), inside=values.getAll('bullseye_inside').map(String);
      if(!lantern||value('bullseye_confirmed')!=='yes')return;
      setDraft({method:'POST',path:path('rulings','bullseye-lantern'),body:{actor_id:actor,location_id,revision:bullseye_revision,lantern_id:lantern.id,inside},summary:'Confirm your actual directional Bullseye Lantern cone and '+inside.length+' known targets inside it. No ignition or fuel spent.'});
    } else if(kind==='tinderbox-fire'&&location_id&&tinderbox_fire_revision){
      const object=tinderbox_fire_choices?.find(o=>o.id===value('fire_target')), fuel=value('ready_fuel');
      if(!object||!fuel||value('fuel_confirmed')!=='yes')return;
      setDraft({method:'POST',path:path('rulings','tinderbox-fire'),body:{actor_id:actor,location_id,revision:tinderbox_fire_revision,target_id:object.id,fuel},summary:'Confirm actual ready '+fuel+' fuel at '+object.name+'. Ignition must be confirmed separately with the carried Tinderbox.'});
    } else if(kind==='oil-square'&&location_id&&oil_square_revision){
      const distance=Number(value('oil_distance')), next_step=value('oil_membership')==='step', members=values.getAll('oil_member').map(String);
      if(value('oil_distance')===''||distance<0||!Number.isInteger(distance)||!oil_square_id&&distance>5||value('oil_level')!=='yes')return;
      setDraft({method:'POST',path:path('rulings','oil-square'),body:{actor_id:actor,location_id,revision:oil_square_revision,...(oil_square_id&&{square_id:oil_square_id}),distance_feet:distance,size_feet:5,level:true,members,next_step},summary:`Confirm the actual level 5-foot Oil square, ${distance} feet away, ${next_step?'members after the next paid step':'current observed membership'}: ${members.length?members.map(id=>oil_square_choices?.find(c=>c.id===id)?.name).join(', '):'empty square'}.`});
    } else if(kind==='flaming-sphere'&&location_id&&flaming_sphere_revision){
      const distance=Number(value('sphere_distance')), contacts=values.getAll('sphere_contact').map(String), light_targets=(flaming_sphere_targets??[]).flatMap(t=>value('sphere_light_'+t.id)===''?[]:[{target_id:t.id,distance_feet:Number(value('sphere_light_'+t.id))}]);
      if(value('sphere_distance')===''||!Number.isInteger(distance)||distance<0||distance>60||value('sphere_ground')!=='yes'||value('sphere_empty')!=='yes'||value('sphere_clear')!=='yes'||light_targets.some(t=>!Number.isInteger(t.distance_feet)||t.distance_feet<0||t.distance_feet>10000))return;
      setDraft({method:'POST',path:path('rulings','flaming-sphere'),body:{actor_id:actor,location_id,revision:flaming_sphere_revision,distance_feet:distance,diameter_feet:5,ground:true,unoccupied:true,clear_path:true,contacts,light_targets},summary:'Confirm stationary 5-foot-diameter sphere on actual unoccupied ground '+distance+' feet away with '+contacts.length+' actual touching objects and '+light_targets.length+' explicit sphere-relative light measurements.'});
    } else if (kind==='ice-step'&&location_id&&ice_revision) {
      const ice_transition=value('ice_transition'),ice_step_kind=value('ice_step_kind');
      if(!ice_transition||!ice_step_kind)return;
      setDraft({method:'POST',path:path('rulings','movement-step'),body:{actor_id:actor,location_id,revision:ice_revision,mode:'walk',check:'not-required',ice_transition,ice_step_kind},summary:`Rule on ${name}'s actual next five-foot step (${ice_step_kind}): ${ice_transition} slippery ice. Crossing ice costs Difficult Terrain movement; a first entry on this turn or a turn starting on ice calls for DC 10 Dexterity save or Prone. The movement is confirmed separately.`});
    } else if (kind==='flame-exposure' && location_id && weather_revision) {
      const obj=weather_flames?.find(o=>o.id===value('flame_object')); const mode=value('flame_mode');
      if(!obj||!mode)return;
      setDraft({method:'POST',path:path('rulings','weather'),body:{actor_id:actor,location_id,revision:weather_revision,object_id:obj.id,mode},summary:`Treat the burning object ${obj.name} as ${mode}. Rain extinguishes exposed open flames only.`});
    } else if (kind==='scene-weather' && location_id && weather_revision) {
      const mode=value('weather_mode');
      if(!mode||value('whole_scene')!=='yes'||(mode==='heavy-rain'&&!rain_ready))return;
      setDraft({method:'POST',path:path('rulings','weather'),body:{actor_id:actor,location_id,revision:weather_revision,mode,whole_scene:true},summary:`Rule that there is ${mode} throughout this scene. Heavy rain and snow impose light obscurement and Disadvantage on Wisdom (Perception); only rain extinguishes classified open flames.`});
    } else if (kind==='scene-ground' && location_id && ground_revision) {
      const mode=value('ground_mode');
      if(!mode||value('whole_scene')!=='yes')return;
      setDraft({method:'POST',path:path('rulings','ground'),body:{actor_id:actor,location_id,revision:ground_revision,mode},summary:`Rule that the ground throughout this scene ${mode==='stone'?'is':"isn't"} stone. Stonecunning works only on stone.`});
    } else if (kind==='air' && location_id && air_revision) {
      const mode=value('air_mode');
      if (!mode) return;
      setDraft({method:'POST',path:path('rulings','air'),body:{actor_id:actor,location_id,revision:air_revision,mode},
        summary:mode==='breathing'?`Rule that ${name} can breathe again. Remove only Exhaustion gained from suffocation.`:mode==='choking'?`Rule that choking has begun for ${name}; each own turn end gains one Exhaustion level until breathing resumes.`:`Rule that ${name} has no breathable air in a non-water environment; the actual Constitution modifier determines the breath limit and the campaign turn clock determines when suffocation begins. Repeating the ruling never resets the breath hold.`});
    } else if ((kind==='burning-contact' ||kind==='burning-ground') && location_id && burning_revision) {
      const ground=value('burning_ground')==='yes';
      const object=burning_objects?.find(x=>x.id===value('burning_object'));
      if (kind==='burning-contact' && (!object||value('burning_contact')!=='yes')) return;
      if (kind==='burning-ground' && !ground) return;
      setDraft({method:'POST',path:path('rulings','burning-contact'),
        body:{actor_id:actor,location_id,revision:burning_revision,ground,...(kind==='burning-contact'&&{object_id:object?.id,contact:true})},
        summary:kind==='burning-contact'?`Rule that ${name} caught fire from ${object?.name}. Burning begins now and deals 1d4 Fire damage at the start of subsequent turns. ${ground?'Safe ground for rolling is confirmed on this turn.':'No safe ground is declared.'}`:`Confirm safe ground for ${name} to roll to extinguish the existing Burning hazard on this turn.`});
    } else if (kind === 'party'  && location_id) {
      const member_ids = values.getAll('members').map(String);
      if (!member_ids.includes(actor)) member_ids.push(actor);
      const names = (travel_party_choices ?? []).filter(x => member_ids.includes(x.id)).map(x => x.name);
      setDraft({ method: 'POST', path: path('rulings', 'travel-party'),
        body: { actor_id: actor, location_id, member_ids,
          expected_revision: travel_party?.revision ?? '00000000-0000-0000-0000-000000000000' },
        summary: `Enroll ${names.join(', ')} as the walking travel party. Only these characters will move together; others stay behind. This replaces any earlier roster.` });
    } else if (kind === 'altitude' && location_id && altitude_revision) {
      const feet=Number(value('altitude_feet')), native=value('altitude_native')==='yes';
      if (!Number.isSafeInteger(feet)||feet<0||!value('altitude_native')) return;
      setDraft({method:'POST',path:path('rulings','altitude'),body:{actor_id:actor,location_id,revision:altitude_revision,feet,native},summary:`Record ${name}'s current residence at ${feet} feet; ${native?'native':'not native'} to this elevation. Residence begins at the current campaign time unless the identical continuous fact was already proven.`});
    } else if (kind === 'swim-hour'  && location_id && swim_revision) {
      const depth = Number(value('water_depth')), check = value('water_check');
      if (!Number.isSafeInteger(depth) || depth <= 0 || value('air_access') !== 'yes' || value('continuous_swim') !== 'yes') return;
      setDraft({ method: 'POST', path: path('rulings', 'swim-hour'),
        body: { actor_id: actor, location_id, revision: swim_revision, depth_feet: depth, air_access: true, continuous_swim: true, water_check: check },
        summary: `Declare for ${name} one continuous swimming hour at ${depth} feet of water depth, with breathing throughout; movement check ${check}. Resolve exposure separately.` });
    } else if (kind === 'fall') {
      const flying = value('flying') === 'yes';
      const surface = landing === 'water' ? 'water' : 'solid ground';
      setDraft({ method: 'POST', path: path('character', 'fall'),
        body: { actor_id: actor, height_feet: feet, landing, flying, onto_creature: false, fall_prevention: false },
        summary: flying
          ? `Record ${name} at ${feet} feet above ${surface} while Fly lasts. Zero means grounded. Losing the last source of flight while aloft starts a fall.`
          : `Declare a ${feet}-foot fall for ${name} onto ${surface}. No flight, creature below or fall prevention. Damage is resolved separately.` });
    }
  }
  return <div className="mt-3 space-y-3 text-sm">
    {save.isSuccess && save.data === 'route-not-sent' && <p role="alert">The actor’s scene or exact known exit could not be confirmed. No route ruling was sent. Review again.</p>}
    {save.isSuccess && save.data !== 'route-not-sent' && <p role="status">Ruling recorded.{(save.data?.kind==='air-ruling'||save.data?.kind==='weather-ruling'||save.data?.kind==='ground-ruling')&&save.data.reason&&' '+save.data.reason}</p>}
    {save.isError && <p role="alert">Ruling unconfirmed. Check history before trying again.</p>}
    {draft ? <>
      <p className="wrap-anywhere">{draft.summary}</p>
      <p>This adds a history turn and closes any open Tactical Mind window.</p>
      <button type="button" disabled={save.isPending} className={button} onClick={() => {
        if (!sending.current) { sending.current = true; save.mutate(draft); }
      }}>Confirm ruling</button>
      <button type="button" disabled={save.isPending} className={button} onClick={() => { setDraft(undefined); setForest(false); setTracking(false); setScale(''); setPaceCheck(''); }}>Cancel ruling</button>
    </> : <form onSubmit={review} className="space-y-2">
      <label className="block">Ruling for {name}
        <select className={field} value={kind} onChange={e => { setKind(e.target.value); setForest(false); setTracking(false); setScale(''); setPaceCheck(''); save.reset(); }}>
          <option value="door">Ordinary door</option><option value="backpack-volume">Measure Backpack item volume</option><option value="route">Travel route</option><option value="fall">Declared fall</option><option value="party">Enrolled walking travel party</option>{movement_revision && <option value="movement">Next movement step</option>}{swim_revision && <option value="swim-hour">Declared swimming hour</option>}{altitude_revision && <option value="altitude">Current altitude residence</option>}{burning_revision && !burning_active && !!burning_objects?.length && <option value="burning-contact">Caught fire from known object</option>}{burning_revision && burning_active && burning_ground_available && <option value="burning-ground">Ground for extinguishing</option>}{air_revision&&(air_active_turn||air)&&<option value="air">Air and suffocation exposure</option>}{weather_revision&&<option value="scene-weather">Whole-scene precipitation</option>}{weather_revision&&!!weather_flames?.length&&<option value="flame-exposure">Known flame exposure</option>}{ground_revision&&<option value="scene-ground">Ground of the whole scene</option>}{ice_revision&&<option value="ice-step">Slippery ice step</option>}{oil_square_revision&&<option value="oil-square">Known Oil square</option>}{flaming_sphere_revision&&<option value="flaming-sphere">Flaming Sphere ground placement</option>}{tinderbox_fire_revision&&<option value="tinderbox-fire">Known ready fire fuel</option>}{bullseye_revision&&<option value="bullseye">Bullseye Lantern directional cone</option>}
        </select>
      </label>
      {kind !== 'fall' && kind !== 'backpack-volume' && !location_id ? <p>Current location required.</p> : kind === 'route' && !exits.length ? <p>No unambiguous known exits.</p> :
        <div key={kind} className="space-y-2">
          {kind==='backpack-volume'&&<>
            <label className="block">Owned item<select className={field} name="measured_item" required><option value="">Choose item</option>{gear.data?.filter(i=>i.player_character_id===actor&&i.quantity>0).map(i=><option key={i.id} value={i.id}>{i.name}</option>)}</select></label>
            <label className="block">Actual occupied unit volume (thousandths cu. ft.)<input name="unit_volume" className={field} type="number" required min={1} max={1000000} step={1}/></label>
            <p>Measure one item's actual occupied volume. No default volume or inferred weight applies.</p>
          </>}
          {kind === 'door' && <>
            <p>Declare a known, unlocked door at this location.</p>
            <label className="block">Door name<input className={field} required maxLength={80} pattern=".*\S.*" name="door" /></label>
            <label className="block">Door state<select className={field} required name="state"><option value="">Choose state</option><option>closed</option><option>open</option></select></label>
          </>}
          {kind === 'route' && <>
            {!scale && <>
              <label className="block">Known whole-route elevation in feet (optional)<input className={field} name="route_altitude" type="number" min={0} step={1} max={Number.MAX_SAFE_INTEGER}/></label>
              <p>Only declare elevation when it is known throughout the whole ordinary route and at both endpoints. Every enrolled traveller needs a matching altitude residence declaration.</p>
            </>}
            <label className="block">Destination<select className={field} required name="exit"><option value="">Choose destination</option>{exits.map(x => <option key={x.id} value={x.id}>{x.name}</option>)}</select></label>
            <label className="block">Terrain<select className={field} required name="terrain" onChange={e => { setForest(e.target.value === 'forest'); setTracking(false); }}><option value="">Choose terrain</option>{terrains.map(t => <option key={t}>{t}</option>)}</select></label>
            <label className="block">Route scale
              <select className={field} name="scale" value={scale} onChange={e => { setScale(e.target.value); setPaceCheck(''); setTracking(false); }}>
                <option value="">Ordinary segment (up to one hour)</option>
                <option value="minute">Exact minute (200, 300, 400 feet)</option>
                <option value="hour">Exact hour (2, 3, 4 miles)</option>
                <option value="day">Exact day (18, 24, 30 miles; eight hours)</option>
                <option value="special">Special movement (whole travel hours)</option>
              </select>
            </label>
            {scale === 'special' && <>
              <p>Declare the known distance and one to eight whole hours. Speed and terrain exception come only from each traveller’s actual sustained source, not from this ruling. Use Special movement travel to preview.</p>
              <label className="block">Special travel hours<input className={field} required name="special_hours" type="number" min={1} max={8} step={1} /></label>
            </>}
            {scale && scale !== 'special' && <>
              <p>Exact scale requires an enrolled walking party. Enter the matching printed distance in feet (5,280 feet per mile), then use Enrolled scaled travel (separate from the ordinary up-to-one-hour action).</p>
              <label className="block">Public departure pace check
                <select className={field} name="pace_skill" value={paceCheck} onChange={e => setPaceCheck(e.target.value)}>
                  <option value="">None</option><option value="perception">Wisdom (Perception)</option><option value="survival">Wisdom (Survival)</option><option value="stealth">Dexterity (Stealth)</option>
                </select>
              </label>
              {paceCheck && <label className="block">Public pace check DC (1–30)<input className={field} required type="number" min={1} max={30} step={1} name="pace_dc" /></label>}
            </>}
            {forest && !scale && <label className="block">Public forest check
              <select className={field} name="forest_check" onChange={e => setTracking(e.target.value === 'track-known-trail')}>
                <option value="">None</option>
                <option value="navigation">Navigation · Survival · DC 15</option>
                <option value="search-known-trail">Search a known trail · Perception · DC 15</option>
                <option value="track-known-trail">Track a known trail · Survival · GM sets DC</option>
              </select>
            </label>}
            {forest && !scale && tracking && <label className="block">Public tracking DC (1–30)<input className={field} required type="number" min={1} max={30} step={1} name="tracking_dc" /></label>}
            <label className="block">Good road<select className={field} required name="road"><option value="">Choose road quality</option><option value="yes">Yes</option><option value="no">No</option></select></label>
          </>}
          {kind === 'movement' && <>
            <label className="block">Mode<select className={field} required name="mode"><option>walk</option><option>climb</option><option>swim</option><option value="acrobatic-wall">Acrobatic Movement: wall</option><option value="acrobatic-liquid">Acrobatic Movement: liquid</option></select></label>
            <label className="block">Surface or water check<select className={field} required name="movement_check"><option value="">Choose ruling</option><option value="not-required">Not required</option><option value="required-unresolved">Required, not resolved</option><option value="required-passed">Required and passed</option></select></label>
          </>}
          {kind === 'altitude' && <>
            {altitude_residence && <p>Current declared elevation {altitude_residence.feet} feet; {altitude_residence_days ?? 0} complete residence days. {altitude_acclimated?'Acclimated.':'Not acclimated.'}</p>}
            <label className="block">Current elevation in feet<input className={field} required name="altitude_feet" type="number" min={0} step={1} max={Number.MAX_SAFE_INTEGER}/></label>
            <label className="block">Native to this elevation<select className={field} required name="altitude_native"><option value="">Choose known fact</option><option value="yes">Yes</option><option value="no">No</option></select></label>
          </>}
          {kind === 'swim-hour' && <>
            <label className="block">Water depth in feet<input className={field} required name="water_depth" type="number" min={1} step={1} max={Number.MAX_SAFE_INTEGER} /></label>
            <label className="block">Water movement check<select className={field} required name="water_check"><option value="">Choose ruling</option><option value="not-required">Not required</option><option value="required-unresolved">Required, not resolved</option><option value="required-passed">Required and passed</option></select></label>
            <label className="block min-h-11"><input required type="checkbox" name="air_access" value="yes" /> Breathing is possible throughout the hour</label>
            <label className="block min-h-11"><input required type="checkbox" name="continuous_swim" value="yes" /> The character swims without a break for the whole hour</label>
          </>}
          {kind==='bullseye'&&<>
            <label className="block">Actual carried Bullseye Lantern<select className={field} required name="bullseye_lantern"><option value="">Choose lantern</option>{bullseye_lanterns?.map(l=><option key={l.id} value={l.id}>{l.name} ({l.id.slice(0,8)})</option>)}</select></label>
            <p>Choose only actual targets inside the directional 60-foot bright cone or 60 feet farther of dim light. Unknown direction is not lit.</p>
            {bullseye_targets?.map(t=><label className="block min-h-11" key={t.id}><input type="checkbox" name="bullseye_inside" value={t.id}/> In actual cone: {t.name}</label>)}
            <label className="block min-h-11"><input type="checkbox" name="bullseye_confirmed" value="yes" required/> I have ruled on which creatures are in the Cone</label>
          </>}
          {kind==='tinderbox-fire'&&<>
            <label className="block">Known fire object<select className={field} required name="fire_target"><option value="">Choose actual object</option>{tinderbox_fire_choices?.map(o=><option key={o.id} value={o.id}>{o.name}</option>)}</select></label>
            <label className="block">Actual ready fuel<select className={field} required name="ready_fuel"><option value="">Choose fact</option><option value="exposed">Exposed fuel (Bonus Action)</option><option value="prepared-unexposed">Other prepared fire (one minute)</option></select></label>
            <label className="block min-h-11"><input type="checkbox" name="fuel_confirmed" value="yes" required/> This exact object has actual ready ordinary fuel</label>
          </>}
          {kind==='oil-square'&&<>
            <p>{oil_square_id?(oil_square_lit?'Existing burning square.':'Existing unlit square.'):'Choose one actual level five-foot square; the declaration does not pour Oil.'}</p>
            <label className="block">Known square distance in feet<input className={field} required name="oil_distance" type="number" min={0} max={oil_square_id?1000:5} step={1}/></label>
            <label className="block min-h-11"><input required name="oil_level" type="checkbox" value="yes"/> This exact square is level ground</label>
            <label className="block">Membership timing<select className={field} required name="oil_membership"><option value="current">Current observed membership</option>{oil_square_id&&<option value="step">After actual next five-foot step</option>}</select></label>
            <p>Choose every creature actually occupying this square; no geometry is inferred.</p>
            {oil_square_choices?.map(c=><label className="block min-h-11" key={c.id}><input type="checkbox" name="oil_member" value={c.id}/> {c.name}</label>)}
          </>}
          {kind==='flaming-sphere'&&<>
            <label className="block">Sphere centre distance from caster in feet<input className={field} required name="sphere_distance" type="number" min={0} max={60} step={1}/></label>
            <p>Exact five-foot diameter, not radius.</p>
            <label className="block min-h-11"><input type="checkbox" name="sphere_ground" value="yes" required/> The sphere is on actual ground</label>
            <label className="block min-h-11"><input type="checkbox" name="sphere_empty" value="yes" required/> The ground space is unoccupied</label>
            <label className="block min-h-11"><input type="checkbox" name="sphere_clear" value="yes" required/> The path to the point is clear</label>
            <p>Choose every actual contacting flammable object; leave unselected if there is no contact.</p>
            {flaming_sphere_objects?.map(o=><label className="block min-h-11" key={o.id}><input type="checkbox" name="sphere_contact" value={o.id}/> Touches {o.name}</label>)}
            <p>Measure from the sphere itself, not from the caster. Leave unknown distances blank.</p>
            {flaming_sphere_targets?.map(t=><label className="block" key={t.id}>Sphere distance to {t.name} in feet<input className={field} type="number" name={'sphere_light_'+t.id} min={0} max={10000} step={1}/></label>)}
          </>}
          {kind==='ice-step'&&<>
            <p>{ice_tracked?(ice_occupied?'Confirmed currently on ice.':'Confirmed currently outside ice.'):'No ice occupancy recorded. Rule only on entry from dry ground.'}</p>
            <label className="block">Actual next movement<select className={field} required name="ice_step_kind"><option value="">Choose movement</option><option value="combat-move">Five-foot step</option><option value="combat-approach">Approach</option><option value="combat-retreat">Retreat</option></select></label>
            <label className="block">Known ice transition<select className={field} required name="ice_transition"><option value="">Choose fact</option>{!ice_occupied&&<option value="enter">Enter ice from dry ground</option>}{ice_occupied&&<option value="stay">Stay on ice</option>}{ice_occupied&&<option value="leave">Leave ice for dry ground</option>}{ice_tracked&&!ice_occupied&&<option value="outside">Stay outside ice</option>}</select></label>
            <p>No ice is inferred by distance. Each later movement needs a fresh ruling; teleportation and unsupported movement are unavailable while tracked.</p>
          </>}
          {kind==='flame-exposure'&&<>
            <label className="block">Known burning object<select className={field} required name="flame_object"><option value="">Choose object</option>{weather_flames?.map(o=><option key={o.id} value={o.id}>{o.name}{o.mode?' · '+o.mode:''}</option>)}</select></label>
            <label className="block">Actual exposure<select className={field} required name="flame_mode"><option value="">Choose fact</option><option value="open">Open flame</option><option value="protected">Protected flame</option></select></label>
          </>}
          {kind==='scene-weather'&&<>
            <p>Current precipitation: {weather_mode||'no ruling yet'}.</p>
            <label className="block">Weather<select className={field} name="weather_mode" required><option value="">Choose fact</option><option value="clear">End heavy precipitation</option><option value="heavy-snow">Heavy snow</option><option value="heavy-rain" disabled={!rain_ready}>Heavy rain</option></select></label>
            {!rain_ready&&<p>Rain unavailable until all actual ordinary flame exposure facts are resolved.</p>}
            <label className="block min-h-11"><input type="checkbox" name="whole_scene" value="yes" required/> Applies throughout the known scene</label>
          </>}
          {kind==='scene-ground'&&<>
            <p>Current ground: {ground_mode==='stone'?'stone':ground_mode==='other'?'not stone':'no ruling yet'}.</p>
            <label className="block">Ground<select className={field} name="ground_mode" required><option value="">Choose fact</option><option value="stone">Natural or worked stone</option><option value="other">Something else</option></select></label>
            <label className="block min-h-11"><input type="checkbox" name="whole_scene" value="yes" required/> Applies throughout the known scene</label>
          </>}
          {kind==='air'&&<>
            {air&&<p>Current state: {air.mode==='choking'?'choking':'non-water airless'}; {air.remaining_seconds} seconds of breath remain (limit {air.breath_seconds}).</p>}
            <label className="block">Actual breathing fact<select className={field} required name="air_mode">
              <option value="">Choose a ruling</option>
              {air_active_turn&&air?.mode!=='choking'&&<option value="airless-nonwater">No breathable air, non-water</option>}
              {air_active_turn&&<option value="choking">Choking</option>}
              {air&&air_recovery_available&&<option value="breathing">Breathing resumed</option>}
            </select></label>
            {air&&!air_recovery_available&&<p>Breathing recovery needs a known ordinary movement account before restoring Exhaustion-derived Speed; unresolved Dash costs cannot be refunded.</p>}
          </>}
          {kind==='burning-contact' && <>
            <label className="block">Known burning object<select className={field} name="burning_object" required><option value="">Choose object</option>{burning_objects?.map(x=><option key={x.id} value={x.id}>{x.name}</option>)}</select></label>
            <label className="block min-h-11"><input required type="checkbox" name="burning_contact" value="yes"/> The creature caught fire by contact</label>
          </>}
          {(kind==='burning-contact'||kind==='burning-ground')&&burning_ground_available&&<label className="block min-h-11"><input type="checkbox" name="burning_ground" value="yes" required={kind==='burning-ground'}/> The ground here is safe to roll on</label>}
          {kind === 'fall' && <label className="flex items-center min-h-11 gap-2"><input type="checkbox" name="flying" value="yes" />Record height while Fly is active</label>}
          {kind === 'fall' && <label className="block">Landing<select className={field} required name="landing"><option value="">Choose landing</option><option value="solid">Solid ground</option><option value="water">Water</option></select></label>}
          {kind === 'party' && <fieldset>
            <legend>Explicit travellers at this location</legend>
            {(travel_party_choices ?? []).map(x => <label key={x.id} className="flex items-center min-h-11 gap-2">
              <input type="checkbox" name="members" value={x.id} defaultChecked={x.id === actor} disabled={x.id === actor} />{x.name}
            </label>)}
            <p>The current actor must travel. Other characters are not enrolled unless checked. Unknown or unsupported Speeds prevent enrollment.</p>
          </fieldset>}
          {kind !== 'flaming-sphere' && kind !== 'party' && kind !== 'movement' && kind !== 'swim-hour' && kind !== 'altitude' && kind !== 'backpack-volume' && kind !== 'burning-contact' && kind !== 'burning-ground' && kind !== 'air' && kind !== 'scene-weather' && kind !== 'scene-ground' && kind !== 'flame-exposure' && kind !== 'ice-step' && kind !== 'oil-square' && kind !== 'tinderbox-fire' && kind !== 'bullseye' && <label className="block">{kind === 'fall' ? 'Height' : 'Distance'} in feet<input className={field} type="number" name="feet" required min={kind === 'route' ? 1 : 0} step={1} max={Number.MAX_SAFE_INTEGER} /></label>}
          <button className={button} type="submit">Review ruling</button>
        </div>}
    </form>}
    {location_id && <PrivateHearingContacts key={campaign + ':' + actor + ':' + location_id} campaign={campaign} actor={actor} location={location_id} />}
  </div>;
}
