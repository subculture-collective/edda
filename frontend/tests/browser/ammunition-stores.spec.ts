import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) for (const scenario of ['quiver', 'pouch', 'recover'] as const) {
  test(`ammunition ${scenario}, cancel and reconnect at ${width}px`, async ({ page,game }) => {
    const recover = scenario === 'recover';
    const pouch = scenario === 'pouch';
    void game;
    await page.setViewportSize({width,height:844});
    const mode = recover ? 'ammo recovery' : 'ammo store';
    const intent = {actor_id:'hero',kind:recover?'ammo-recover':'ammo-store',entry_id:recover?'':pouch?'pellets:pouch':'arrows:quiver'};
    let confirmations=0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({json:[
      {id:'arrows',name:'Arrows',item_type:'misc',rarity:'common',campaign_id:'alpha',player_character_id:'hero',quantity:recover?0:20,equipped:false,properties:recover?{srd521_id:'arrows',srd521_ammo_encounter:'battle'}:{srd521_id:'arrows'}},
      {id:'quiver',name:'Quiver',item_type:'misc',rarity:'common',campaign_id:'alpha',player_character_id:'hero',quantity:1,equipped:false,properties:{srd521_id:'quiver'}},
      ...(pouch ? [
        {id:'pellets',name:'Sling bullets',item_type:'misc',rarity:'common',campaign_id:'alpha',player_character_id:'hero',quantity:20,equipped:false,properties:{srd521_item:'srd-5.2.1:content/items/ammunition/variant/bullets-sling',srd521_ammunition_unit:'piece'}},
        {id:'old',name:'Legacy bullets',item_type:'misc',rarity:'common',campaign_id:'alpha',player_character_id:'hero',quantity:20,equipped:false,properties:{srd521_id:'bullets-sling'}},
        {id:'pouch',name:'Pouch',item_type:'misc',rarity:'common',campaign_id:'alpha',player_character_id:'hero',quantity:1,equipped:false,properties:{srd521_id:'pouch'}},
      ] : []),
    ]}));
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,prone:false}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id') ?? '').toBe(intent.entry_id);
      return route.fulfill({json:{...startingEquipmentPreview(),intent,targets:[],options:['Ammunition action ready.'],costs:[],source_ids:[]}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
      const request=route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      saved={action_id:request.action_id,turn_number:4,narrative:'Ammunition action saved.',combat_active:false,state_changes:[],resolution_events:[]};
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
    const open=page.getByRole('button',{name: recover?'Preview ammo recovery from last battlefield (one minute)':pouch?'Preview ammo store Sling bullets into Pouch':'Preview ammo store Arrows into Quiver'});
    if (pouch) await expect(page.getByRole('button', {name: 'Preview ammo store Legacy bullets into Pouch'})).toHaveCount(0);
    await open.click();
    await expect(page.getByText('Ammunition action ready.')).toBeVisible();
    await page.getByText('Cancel '+mode).click();
    expect(confirmations).toBe(0);
    await open.click(); await page.getByText('Confirm '+mode).click();
    await expect(page.getByText('Retry '+mode)).toBeVisible();
    await page.reload(); await tab.click();
    await expect(page.getByRole('region',{name:'Saved '+mode+' result'})).toContainText('Ammunition action saved.');
    expect(confirmations).toBe(1);
  });
}
