import {expect,test} from './fixtures';
const origin=`http://127.0.0.1:${process.env.PLAYWRIGHT_PORT??'5174'}`;
const parcel='33333333-3333-4333-8333-333333333333',state='11111111-1111-4111-8111-111111111111',stamp='2026-11-20T12:00:00Z';
const spatial={identity:{PID:'00012345',PHYSSTRADD:'1 Fixture Lane',ownernames:'Fixture Owner'},classification:{PropClassDesc:'Fixture',LEGDESC_1:'Fixture lot'},values:{market_total:{state:'value',cents:10000000},assessed_total:{state:'value',cents:9000000}},land:[],structures:[],sales:[],assessments:[]};
const settings=()=>({enabled:false,interval_minutes:null as number|null,next_due:null as string|null,revision:1,spatialest_paused:false,devnet_paused:true,spatialest_last_success_at:stamp,devnet_last_success_at:null,reviewed_change_id:0});
async function base(page:import('@playwright/test').Page){
await page.emulateMedia({reducedMotion:'reduce'});
await page.route('**/*',route=>{const u=new URL(route.request().url());return u.origin!==origin||/^\/(api|auth)(\/|$)/.test(u.pathname)?route.abort():route.continue()});
await page.route('**/api/me',r=>r.fulfill({json:{id:'fixture',name:'Buyer',email:'buyer@example.test'}}));
await page.route('**/api/me/crm/tasks*',r=>r.fulfill({json:{items:[],next:''}}));
await page.route('**/api/coverage*',r=>r.fulfill({json:{counties:[]}}));
await page.route(`**/api/v1/parcels/${parcel}`,r=>r.fulfill({json:{parcel:{parcel_number:'00012345',address:'1 Fixture Lane',mapped_acres:'1',updated_at:stamp},location:null,source:'Synthetic fixture',owner_labels:null,sales:[]}}));
await page.route(`**/api/me/favorites/${parcel}`,r=>r.fulfill({json:{parcel_id:parcel,revision:1,favorite:true,excluded:false,state_id:state}}));
await page.route(`**/api/me/favorites/${parcel}/notes*`,r=>r.fulfill({json:{items:[],next:''}}));
await page.route(`**/api/me/parcels/${parcel}/tasks*`,r=>r.fulfill({json:{items:[],next:''}}));
}
test('Research fetches explicitly and owns saved source facts, review and cadence; Tasks lists only enabled schedules',async({page},info)=>{
await base(page);let current=settings(),posts=0,reads=0,reviewed=false,checks=0;
let operation:{id:string;status:string;trigger:string;created_at:string}|null=null;
const snapshots=[{id:2,source:'spatialest',year:null,source_date:'',observed_at:stamp,facts:spatial},{id:1,source:'devnet_history',year:null,source_date:'',observed_at:stamp,facts:[{year:2025,due:{state:'value',cents:100000},paid:{state:'value',cents:0},unpaid:{state:'value',cents:100000},date_paid:''}]}];
await page.route('**/api/me/records/checks*',r=>{checks++;return r.fulfill({json:{items:current.enabled?[{parcel_id:parcel,parcel_number:'00012345',address:'1 Fixture Lane',enabled:true,revision:current.revision,interval_minutes:current.interval_minutes,excluded:true,next_due:current.next_due,spatialest_paused:current.spatialest_paused,devnet_paused:current.devnet_paused,latest_status:operation?.status??'partial',latest_at:stamp,unreviewed_changes:reviewed?0:1}]:[],next:''}})});
await page.route(`**/api/me/favorites/${parcel}/records/settings`,r=>{expect(r.request().method()).toBe('PUT');const body=r.request().postDataJSON();expect(body.revision).toBe(current.revision);current={...current,enabled:body.enabled,interval_minutes:body.enabled?body.interval_minutes:null,next_due:body.enabled?'2026-12-01T12:00:00Z':null,devnet_paused:body.resume_devnet?false:current.devnet_paused,revision:current.revision+1};return r.fulfill({json:current})});
await page.route(`**/api/me/favorites/${parcel}/records/changes/review`,r=>{expect(r.request().postDataJSON()).toEqual({through:1,revision:current.revision});reviewed=true;current.revision++;return r.fulfill({json:{reviewed_change_id:1,revision:current.revision}})});
await page.route(`**/api/me/favorites/${parcel}/records*`,r=>{if(r.request().method()==='POST'){expect(r.request().postDataJSON()).toEqual({});posts++;operation={id:'fixture-operation',status:'partial',trigger:'manual',created_at:stamp};return r.fulfill({status:202,json:operation})}expect(r.request().method()).toBe('GET');reads++;return r.fulfill({json:{settings:current,operation,attempts:[{source:'devnet',year:2025,status:'failed',stage:'year',error:'failed at year',attempted_at:stamp}],snapshots,next_snapshot:0,changes:[{id:1,source:'spatialest',year:null,field:'identity.PHYSSTRADD',old:'0 Fixture Lane',new:'1 Fixture Lane',changed_at:stamp}],next_change:0,latest_change_id:1,unreviewed_changes:reviewed?0:1}})});
await page.goto('/tasks');const tasks=page.getByRole('region',{name:'Property record checks'});await expect(tasks.getByText('No scheduled checks.',{exact:false})).toBeVisible();expect(checks).toBe(1);expect(reads).toBe(0);expect(posts).toBe(0);
await page.goto(`/?parcel=${parcel}&tab=research`);await expect(page.getByRole('tab',{name:'Research'})).toHaveAttribute('aria-selected','true');const panel=page.getByRole('region',{name:'Private property records'});await expect(panel.getByRole('button',{name:'Fetch property records'})).toBeVisible();await expect(page.getByRole('link',{name:'County property record'})).toHaveAttribute('href',/spatialest/);await expect(panel.getByText('failed at year')).not.toBeVisible();await panel.getByText('Check history',{exact:true}).click();await expect(panel.getByText('failed at year')).toBeVisible();await panel.getByText(/Spatialest · Saved/).click();await expect(panel.getByText('Fixture Owner')).toBeVisible();await panel.getByText(/DevNet payment history · Saved/).click();await expect(panel.getByText('Due $1,000.00')).toBeVisible();await expect(panel.getByText('Previous: 0 Fixture Lane')).toBeVisible();expect(posts).toBe(0);
await panel.getByRole('button',{name:'Fetch property records'}).scrollIntoViewIfNeeded();await expect(panel.getByRole('button',{name:'Fetch property records'})).toBeInViewport();await page.screenshot({path:info.outputPath('01-research-links-fetch.png')});await panel.getByText('Fixture Owner').scrollIntoViewIfNeeded();await expect(panel.getByText('Fixture Owner')).toBeInViewport();await page.screenshot({path:info.outputPath('01-research-saved-facts.png')});
await panel.getByRole('button',{name:'Fetch property records'}).click();await expect(panel.getByText(/Last request: partial/)).toBeVisible();expect(posts).toBe(1);
await page.goto('/tasks');await expect(tasks.getByText('No scheduled checks.',{exact:false})).toBeVisible();
await page.goto(`/?parcel=${parcel}&tab=research`);await panel.getByRole('spinbutton',{name:'Days between checks'}).fill('7');await panel.getByRole('button',{name:'Enable or update'}).click();await expect(panel.getByText(/Next check:/)).toBeVisible();await page.goto('/tasks');await expect(tasks.getByRole('link',{name:'Open Research'})).toHaveAttribute('href',`/?parcel=${parcel}&tab=research`);await expect(tasks.getByText('Checks paused until you restore this lead',{exact:false})).toBeVisible();await expect(tasks.getByText('Source paused',{exact:false})).toBeVisible();await expect(tasks.getByText('Every 7 days',{exact:false})).toBeVisible();await expect(tasks.getByText('Fixture Owner')).toHaveCount(0);await tasks.screenshot({path:info.outputPath('02-scheduled-tasks.png')});
await tasks.getByRole('link',{name:'Open Research'}).focus();await page.keyboard.press('Enter');await expect(page.getByRole('tab',{name:'Research'})).toHaveAttribute('aria-selected','true');await page.goto('/tasks');
await tasks.getByRole('button',{name:'Turn off schedule'}).click();await expect(tasks.getByText('No scheduled checks.',{exact:false})).toBeVisible();await page.reload();await expect(tasks.getByText('No scheduled checks.',{exact:false})).toBeVisible();await page.goto(`/?parcel=${parcel}&tab=research`);await expect(panel.getByText('Fixture Owner')).toBeHidden();await panel.getByText(/Spatialest · Saved/).click();await expect(panel.getByText('Fixture Owner')).toBeVisible();await panel.getByRole('button',{name:'Mark changes reviewed'}).click();await expect(panel.getByText('No unreviewed changes.')).toBeVisible();expect(posts).toBe(1);
});
test('parcel Tasks shows enabled summary only and personal Clear all cannot remove property schedule',async({page},info)=>{
await base(page);let clears=0;const s={...settings(),enabled:true,interval_minutes:1440,next_due:'2026-12-01T12:00:00Z'};
await page.route(`**/api/me/favorites/${parcel}/records/settings`,r=>{s.enabled=false;return r.fulfill({json:{...s,revision:2}})});
await page.route(`**/api/me/favorites/${parcel}/records*`,r=>r.fulfill({json:{settings:s,operation:null,attempts:[],snapshots:[{id:1,source:'spatialest',observed_at:stamp,facts:spatial}],changes:[],unreviewed_changes:0,latest_change_id:0}}));
await page.route(`**/api/me/parcels/${parcel}/tasks/clear`,r=>{if(r.request().method()==='POST'){clears++;return r.fulfill({json:{canceled:1}})}return r.fulfill({json:{count:1,snapshot:'0123456789abcdef0123456789abcdef'}})});
await page.route(`**/api/me/parcels/${parcel}/tasks*`,r=>r.fulfill({json:{items:clears?[]:[{id:'44444444-4444-4444-8444-444444444444',parcel_id:parcel,parcel_number:'00012345',message:'Fixture follow-up',due_at:'2030-12-08T14:00:00Z',timezone:'UTC',status:'open',reminder_state:'queued',revision:1,schedule_version:1}],next:''}}));
await page.goto(`/?parcel=${parcel}&tab=tasks`);await expect(page.getByRole('tab',{name:'Tasks'})).toHaveAttribute('aria-selected','true');const row=page.getByRole('region',{name:'Parcel property record schedule'});await expect(row).toBeVisible();await expect(page.getByRole('button',{name:'Fetch property records'})).toHaveCount(0);await expect(row.getByText('Fixture Owner')).toHaveCount(0);await expect(page.getByRole('button',{name:'Cancel open tasks…'})).toBeVisible();await row.screenshot({path:info.outputPath('03-parcel-tasks-crop.png')});await page.getByRole('button',{name:'Cancel open tasks…'}).click();await page.getByRole('button',{name:'Confirm cancellation'}).click();await expect(row).toBeVisible();expect(clears).toBe(1);await row.getByRole('button',{name:'Turn off schedule'}).click();await expect(row).toHaveCount(0);await page.getByRole('tab',{name:'Research'}).click();await expect(page.getByRole('button',{name:'Fetch property records'})).toBeVisible();
});
test('Research shows missing source parcel number without collecting or offering a broken source link',async({page})=>{
await base(page);let posts=0;
await page.route(`**/api/v1/parcels/${parcel}`,r=>r.fulfill({json:{parcel:{parcel_number:null,address:'1 Fixture Lane',mapped_acres:'1',updated_at:stamp},location:null,source:'Fixture',owner_labels:null,sales:[]}}));
await page.route(`**/api/me/favorites/${parcel}/records*`,r=>{if(r.request().method()==='POST')posts++;return r.fulfill({json:{settings:settings(),operation:null,attempts:[],snapshots:[],changes:[],unreviewed_changes:0,latest_change_id:0}})});
await page.goto(`/?parcel=${parcel}&tab=research`);const panel=page.getByRole('region',{name:'Private property records'});
await expect(page.getByText('A parcel number is required to open county links.')).toBeVisible();await expect(page.getByRole('link',{name:'County property record'})).toHaveCount(0);await expect(panel.getByRole('button',{name:'Fetch property records'})).toBeDisabled();await expect(panel.getByRole('button',{name:'Enable or update'})).toBeDisabled();expect(posts).toBe(0);
});
test('Research does not flash missing parcel number message while parcel details are loading',async({page})=>{
await base(page);
let releaseParcel!:()=>void;
const parcelReleased=new Promise<void>(resolve=>{releaseParcel=resolve;});
await page.route(`**/api/v1/parcels/${parcel}`,async r=>{
await parcelReleased;
await r.fulfill({json:{parcel:{parcel_number:null,address:'1 Fixture Lane',mapped_acres:'1',updated_at:stamp},location:null,source:'Fixture',owner_labels:null,sales:[]}});
});
await page.route(`**/api/me/favorites/${parcel}/records*`,r=>r.fulfill({json:{settings:settings(),operation:null,attempts:[],snapshots:[],changes:[],unreviewed_changes:0,latest_change_id:0}}));
await page.goto(`/?parcel=${parcel}&tab=research`);
const panel=page.getByRole('region',{name:'Private property records'});
await expect(page.getByText('Loading parcel details…')).toBeVisible();
await expect(panel.getByRole('button',{name:'Fetch property records'})).toBeDisabled();
await expect(panel.getByRole('button',{name:'Enable or update'})).toBeDisabled();
await expect(panel.getByText('A parcel number is required to fetch or schedule property records.')).toBeHidden();
releaseParcel();
await expect(panel.getByText('A parcel number is required to fetch or schedule property records.')).toBeVisible();
});
test('Research exits loading and shows unavailable state when parcel details fail',async({page},info)=>{
await base(page);
let posts=0;
let releaseParcel!:()=>void;
const parcelReleased=new Promise<void>(resolve=>{releaseParcel=resolve;});
await page.route(`**/api/v1/parcels/${parcel}`,async r=>{
await parcelReleased;
await r.fulfill({status:503,json:{error:'parcel details unavailable'}});
});
await page.route(`**/api/me/favorites/${parcel}/records*`,r=>{
if(r.request().method()==='POST')posts++;
return r.fulfill({json:{settings:settings(),operation:null,attempts:[],snapshots:[{id:1,source:'spatialest',year:null,source_date:'',observed_at:stamp,facts:spatial}],changes:[],unreviewed_changes:0,latest_change_id:0}});
});
await page.goto(`/?parcel=${parcel}&tab=research`);
const researchTab=page.getByRole('tabpanel',{name:'Research'});
const panel=page.getByRole('region',{name:'Private property records'});
await expect(researchTab.getByText('Loading parcel details…')).toBeVisible();
await expect(panel.getByRole('button',{name:'Fetch property records'})).toBeDisabled();
await expect(panel.getByRole('button',{name:'Enable or update'})).toBeDisabled();
releaseParcel();
await expect(researchTab.getByText('Loading parcel details…')).toBeHidden();
await expect(researchTab.getByRole('status').filter({hasText:'Parcel details unavailable.'})).toBeVisible();
await expect(researchTab.getByText('A parcel number is required to open county links.')).toBeHidden();
await expect(researchTab.getByRole('link',{name:'County property record'})).toHaveCount(0);
await expect(researchTab.getByRole('link',{name:'County tax record (2026)'})).toHaveCount(0);
await expect(panel.getByRole('status').filter({hasText:'Parcel details are unavailable. Property records cannot be fetched or scheduled until parcel details load.'})).toBeVisible();
await expect(panel.getByText('A parcel number is required to fetch or schedule property records.')).toBeHidden();
await expect(panel.getByRole('button',{name:'Fetch property records'})).toBeDisabled();
await expect(panel.getByRole('button',{name:'Enable or update'})).toBeDisabled();
await researchTab.screenshot({path:info.outputPath('08-research-parcel-details-unavailable.png')});
await panel.getByText(/Spatialest · Saved/).click();
await expect(panel.getByText('Fixture Owner')).toBeVisible();
expect(posts).toBe(0);
});
test('global Tasks pages enabled rows, has no fetch button and handles conflict without deleting schedule',async({page},info)=>{
await base(page);let pages=0,attempts=0;await page.route('**/api/me/records/checks*',r=>{pages++;const second=new URL(r.request().url()).searchParams.has('after');return r.fulfill({json:{items:[{parcel_id:second?'55555555-5555-4555-8555-555555555555':parcel,parcel_number:second?'00099999':'00012345',address:'1 Fixture Lane',enabled:true,revision:2,interval_minutes:1440,excluded:false,next_due:stamp,spatialest_paused:false,devnet_paused:false,latest_status:'partial',latest_at:stamp}],next:second?'':parcel}})});
await page.route(`**/api/me/favorites/${parcel}/records/settings`,r=>{attempts++;return r.fulfill({status:409,json:{error:'conflict'}})});
await page.goto('/tasks');const tasks=page.getByRole('region',{name:'Property record checks'});await expect(tasks.getByRole('button',{name:'Fetch property records'})).toHaveCount(0);await tasks.getByRole('button',{name:'More property record checks'}).click();await expect(tasks.getByText('Parcel 00099999')).toBeVisible();expect(pages).toBe(2);await tasks.screenshot({path:info.outputPath('04-scheduled-pages.png')});await tasks.getByRole('button',{name:'Turn off schedule'}).first().click();await expect(tasks.getByText('Schedule changed in another tab.',{exact:false})).toBeVisible();await expect(tasks.getByText('Parcel 00012345')).toBeVisible();expect(attempts).toBe(1);
});

