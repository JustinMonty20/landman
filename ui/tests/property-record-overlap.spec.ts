import {expect,test} from './fixtures';

const parcel='33333333-3333-4333-8333-333333333333';
const stamp='2026-11-20T12:00:00Z';

for(const surface of ['global','parcel'] as const)
for(const kind of ['changes','observations'] as const)
for(const start of ['older-first','poll-first'] as const)
for(const finish of ['older-first','poll-first'] as const){
 test(`${surface} Research ${kind}: ${start} starts, ${finish} finishes`,async({page},testInfo)=>{
  const origin=`http://127.0.0.1:${process.env.PLAYWRIGHT_PORT??'5174'}`;
  const errors:string[]=[];
  page.on('pageerror',e=>errors.push(String(e)));
  page.on('response',r=>{if(r.status()>=500)errors.push(`HTTP ${r.status()}`)});
  await page.route('**/*',route=>{const u=new URL(route.request().url());return u.origin!==origin||/^\/(api|auth)(\/|$)/.test(u.pathname)?route.abort():route.continue()});
  await page.route('**/api/me',r=>r.fulfill({json:{id:'fixture',name:'Buyer',email:'buyer@example.test'}}));
  await page.route('**/api/me/crm/tasks*',r=>r.fulfill({json:{items:[],next:''}}));
  await page.route('**/api/me/records/checks*',r=>r.fulfill({json:{items:[{parcel_id:parcel,parcel_number:'00012345',address:'Fixture',enabled:true,revision:2,interval_minutes:1440,excluded:false,next_due:stamp,spatialest_paused:false,devnet_paused:false,latest_status:"",latest_at:null,unreviewed_changes:8}],next:''}}));
  {
   await page.route('**/api/coverage*',r=>r.fulfill({json:{counties:[]}}));
   await page.route(`**/api/me/favorites/${parcel}`,r=>r.fulfill({json:{parcel_id:parcel,revision:1,favorite:true,excluded:false,state_id:'11111111-1111-4111-8111-111111111111'}}));
   await page.route(`**/api/me/favorites/${parcel}/notes*`,r=>r.fulfill({json:{items:[],next:''}}));
   await page.route(`**/api/me/parcels/${parcel}/tasks*`,r=>r.fulfill({json:{items:[],next:''}}));
  }
  let reviewed=0;
  await page.route(`**/api/me/favorites/${parcel}/records/changes/review`,r=>{
   expect(r.request().postDataJSON()).toEqual({through:8,revision:1});reviewed++;
   return r.fulfill({json:{}});
  });
  let reads=0,releasePoll:(()=>void)|undefined,releaseOlder:(()=>void)|undefined;
  const cursorKey=kind==='changes'?'changes_before':'before';
  const olderName=kind==='changes'?'Older changes':'Older observations';
  const changes=(max:number)=>Array.from({length:max},(_,i)=>max-i).map(id=>({id,source:'spatialest',year:null,field:'identity.PHYSSTRADD',old:'before',new:`row-${id}`,changed_at:stamp}));
  const snapshots=(max:number)=>Array.from({length:max},(_,i)=>max-i).map(id=>({id,source:'devnet',year:2025,observed_at:stamp,source_date:'',facts:{pid:`row-${id}`,total_tax:{state:'missing'}}}));
  await page.route(`**/api/me/favorites/${parcel}/records*`,async r=>{
   const query=new URL(r.request().url()).searchParams;
   const before=Number(query.get(cursorKey)||0);
   if(!before)reads++;
   if(!before&&reads===2)await new Promise<void>(ok=>releasePoll=ok);
   if(before===3)await new Promise<void>(ok=>releaseOlder=ok);
   const max=before?7:reads===1?7:8;
   const c=changes(max).filter(x=>!query.has('changes_before')||x.id<Number(query.get('changes_before')));
   const s=snapshots(max).filter(x=>!query.has('before')||x.id<Number(query.get('before')));
   await r.fulfill({json:{settings:{enabled:false,interval_minutes:null,next_due:null,revision:1,reviewed_change_id:0,spatialest_paused:false,devnet_paused:false,spatialest_last_success_at:null,devnet_last_success_at:null},operation:{id:'fixture',status:reads===1?'running':'complete',trigger:'manual',created_at:stamp},attempts:[],changes:c.slice(0,5),next_change:c.length>5?c[4].id:0,snapshots:s.slice(0,5),next_snapshot:s.length>5?s[4].id:0,latest_change_id:max,unreviewed_changes:max}});
  });
  if(surface==='global'){await page.goto('/tasks');await page.getByRole('link',{name:'Open Research'}).click()}else await page.goto(`/?parcel=${parcel}&tab=research`);
  const panel=page.getByRole('region',{name:'Private property records'});

  const older=panel.getByRole('button',{name:olderName});
  const rows=kind==='changes'?panel.locator('ul.changes li'):panel.locator('details').filter({has:page.locator('summary').filter({hasText:/ · Saved /})});
  await expect(rows).toHaveCount(5);
  if(start==='poll-first')await expect.poll(()=>!!releasePoll,{timeout:7000}).toBe(true);
  await older.click();
  await expect.poll(()=>!!releaseOlder).toBe(true);
  if(start==='older-first')await expect.poll(()=>!!releasePoll,{timeout:7000}).toBe(true);
  if(finish==='older-first'){
   releaseOlder!();await expect(rows).toHaveCount(7);
   releasePoll!();await expect(rows).toHaveCount(5);
  }else{
   releasePoll!();await expect(rows.first()).toContainText('row-8');
   releaseOlder!();
  }
  await expect(rows.first()).toContainText('row-8');
  await expect(rows).toHaveCount(5);
  await expect(older).toBeEnabled();
  if(kind==='changes')await expect(panel.getByRole('button',{name:'Mark changes reviewed'})).toBeDisabled();
  await page.locator('.record-panel').screenshot({path:testInfo.outputPath('fresh-page.png')});
  await older.click();
  await expect(rows).toHaveCount(8);
  for(let i=0;i<8;i++)await expect(rows.nth(i)).toContainText(`row-${8-i}`);
  await expect(older).toHaveCount(0);
  if(kind==='changes'){
   await expect(panel.getByRole('button',{name:'Mark changes reviewed'})).toBeEnabled();
   await panel.getByRole('button',{name:'Mark changes reviewed'}).click();
   await expect.poll(()=>reviewed).toBe(1);
  }
  expect(errors).toEqual([]);
 });
}
