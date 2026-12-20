import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  for (const mode of ['lower', 'raise'] as const) {
    test(`Hooded Lantern ${mode} confirms once and recovers delivery at ${width}px`, async ({ page, game }) => {
      void game;
      await page.setViewportSize({ width, height: 844 });
      const id='hooded-lantern', label='Hooded Lantern';
      const intent={actor_id:'hero',kind:'item-use',entry_id:id+':lamp-'+mode};
      const options=[mode==='lower'?'Lower hood: only Dim Light within 5 feet.':'Raise hood: Bright Light within 30 feet.'];
      let saved:unknown=null, confirms=0, recovered=false;
      await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,capabilities:[]}}}));
      await page.route('**/api/v1/campaigns/alpha/character/inventory',route=>route.fulfill({json:[{id,name:label,campaign_id:'alpha',player_character_id:'hero',item_type:'misc',rarity:'common',quantity:1,equipped:false,properties:{srd521_id:id}}]}));
      await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
        const url=new URL(route.request().url());if(url.searchParams.get('entry_id')!==intent.entry_id)return route.fulfill({json:{available:false,reason:'Other unavailable'}});
        expect(url.searchParams.get('kind')).toBe(intent.kind);
        return route.fulfill({json:{...startingEquipmentPreview(),intent,targets:[],options,costs:[{resource_id:'bonus-action',amount:1}],source_ids:[]}});
      });
      await page.route('**/api/v1/campaigns/alpha/action?*',route=>{if(saved)recovered=true;return route.fulfill({json:saved?{result:saved}:null})});
      await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{const req=route.request().postDataJSON();expect(req.intent).toEqual(intent);confirms++;saved={action_id:req.action_id,turn_number:4,narrative:'Source action saved.',combat_active:false,state_changes:[],resolution_events:[]};return route.abort('failed')});
      await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
      const preview=page.getByRole('button',{name:`Preview lamp ${mode} ${label}`,exact:true});
      await preview.click();await expect(page.getByText(options[0],{exact:false})).toBeVisible();
      await page.getByRole('button',{name:'Cancel lamp',exact:true}).click();expect(confirms).toBe(0);
      await preview.click();const confirm=page.getByRole('button',{name:'Confirm lamp',exact:true});
      await confirm.click();await expect(page.getByText(/Retry lamp/)).toBeVisible();
      await page.reload();await tab.click();await expect.poll(()=>recovered).toBe(true);expect(confirms).toBe(1);
    });
  }
}