test('parcel tab switches re-read only saved schedule state and keep observations',async({page},info)=>{
await base(page);let current={...settings()},posts=0,reads=0,puts=0;
await page.route(`**/api/me/favorites/${parcel}/records/settings`,r=>{const body=r.request().postDataJSON();expect(r.request().method()).toBe('PUT');expect(body.revision).toBe(current.revision);puts++;current={...current,enabled:body.enabled,interval_minutes:body.enabled?body.interval_minutes:null,next_due:body.enabled?stamp:null,revision:current.revision+1};return r.fulfill({json:current})});
await page.route(`**/api/me/favorites/${parcel}/records*`,r=>{if(r.request().method()!=='GET'){posts++;return r.abort()}reads++;return r.fulfill({json:{settings:current,operation:null,attempts:[],snapshots:[{id:1,source:'spatialest',year:null,source_date:'',observed_at:stamp,facts:spatial}],changes:[],next_change:0,next_snapshot:0,unreviewed_changes:0,latest_change_id:0}})});
await page.goto(`/?parcel=${parcel}&tab=research`);
const tabs=page.getByRole('tablist',{name:'Parcel evidence views'}),panel=page.getByRole('region',{name:'Private property records'}),row=page.getByRole('region',{name:'Parcel property record schedule'});
await expect(panel.getByRole('button',{name:'Enable or update'})).toBeVisible();await panel.getByText(/Spatialest · Saved/).click();await expect(panel.getByText('Fixture Owner')).toBeVisible();
await panel.getByRole('button',{name:'Enable or update'}).click();await expect(panel.getByText(/^Next check:/)).toBeVisible();
await tabs.getByRole('tab',{name:'Tasks'}).click();await expect(row).toBeVisible();await expect(row.getByText('Every day',{exact:false})).toBeVisible();await expect(row.getByText('Address unavailable')).toHaveCount(0);await row.screenshot({path:info.outputPath('05-enabled-after-research.png')});
await row.getByRole('button',{name:'Turn off schedule'}).click();await expect(row).toHaveCount(0);
await tabs.getByRole('tab',{name:'Research'}).click();await expect(panel.getByText(/^Automatic checks are off/)).toBeVisible();await expect(panel.getByText(/^Next check:/)).toHaveCount(0);await panel.getByText(/Spatialest · Saved/).click();await expect(panel.getByText('Fixture Owner')).toBeVisible();await panel.screenshot({path:info.outputPath('06-off-with-saved-facts.png')});await panel.getByText('Fixture Owner').scrollIntoViewIfNeeded();await panel.locator('details').filter({has:page.locator('summary').filter({hasText:/Spatialest · Saved/})}).first().screenshot({path:info.outputPath('07-saved-owner-after-off.png')});
await panel.getByRole('button',{name:'Enable or update'}).click();await expect(panel.getByText(/^Next check:/)).toBeVisible();await tabs.getByRole('tab',{name:'Tasks'}).click();await expect(row).toBeVisible();expect(puts).toBe(3);expect(posts).toBe(0);expect(reads).toBeGreaterThanOrEqual(4);
});

