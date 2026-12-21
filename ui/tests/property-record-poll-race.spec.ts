import {expect,test} from './fixtures';
const parcel='33333333-3333-4333-8333-333333333333';
const stamp='2026-11-20T12:00:00Z';
for(const surface of ['global','parcel'] as const){
test(`${surface} Research ignores older pages from a prior first-page poll`,async({page})=>{
 const origin=`http://127.0.0.1:${process.env.PLAYWRIGHT_PORT??'5174'}`;
 await page.route('**/*',route=>{const url=new URL(route.request().url());if(url.origin!==origin||/^\/(api|auth)(\/|$)/.test(url.pathname))return route.abort();return route.continue()});
 await page.route('**/api/me',route=>route.fulfill({json:{id:'fixture',name:'Buyer',email:'buyer@example.test'}}));
 await page.route('**/api/me/crm/tasks*',route=>route.fulfill({json:{items:[],next:''}}));
 await page.route('**/api/me/records/checks*',route=>route.fulfill({json:{items:[{parcel_id:parcel,parcel_number:'00012345',address:'Fixture',enabled:true,revision:2,interval_minutes:1440,excluded:false,next_due:stamp,spatialest_paused:false,devnet_paused:false,latest_status:"",latest_at:null,unreviewed_changes:7}],next:''}}));
 {
  await page.route('**/api/coverage*',route=>route.fulfill({json:{counties:[]}}));
  await page.route(`**/api/me/favorites/${parcel}`,route=>route.fulfill({json:{parcel_id:parcel,revision:1,favorite:true,excluded:false,state_id:'11111111-1111-4111-8111-111111111111'}}));
  await page.route(`**/api/me/favorites/${parcel}/notes*`,route=>route.fulfill({json:{items:[],next:''}}));
  await page.route(`**/api/me/parcels/${parcel}/tasks*`,route=>route.fulfill({json:{items:[],next:''}}));
 }
 const changes=Array.from({length:7},(_,i)=>({id:7-i,source:'spatialest',year:null,field:'identity.PHYSSTRADD',old:'before',new:'after',changed_at:stamp}));
 const snapshots=Array.from({length:7},(_,i)=>({id:7-i,source:'devnet',year:2025,observed_at:stamp,source_date:'',facts:{pid:'00012345',total_tax:{state:'missing'}}}));
 let firstReads=0, delayedChange=true, delayedSnapshot=true;
 let releaseChange:(()=>void)|undefined,releaseSnapshot:(()=>void)|undefined;
 const errors:string[]=[];page.on('pageerror',e=>errors.push(String(e)));page.on('response',r=>{if(r.status()>=500)errors.push(`HTTP ${r.status()}`)});
 await page.route(`**/api/me/favorites/${parcel}/records*`,async route=>{
  const query=new URL(route.request().url()).searchParams;
  const changeCursor=Number(query.get('changes_before')||0),snapshotCursor=Number(query.get('before')||0);
  if(!changeCursor&&!snapshotCursor)firstReads++;
  if(changeCursor&&delayedChange){delayedChange=false;await new Promise<void>(resolve=>{releaseChange=resolve})}
  if(snapshotCursor&&delayedSnapshot){delayedSnapshot=false;await new Promise<void>(resolve=>{releaseSnapshot=resolve})}
  const c=changes.filter(x=>!changeCursor||x.id<changeCursor),s=snapshots.filter(x=>!snapshotCursor||x.id<snapshotCursor);
  await route.fulfill({json:{settings:{enabled:false,interval_minutes:null,next_due:null,revision:1,reviewed_change_id:0},operation:{id:'fixture',status:'running',trigger:'manual',created_at:stamp},attempts:[],changes:c.slice(0,5),next_change:c.length>5?c[4].id:0,snapshots:s.slice(0,5),next_snapshot:s.length>5?s[4].id:0,latest_change_id:7,unreviewed_changes:7}});
 });
 if(surface==='global'){await page.goto('/tasks');await page.getByRole('link',{name:'Open Research'}).click()}else await page.goto(`/?parcel=${parcel}&tab=research`);
 const panel=page.getByRole('region',{name:'Private property records'});

 await expect(panel.locator('ul.changes li')).toHaveCount(5);
 await panel.getByRole('button',{name:'Older changes'}).click();
 await expect.poll(()=>!!releaseChange).toBe(true);
 await expect.poll(()=>firstReads,{timeout:7000}).toBeGreaterThan(1);
 releaseChange!();
 await expect(panel.getByRole('button',{name:'Older changes'})).toBeEnabled();
 await expect(panel.locator('ul.changes li')).toHaveCount(5);
 await panel.getByRole('button',{name:'Older changes'}).click();
 await expect(panel.locator('ul.changes li')).toHaveCount(7);
 const before=firstReads;
 await panel.getByRole('button',{name:'Older observations'}).click();
 await expect.poll(()=>!!releaseSnapshot).toBe(true);
 await expect.poll(()=>firstReads,{timeout:7000}).toBeGreaterThan(before);
 releaseSnapshot!();
 await expect(panel.getByRole('button',{name:'Older observations'})).toBeEnabled();
 await expect(panel.locator('details').filter({has:page.locator('summary').filter({hasText:/ · Saved /})})).toHaveCount(5);
 await panel.getByRole('button',{name:'Older observations'}).click();
 await expect(panel.locator('details').filter({has:page.locator('summary').filter({hasText:/ · Saved /})})).toHaveCount(7);
 expect(errors).toEqual([]);
});
}
