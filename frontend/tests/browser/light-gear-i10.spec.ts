import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  for (const mode of ['lower', 'hold', 'attack'] as const) {
    test(`I10 ${mode} confirms once and recovers delivery at ${width}px`, async ({ page, game }) => {
      void game;
      await page.setViewportSize({ width, height: 844 });
      const torch=mode!=='lower', id=torch?'torch':'hooded-lantern', label=torch?'Torch':'Hooded Lantern';
      const intent={actor_id:'hero',kind:mode==='attack'?'martial-attack':'item-use',entry_id:mode==='attack'?id:id+':lamp-'+mode};
      const options=mode==='attack'?['Torch, one hand, melee, reach 5 feet: 1 fire; critical hit: 1.']:[mode==='lower'?'Lower hood: only Dim Light within 5 feet.':'Hold the Torch in a known free hand.'];
      let saved:unknown=null, confirms=0, recovered=false;
      await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,capabilities:[]}}}));
      await page.route('**/api/v1/campaigns/alpha/character/inventory',route=>route.fulfill({json:[{id,name:label,campaign_id:'alpha',player_character_id:'hero',item_type:'misc',rarity:'common',quantity:1,equipped:mode==='attack',properties:{srd521_id:id}}]}));
      await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
        const url=new URL(route.request().url());if(url.searchParams.get('entry_id')!==intent.entry_id)return route.fulfill({json:{available:false,reason:'Other unavailable'}});
        expect(url.searchParams.get('kind')).toBe(intent.kind);
        return route.fulfill({json:{...startingEquipmentPreview(),intent,targets:mode==='attack'?[{id:'foe',label:'Known foe'}]:[],options,costs:[{resource_id:mode==='attack'?'attack-action':'bonus-action',amount:1}],source_ids:[]}});
      });
      await page.route('**/api/v1/campaigns/alpha/action?*',route=>{if(saved)recovered=true;return route.fulfill({json:saved?{result:saved}:null})});
      await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{const req=route.request().postDataJSON();expect(req.intent).toEqual(intent);if(mode==='attack')expect(req.target_id).toBe('foe');confirms++;saved={action_id:req.action_id,turn_number:4,narrative:'Source action saved.',combat_active:false,state_changes:[],resolution_events:[]};return route.abort('failed')});
      await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
      const preview=page.getByRole('button',{name:mode==='attack'?'Preview torch attack Torch':`Preview lamp ${mode} ${label}`,exact:true});
      await preview.click();await expect(page.getByText(options[0],{exact:false})).toBeVisible();
      await page.getByRole('button',{name:mode==='attack'?'Cancel torch attack':'Cancel lamp',exact:true}).click();expect(confirms).toBe(0);
      await preview.click();const confirm=page.getByRole('button',{name:mode==='attack'?'Confirm torch attack':'Confirm lamp',exact:true});
      if(mode==='attack'){await expect(confirm).toBeDisabled();await page.getByLabel('Torch attack target').selectOption('foe')}
      await confirm.click();await expect(page.getByText(mode==='attack'?/Retry torch attack/:/Retry lamp/)).toBeVisible();
      await page.reload();await tab.click();await expect.poll(()=>recovered).toBe(true);expect(confirms).toBe(1);
    });
  }
}