test('parcel Research row link activates same-route tab by keyboard, click and history; resume uses current revision',async({page})=>{
await base(page);let current={...settings(),enabled:true,interval_minutes:1440,next_due:stamp,revision:4},posts=0,puts=0;
await page.route(`**/api/me/favorites/${parcel}/records/settings`,r=>{expect(r.request().method()).toBe('PUT');expect(r.request().postDataJSON()).toEqual({enabled:true,interval_minutes:1440,revision:4,resume_spatialest:false,resume_devnet:true});puts++;current={...current,revision:5,devnet_paused:false};return r.fulfill({json:current})});
await page.route(`**/api/me/favorites/${parcel}/records*`,r=>{if(r.request().method()!=='GET'){posts++;return r.abort()}return r.fulfill({json:{settings:current,operation:null,attempts:[],snapshots:[{id:1,source:'spatialest',year:null,source_date:'',observed_at:stamp,facts:spatial}],changes:[],next_change:0,next_snapshot:0,unreviewed_changes:0,latest_change_id:0}})});
await page.goto(`/?parcel=${parcel}&tab=tasks`);
const tabs=page.getByRole('tablist',{name:'Parcel evidence views'}),row=page.getByRole('region',{name:'Parcel property record schedule'}),link=row.getByRole('link',{name:'Open Research'});
await expect(row).toBeVisible();await link.focus();await page.keyboard.press('Enter');await expect(tabs.getByRole('tab',{name:'Research'})).toHaveAttribute('aria-selected','true');await expect(page.getByRole('region',{name:'Private property records'}).getByRole('button',{name:'Resume paused sources'})).toBeVisible();
await page.goBack();await expect(tabs.getByRole('tab',{name:'Tasks'})).toHaveAttribute('aria-selected','true');await expect(row).toBeVisible();await link.click();await expect(tabs.getByRole('tab',{name:'Research'})).toHaveAttribute('aria-selected','true');
await page.getByRole('region',{name:'Private property records'}).getByRole('button',{name:'Resume paused sources'}).click();await expect(page.getByRole('region',{name:'Private property records'}).getByRole('button',{name:'Resume paused sources'})).toHaveCount(0);
await tabs.getByRole('tab',{name:'Tasks'}).click();await expect(row.getByText('Source paused',{exact:false})).toHaveCount(0);expect(puts).toBe(1);expect(posts).toBe(0);
});

