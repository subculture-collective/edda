import { test, expect, signIn } from './fixtures';
import { character, campaign } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`GM swimming exposure and same-action receipt at ${width}px`,async ({page,game})=>{
    await page.setViewportSize({width,height:844});
    const root='**/api/v1/campaigns/alpha';
    const current={...campaign(),rules_version:'srd-5.2.1'};
    const intent={actor_id:'hero',kind:'deep-water-swim-hour'};
    let saved:unknown=null, confirms=0,writes=0, previewReads=0;
    let previewActor='hero', revision='swim-confirm', firstRequest:unknown;
    await page.route(root,r=>r.fulfill({json:current}));
    await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:fixture.sheet}}));
    await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[],swim_revision:'current-scene'}}));
    await page.route(root+'/rulings/swim-hour',r=>{
      expect(r.request().postDataJSON()).toEqual({actor_id:'hero',location_id:'gate',revision:'current-scene',depth_feet:101,air_access:true,continuous_swim:true,water_check:'required-passed'});
      writes++;return r.fulfill({json:{id:'swim'}});
    });
    await page.route(root+'/character/action-preview?*',r=>{
      const query=new URL(r.request().url()).searchParams;
      const kind=query.get('kind');
      if (kind===intent.kind) {
        expect(query.get('actor_id')).toBe('hero');
        expect(r.request().headers().authorization).toBe('Bearer fixture-token');
        previewReads++;
      }
      const available=writes>0&&kind===intent.kind;
      return r.fulfill({json:{...startingEquipmentPreview(),intent:{...intent,actor_id:previewActor},available,expected_revision:revision,reason:'Ask the GM to declare one continuous swimming hour at a known depth.',options:['One hour at 101 feet. DC 10 Constitution save.'],targets:[],costs:[],source_ids:[]}});
    });
    await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
    await page.route(root+'/action/confirm',r=>{
      const req=r.request().postDataJSON();
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      expect(req).toMatchObject({intent,expected_revision:'swim-next'});
      expect(req.target_id).toBeUndefined();confirms++;
      if (firstRequest) {
        expect(req).toEqual(firstRequest);
        return r.fulfill({json:saved});
      }
      firstRequest=req;
      saved={action_id:req.action_id,turn_number:4,narrative:'Constitution save 5 against DC 10: failure. Exhaustion 0 → 1.',combat_active:false,state_changes:[],resolution_events:[]};
      return r.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
    const panel=page.getByRole('region',{name:'Swimming hour',exact:true});
    await panel.getByRole('button',{name:'Swimming hour',exact:true}).click();
    await panel.getByRole('button',{name:'Preview swimming hour'}).click();
    await expect(panel).toContainText('Ask the GM');
    await expect(panel.getByRole('button',{name:'Confirm swimming hour'})).toHaveCount(0);
    await panel.getByRole('button',{name:'Cancel swimming hour'}).click();
    await page.getByRole('button',{name:'GM rulings'}).click();
    const form=page.getByRole('region',{name:'GM rulings'});
    await form.getByLabel('Ruling for Mira').selectOption('swim-hour');
    await form.getByLabel('Water depth in feet').fill('101');
    await form.getByLabel('Water movement check').selectOption('required-passed');
    await form.getByLabel('Breathing is possible throughout the hour').check();
    await form.getByLabel('The character swims without a break for the whole hour').check();
    await form.getByRole('button',{name:'Review ruling'}).click();
    await expect(form).toContainText('one continuous swimming hour at 101 feet');
    expect(writes).toBe(0);
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('Ruling recorded');
    const prepare=async()=>{await panel.getByRole('button',{name:'Preview swimming hour'}).click();await expect(panel).toContainText('DC 10 Constitution save');};
    await prepare(); await panel.getByRole('button',{name:'Cancel swimming hour'}).click();expect(confirms).toBe(0);
    const toggle=panel.getByRole('button',{name:'Swimming hour',exact:true});
    const confirm=panel.getByRole('button',{name:'Confirm swimming hour',exact:true});
    await prepare();
    const beforeHide=previewReads;
    await toggle.click();await toggle.click();
    await expect(confirm).toHaveCount(0);
    expect(previewReads).toBe(beforeHide);

    await prepare();
    revision='swim-next';
    await confirm.click();
    await expect(panel.getByRole('alert')).toContainText('Nothing was sent');
    expect(confirms).toBe(0);
    await prepare();
    previewActor='some-other-actor';
    await confirm.click();
    await expect(panel.getByRole('alert')).toContainText('Nothing was sent');
    expect(confirms).toBe(0);

    previewActor='hero';
    await prepare();await confirm.click();
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery');
    const beforeRecovery=previewReads;
    // The native ruling has been consumed by the successful unacknowledged
    // write. A manual receipt retry must not try to prepare a new hour.
    revision='unavailable-old-hour';
    if(width===390){
      await toggle.click();await toggle.click();
      await panel.getByRole('button',{name:'Retry swimming hour'}).click();
    }else{
      await page.reload();await tab.click();
    }
    await expect(panel).toContainText('Exhaustion 0 → 1');
    expect(previewReads).toBe(beforeRecovery);
    expect(confirms).toBe(width===390?2:1);expect(writes).toBe(1);expect(game.actions).toEqual([]);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
