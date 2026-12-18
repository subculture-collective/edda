import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440,390]) for (const mode of ['eat','give']) {
  test(`Goodberry ${mode}: cancel and reconnect at ${width}px`,async({page,game})=>{
    void game;
    await page.setViewportSize({width,height:844});
    const root='**/api/v1/campaigns/alpha';
    const intent={actor_id:'hero',kind:'item-use',entry_id:'berry:'+mode};
    let confirmations=0,saved:unknown=null;
    await page.route(root+'/character/inventory',r=>r.fulfill({json:saved?[]:[{id:'berry',name:'Goodberry',item_type:'consumable',rarity:'common',description:'Actual berry',campaign_id:'alpha',player_character_id:'hero',quantity:1,equipped:false,properties:{srd521_id:'goodberry'}}]}));
    await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,prone:false}}}));
    await page.route(root+'/character/action-preview?*',r=>{
      const q=new URL(r.request().url()).searchParams;
      expect(q.get('kind')).toBe('item-use');expect(q.get('entry_id')).toBe(intent.entry_id);
      return r.fulfill({json:{...startingEquipmentPreview(),intent,targets:mode==='give'?[{id:'recipient',label:'Known recipient'}]:[],options:[mode==='eat'?'Bonus Action: one HP and 24 hours nourishment.':'Hand over one berry; original expiry remains.'],costs:[],source_ids:[]}});
    });
    await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
    await page.route(root+'/action/confirm',r=>{
      const request=r.request().postDataJSON();expect(request.intent).toEqual(intent);
      if(mode==='give')expect(request.target_id).toBe('recipient');else expect(request.target_id).toBeUndefined();
      confirmations++;saved={action_id:request.action_id,turn_number:4,narrative:'Goodberry '+mode+' saved.',combat_active:false,state_changes:[],resolution_events:[]};return r.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
    const region=page.getByRole('region',{name:mode==='eat'?'Eat Goodberry':'Give Goodberry',exact:true});
    const open=region.getByRole('button',{name:`Preview berry ${mode} Goodberry (berry)`});
    await open.click();if(mode==='give'){await expect(region.getByRole('button',{name:'Confirm berry give'})).toBeDisabled();await region.getByLabel('Co-located recipient').selectOption('recipient');}
    await region.getByRole('button',{name:`Cancel berry ${mode}`}).click();expect(confirmations).toBe(0);
    await open.click();if(mode==='give')await region.getByLabel('Co-located recipient').selectOption('recipient');
    await region.getByRole('button',{name:`Confirm berry ${mode}`}).click();await expect(region.getByRole('button',{name:`Retry berry ${mode}`})).toBeVisible();
    await page.reload();await tab.click();await expect(page.getByRole('region',{name:`Saved berry ${mode} result`})).toContainText('Goodberry '+mode+' saved.');
    expect(confirmations).toBe(1);
  });
}