test('parcel Tasks does not flash Parcel number unavailable while parcel details are loading',async({page},info)=>{
await base(page);
let releaseParcel!:()=>void;
const parcelReleased=new Promise<void>(resolve=>{releaseParcel=resolve;});
await page.route(`**/api/v1/parcels/${parcel}`,async r=>{
await parcelReleased;
await r.fulfill({json:{parcel:{parcel_number:'00012345',address:'1 Fixture Lane',mapped_acres:'1',updated_at:stamp},location:null,source:'Fixture',owner_labels:null,sales:[]}});
});
await page.route(`**/api/me/favorites/${parcel}/records*`,r=>r.fulfill({json:{settings:{...settings(),enabled:true,interval_minutes:1440,next_due:'2026-12-01T12:00:00Z'},operation:null,attempts:[],snapshots:[],changes:[],unreviewed_changes:0,latest_change_id:0}}));
await page.goto(`/?parcel=${parcel}&tab=tasks`);
await expect(page.getByRole('tab',{name:'Tasks'})).toHaveAttribute('aria-selected','true');
const row=page.getByRole('region',{name:'Parcel property record schedule'});
await expect(row).toBeVisible();
await expect(row.getByRole('status').filter({hasText:'Loading parcel details…'})).toBeVisible();
await expect(row.getByText('Parcel number unavailable')).toBeHidden();
await row.screenshot({path:info.outputPath('09-parcel-tasks-loading.png')});
releaseParcel();
await expect(row.getByText('Loading parcel details…')).toBeHidden();
await expect(row.getByText('Parcel 00012345')).toBeVisible();
await expect(row.getByText('Parcel number unavailable')).toBeHidden();
await row.screenshot({path:info.outputPath('10-parcel-tasks-loaded.png')});
});

