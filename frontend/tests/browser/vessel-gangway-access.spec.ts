import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const actor = '11111111-1111-4111-8111-111111111111';
const shore = '22222222-2222-4222-8222-222222222222';
const deck = '33333333-3333-4333-8333-333333333333';
const vessel = '44444444-4444-4444-8444-444444444444';
const party = '55555555-5555-4555-8555-555555555555';
const atSea = '66666666-6666-4666-8666-666666666666';
type Policy = {policy_revision:number;gangway_present:boolean;shore_to_deck:boolean;deck_to_shore:boolean};

for (const width of [390, 1440]) {
  test(`reviews and records exact directional gangway rulings at ${width}px`, async ({page,game})=>{
    await page.setViewportSize({width,height:844});
    expect(game.requests).toEqual([]);
    let revision=7;
    let mode:'neutral'|'foreign'|'mismatch'|'eligible'='neutral';
    let current:Policy|null=null;
    const operations:string[]=[];
    const events=new Set<string>();
    const row={row:'Rowboat',hit_points:50,hit_points_maximum:50,berth:'berthed'};
    await page.route(root,route=>route.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
    await page.route(root+'/character',route=>route.fulfill({json:{
      ...character(),id:actor,current_location_id:shore,rules_version:'srd-5.2.1',
      sheet:{...fixture.sheet,transports:{animals:[],vehicles:[],gear:[],vessels:[
        {...row,id:vessel,name:'Lark'}, {...row,id:party,name:'Party boat',party:true},
        {...row,id:atSea,name:'At sea',berth:'at-sea'},
      ]}},
    }}));
    await page.route(root+'/character/action-preview?*',route=>route.fulfill({json:{available:false}}));
    await page.route(root+'/rulings/scene?*',route=>route.fulfill({json:{actor_id:actor,location_id:shore,name:'Mira',exits:[]}}));
    await page.route(root+'/transport/vessels/**/gangway-access*',route=>{
      const req=route.request();
      const url=new URL(req.url());
      expect(url.pathname.endsWith('/'+vessel+'/gangway-access')).toBe(true);
      expect(req.headers().authorization).toBe('Bearer fixture-token');
      const scope={vessel_id:vessel,actor_id:mode==='mismatch'?party:actor,shore_id:shore,deck_id:deck,vessel_revision:revision};
      operations.push(req.method());
      if(req.method()==='GET'){
        expect(url.searchParams.toString()).toBe('actor_id='+actor);
        if(mode==='neutral')return route.fulfill({json:{scope:null,policy:null}});
        if(mode==='foreign')return route.fulfill({status:404,json:{error:'Undisclosed fact'}});
        return route.fulfill({json:{scope,policy:current}});
      }
      expect(req.method()).toBe('PUT');
      expect(url.search).toBe('');
      const {event_id,...body}=req.postDataJSON();
      expect(event_id).toMatch(/^[0-9a-f-]{36}$/);
      expect(events.has(event_id)).toBe(false);
      events.add(event_id);
      const expected=current?.policy_revision??0;
      expect(body).toEqual({...scope,expected_policy_revision:expected,gangway_present:true,
        shore_to_deck:expected===0,deck_to_shore:false});
      current={policy_revision:expected+1,gangway_present:true,shore_to_deck:expected===0,deck_to_shore:false};
      return expected===1&&width===390?route.abort('failed'):route.fulfill({json:{scope,policy:current}});
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab',{name:'Character',exact:true}).click();
    await page.getByRole('button',{name:'GM rulings',exact:true}).click();
    const panel=page.getByRole('region',{name:'Private directional gangway ruling'});
    const vesselPicker=panel.getByLabel('Individually owned vessel for gangway');
    const check=panel.getByRole('button',{name:'Check gangway ruling'});
    const review=panel.getByRole('button',{name:'Review gangway ruling',exact:true});
    const confirm=panel.getByRole('button',{name:'Confirm gangway ruling'});
    const draft=panel.getByRole('group',{name:'Review exact directional gangway ruling'});
    await expect(vesselPicker.locator('option')).toHaveCount(2);
    await expect(check).toBeDisabled();
    await vesselPicker.selectOption(vessel);
    expect(operations).toEqual([]);
    for(const failure of ['neutral','foreign','mismatch'] as const){
      mode=failure;
      await check.click();
      await expect(panel.getByRole('status')).toContainText('Nothing was sent');
      await expect(review).toHaveCount(0);
      await expect(panel).not.toContainText('Undisclosed fact');
    }
    mode='eligible';
    await check.click();
    await expect(panel).toContainText('No gangway ruling was confirmed');
    await expect(review).toBeDisabled();
    const directions=async(presence:string,forward:string,reverse:string)=>{
      await panel.getByLabel('Physical gangway present').selectOption(presence);
      await panel.getByLabel('Shore to deck allowed').selectOption(forward);
      await panel.getByLabel('Deck to shore allowed').selectOption(reverse);
    };
    await directions('no','yes','no');
    await expect(review).toBeDisabled();
    await expect(panel).toContainText('An absent gangway cannot allow passage');
    await directions('yes','yes','no');
    await review.click();
    await expect(draft).toContainText('Shore '+shore+', deck '+deck);
    await expect(draft).toContainText('Shore to deck: allowed. Deck to shore: closed.');
    await panel.getByRole('button',{name:'Cancel gangway ruling'}).click();
    expect(events.size).toBe(0);
    await review.click();
    revision++;
    await confirm.click();
    await expect(panel.getByRole('status')).toContainText('Nothing was sent');
    expect(events.size).toBe(0);
    await directions('yes','yes','no');
    await review.click();
    await confirm.click();
    await expect(panel.getByRole('status')).toContainText('The server acknowledged');
    await expect(panel).toContainText('Last checked ruling: Gangway present. Shore to deck: allowed. Deck to shore: closed.');
    expect(operations.slice(-3)).toEqual(['GET','PUT','GET']);
    await directions('yes','no','no');
    await review.click();
    await expect(draft).toContainText('Prior ruling revision 1');
    await confirm.click();
    await expect(panel).toContainText('Last checked ruling: Gangway present. Shore to deck: closed. Deck to shore: closed.');
    await expect(panel.getByRole('status')).toContainText(width===390?'No retry was sent.':'The server acknowledged');
    expect(operations.slice(-3)).toEqual(['GET','PUT','GET']);
    expect(events.size).toBe(2);
    await check.click();
    expect(events.size).toBe(2);
  });
}
