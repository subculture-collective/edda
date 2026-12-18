import { test, expect, signIn } from './fixtures';
import { character, campaign } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`explicit extended travel own receipt and reconnect at ${width}px`, async ({page,game})=>{
    await page.setViewportSize({width,height:844});
    const root='**/api/v1/campaigns/alpha';
    const current={...campaign(),rules_version:'srd-5.2.1'};
    const intent={actor_id:'hero',kind:'travel-hour',entry_id:'extended:normal'};
    let saved:unknown=null,confirms=0;
    const save={day:1,hour:9,dc:11,check:{total:10,outcome:'failure'},exhaustion:{before:0,after:1}};
    await page.route(root,r=>r.fulfill({json:current}));
    await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:{...fixture.sheet,travel_paces:['slow','normal','fast']}}}));
    await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{
      actor_id:'hero',name:'Mira',location_id:'gate',exits:[],
      travel_record:{day:1,seconds:saved?32400:30600,...(saved ? {saves:[save]} : {})},
    }}));
    await page.route(root+'/character/action-preview?*',r=>{
      const entry=new URL(r.request().url()).searchParams.get('entry_id');
      const available=entry==='extended:normal';
      return r.fulfill({json:{...startingEquipmentPreview(),intent:{...intent,entry_id:entry},available,expected_revision:'extended-route',
        reason:'This route needs the separate Extended Travel confirmation.',
        options:['Individual Constitution saving throw after eight travel hours. Other travellers’ saves are private.'],
        targets:[{id:'wood',label:'Wood: 30 minutes; your completed travel hour 9 Constitution save DC 11',...(available?{}:{unavailable_reason:'Extended Travel confirmation required'})}],costs:[],source_ids:[],
      }});
    });
    await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
    await page.route(root+'/action/confirm',r=>{
      const request=r.request().postDataJSON();
      expect(request).toMatchObject({intent,target_id:'wood',expected_revision:'extended-route'});
      confirms++;
      saved={action_id:request.action_id,turn_number:4,narrative:'Your travel hour 9 Constitution save: 10 against DC 11, failure. Exhaustion 0 → 1.',combat_active:false,state_changes:[],resolution_events:[]};
      return r.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});
    await tab.click();
    const panel=page.getByRole('region',{name:'Extended Travel',exact:true});
    await panel.getByRole('button',{name:'Extended Travel',exact:true}).click();
    const preview=async()=>{
      await panel.getByLabel('Extended travel pace').selectOption('normal');
      await panel.getByRole('button',{name:'Preview extended travel'}).click();
      await expect(panel).toContainText('hour 9 Constitution save DC 11');
      await panel.getByRole('combobox',{name:/^Extended destination/}).selectOption('wood');
    };
    await preview();await panel.getByRole('button',{name:'Cancel extended travel'}).click();
    expect(confirms).toBe(0);
    await preview();await panel.getByRole('button',{name:'Confirm extended travel'}).click();
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();
    await expect(panel).toContainText('Exhaustion 0 → 1');
    await panel.getByText('Your private travel record').click();
    await expect(panel).toContainText('Hour 9 · Constitution save 10 against DC 11: failure.');
    expect(confirms).toBe(1);expect(game.actions).toEqual([]);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
