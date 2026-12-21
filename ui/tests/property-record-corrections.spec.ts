import { expect, test } from './fixtures';

const parcel = '33333333-3333-4333-8333-333333333333';
const stamp = '2026-11-20T12:00:00Z';
const changes = Array.from({length: 7}, (_, i) => ({id: 7-i, source: i===6?'devnet':'devnet_history', year: null, field: i===6?'total_tax.state':'payment_history', old: i===6?'missing':[{year: 2025, due: {state:'value', cents: 100000}, paid: {state:'value', cents: i}, unpaid: {state:'value', cents: 100000-i}, date_paid: ''}], new: i===6?'empty':[{year: 2025, due: {state:'value', cents: 100000}, paid: {state:'value', cents: i+1}, unpaid: {state:'value', cents: 99999-i}, date_paid: '1/2/2025'}], changed_at: stamp}));

for (const surface of ['global', 'parcel'] as const) {
  test(`${surface} Research reviews only fully displayed changes and leaves concurrent new change`, async ({page}, info) => {
    await page.emulateMedia({reducedMotion: 'reduce'});
    const origin = `http://127.0.0.1:${process.env.PLAYWRIGHT_PORT ?? '5174'}`;
    await page.route('**/*', route => {
      const url = new URL(route.request().url());
      if (url.origin !== origin || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
      return route.continue();
    });
    await page.route('**/api/me', route => route.fulfill({json: {id:'fixture', name:'Buyer', email:'buyer@example.test'}}));
    await page.route('**/api/me/crm/tasks*', route => route.fulfill({json:{items:[], next:''}}));
    await page.route('**/api/me/records/checks*', route => route.fulfill({json:{items:[{parcel_id:parcel,parcel_number:'00012345',address:'1 Fixture Lane',enabled:true,revision:2,interval_minutes:1440,excluded:false,next_due:stamp,spatialest_paused:false,devnet_paused:false,latest_status:"",latest_at:null,unreviewed_changes:7}],next:''}}));
    {
      await page.route('**/api/coverage*', route => route.fulfill({json:{counties:[]}}));
  await page.route(`**/api/v1/parcels/${parcel}`, route => route.fulfill({json:{parcel:{parcel_number:'00012345',address:'1 Fixture Lane',mapped_acres:'1',updated_at:stamp},location:null,source:'Fixture',owner_labels:null,sales:[]}}));
      await page.route(`**/api/me/favorites/${parcel}`, route => route.fulfill({json:{parcel_id:parcel,revision:1,favorite:true,excluded:false,state_id:'11111111-1111-4111-8111-111111111111'}}));
      await page.route(`**/api/me/favorites/${parcel}/notes*`, route => route.fulfill({json:{items:[],next:''}}));
      await page.route(`**/api/me/parcels/${parcel}/tasks*`, route => route.fulfill({json:{items:[],next:''}}));
    }
    let through = 0, revision = 1, requests = 0, concurrent = false;
const snapshots = Array.from({length:7}, (_,i)=>({id:7-i,source:'devnet',year:2025,observed_at:stamp,source_date:'',facts:{pid:'00012345',address:`Observation ${7-i}`,total_tax:{state:'missing'}}}));
const pageErrors:string[]=[],serverErrors:string[]=[];
const changeCursors:number[]=[],snapshotCursors:number[]=[];
page.on('pageerror',error=>pageErrors.push(String(error)));
page.on('response',response=>{if(response.status()>=500)serverErrors.push(`${response.status()} ${response.url()}`)});
await page.route(`**/api/me/favorites/${parcel}/records/changes/review`, route => {
const body = route.request().postDataJSON();
expect(body).toEqual({through:through===0?7:8,revision});
through = body.through; revision++;
return route.fulfill({json:{reviewed_change_id:through,revision}});
});
await page.route(`**/api/me/favorites/${parcel}/records*`, route => {
requests++;
const query = new URL(route.request().url()).searchParams;
const visible = concurrent?[{...changes[0],id:8,source:'spatialest',field:'identity.PHYSSTRADD',old:'before 8',new:'after 8'},...changes]:changes;
const changeCursor=Number(query.get('changes_before')||0),snapshotCursor=Number(query.get('before')||0);
if(changeCursor)changeCursors.push(changeCursor);if(snapshotCursor)snapshotCursors.push(snapshotCursor);
const changeRows=visible.filter(change=>!changeCursor||change.id<changeCursor);
const snapshotRows=snapshots.filter(snapshot=>!snapshotCursor||snapshot.id<snapshotCursor);
return route.fulfill({json:{settings:{enabled:false,interval_minutes:null,next_due:null,revision,spatialest_paused:false,devnet_paused:false,spatialest_last_success_at:null,devnet_last_success_at:null,reviewed_change_id:through},operation:null,attempts:[],snapshots:snapshotRows.slice(0,5),next_snapshot:snapshotRows.length>5?snapshotRows[4].id:0,changes:changeRows.slice(0,5),next_change:changeRows.length>5?changeRows[4].id:0,latest_change_id:visible[0].id,unreviewed_changes:visible.filter(change=>change.id>through).length}});
});
if(surface==='global'){await page.goto('/tasks');await page.getByRole('link',{name:'Open Research'}).click()}else await page.goto(`/?parcel=${parcel}&tab=research`);
    const panel = page.getByRole('region',{name:'Private property records'});

    const mark = panel.getByRole('button',{name:'Mark changes reviewed'});
    await expect(mark).toBeDisabled();
    await expect(panel.locator('ul.changes li')).toHaveCount(5);
    await page.screenshot({path: info.outputPath(`01-${surface}-unloaded.png`),fullPage:true});
    await panel.getByRole('button',{name:'Older changes'}).click();
    await expect(panel.locator('ul.changes li')).toHaveCount(7);
    await panel.getByRole('button',{name:'Older observations'}).click();
    await expect(panel.locator('details').filter({has:page.locator('summary').filter({hasText:/ · Saved /})})).toHaveCount(7);
    await expect(mark).toBeEnabled();
    await expect(panel.getByText(/paid \$0\.0[1-7]/).first()).toBeVisible();
    await expect(panel.getByText(/Previous: Not supplied/)).toBeVisible();
    await expect(panel.getByText(/Current: Empty in source/)).toBeVisible();
    await panel.locator('ul.changes li').last().scrollIntoViewIfNeeded();
    await panel.screenshot({path: info.outputPath(`02-${surface}-last-change-crop.png`)});
    concurrent = true;
    await page.screenshot({path: info.outputPath(`02-${surface}-loaded.png`),fullPage:true});
    await mark.click();
    await expect(panel.getByText('1 unreviewed change.')).toBeVisible();
    await expect(panel.locator('ul.changes li')).toHaveCount(5);
    await expect(panel.locator('ul.changes li').first()).toContainText('Current: after 8');
    await expect(panel.locator('details').filter({has:page.locator('summary').filter({hasText:/ · Saved /})})).toHaveCount(5);
    await expect(mark).toBeEnabled();
    expect(through).toBe(7);
    await panel.getByRole('button',{name:'Older changes'}).click();
    await expect(panel.locator('ul.changes li')).toHaveCount(8);
    await panel.getByRole('button',{name:'Older observations'}).click();
    await expect(panel.locator('details').filter({has:page.locator('summary').filter({hasText:/ · Saved /})})).toHaveCount(7);
    await panel.screenshot({path:info.outputPath(`03-${surface}-repaged-crop.png`)});
    await mark.click();
    await expect(panel.getByText('No unreviewed changes.')).toBeVisible();
    expect(through).toBe(8);
    expect(requests).toBeGreaterThanOrEqual(6);
    expect(changeCursors).toEqual([3,4]);expect(snapshotCursors).toEqual([3,3]);
    expect(pageErrors).toEqual([]);expect(serverErrors).toEqual([]);
  });
}

test('manual request visibly queues then runs before completion', async ({page}, info) => {
  const origin = `http://127.0.0.1:${process.env.PLAYWRIGHT_PORT ?? '5174'}`;
  await page.route('**/*', route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
    return route.continue();
  });
  await page.route('**/api/me', route => route.fulfill({json:{id:'fixture',name:'Buyer',email:'buyer@example.test'}}));
  await page.route('**/api/me/crm/tasks*', route => route.fulfill({json:{items:[],next:''}}));
  await page.route('**/api/me/records/checks*', route => route.fulfill({json:{items:[{parcel_id:parcel,parcel_number:'00012345',address:'1 Fixture Lane',enabled:true,revision:2,interval_minutes:1440,excluded:false,next_due:stamp,spatialest_paused:false,devnet_paused:false,latest_status:"",latest_at:null,unreviewed_changes:0}],next:''}}));
  await page.route('**/api/coverage*', route => route.fulfill({json:{counties:[]}}));
  await page.route(`**/api/v1/parcels/${parcel}`, route => route.fulfill({json:{parcel:{parcel_number:'00012345',address:'1 Fixture Lane',mapped_acres:'1',updated_at:stamp},location:null,source:'Fixture',owner_labels:null,sales:[]}}));
  await page.route(`**/api/me/favorites/${parcel}`, route => route.fulfill({json:{parcel_id:parcel,revision:1,favorite:true,excluded:false,state_id:'11111111-1111-4111-8111-111111111111'}}));
  await page.route(`**/api/me/favorites/${parcel}/notes*`, route => route.fulfill({json:{items:[],next:''}}));
  let requested = false, reads = 0, phase = 'queued';
  await page.route(`**/api/me/favorites/${parcel}/records*`, route => {
    if (route.request().method()==='POST') {requested=true; return route.fulfill({status:202,json:{id:'fixture-op',status:'queued',trigger:'manual',created_at:stamp}});}
    reads++;
    const status = requested?phase:'none';
    return route.fulfill({json:{settings:{enabled:false,interval_minutes:null,next_due:null,revision:1,reviewed_change_id:0},operation:requested?{id:'fixture-op',status,trigger:'manual',created_at:stamp}:null,attempts:[],snapshots:[],changes:[],unreviewed_changes:0,latest_change_id:0}});
  });
  await page.goto(`/?parcel=${parcel}&tab=research`);
  const panel = page.getByRole('region',{name:'Private property records'});
  await panel.getByRole('button',{name:'Fetch property records'}).click();
  await expect(panel.getByText(/Last request: queued/)).toBeVisible();
  await page.screenshot({path:info.outputPath('01-queued.png'),fullPage:true});
  phase = 'running';
  await expect(panel.getByText(/Last request: running/)).toBeVisible({timeout:8000});
  await page.screenshot({path:info.outputPath('02-running.png'),fullPage:true});
  phase = 'complete';
  await expect(panel.getByText(/Last request: complete/)).toBeVisible({timeout:8000});
  expect(reads).toBeGreaterThanOrEqual(4);
});