test('parcel Tasks shows unavailable state instead of Parcel number unavailable when parcel details fail',async({page},info)=>{
await base(page);
let releaseParcel!:()=>void;
const parcelReleased=new Promise<void>(resolve=>{releaseParcel=resolve;});
await page.route(`**/api/v1/parcels/${parcel}`,async r=>{
await parcelReleased;
await r.fulfill({status:503,json:{error:'parcel details unavailable'}});
});
await page.route(`**/api/me/favorites/${parcel}/records*`,r=>r.fulfill({json:{settings:{...settings(),enabled:true,interval_minutes:1440,next_due:'2026-12-01T12:00:00Z'},operation:null,attempts:[],snapshots:[],changes:[],unreviewed_changes:0,latest_change_id:0}}));
await page.goto(`/?parcel=${parcel}&tab=tasks`);
await expect(page.getByRole('tab',{name:'Tasks'})).toHaveAttribute('aria-selected','true');
const row=page.getByRole('region',{name:'Parcel property record schedule'});
await expect(row).toBeVisible();
await expect(row.getByRole('status').filter({hasText:'Loading parcel details…'})).toBeVisible();
releaseParcel();
await expect(row.getByText('Loading parcel details…')).toBeHidden();
await expect(row.getByRole('status').filter({hasText:'Parcel details unavailable'})).toBeVisible();
await expect(row.getByText('Parcel number unavailable')).toBeHidden();
await expect(row.getByRole('link',{name:'Open Research'})).toHaveAttribute('href',`/?parcel=${parcel}&tab=research`);
await expect(row.getByRole('button',{name:'Turn off schedule'})).toBeVisible();
await row.screenshot({path:info.outputPath('11-parcel-tasks-unavailable.png')});
});
