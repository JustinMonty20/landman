<script module lang="ts">
 export type SourceState = 'loading' | 'available' | 'missing' | 'unavailable';
</script>
<script lang="ts">
 import { onDestroy } from 'svelte';
 let {parcel, active, sourceState, excluded, onchange}: {parcel:string;active:boolean;sourceState:SourceState;excluded:boolean;onchange?:()=>void} = $props();
 type Money = {state:string;cents?:number;raw?:string};
 type Attempt={source:string;year:number|null;status:string;stage:string;error:string;attempted_at:string};
 type Change={id:number;source:string;year:number|null;field:string;old:unknown;new:unknown;changed_at:string};
 type Snapshot={id:number;source:string;year:number|null;observed_at:string;source_date:string;facts:any};
 type Records={settings:{enabled:boolean;interval_minutes:number|null;next_due:string|null;revision:number;spatialest_paused:boolean;devnet_paused:boolean;spatialest_last_success_at:string|null;devnet_last_success_at:string|null;reviewed_change_id:number};operation:{id:string;status:string;trigger:string;created_at:string}|null;attempts:Attempt[];snapshots:Snapshot[];next_snapshot?:number;changes:Change[];next_change?:number;latest_change_id:number;unreviewed_changes:number};
 let records=$state<Records|null>(null),status=$state(''),busy=$state(false),minutes=$state(1440),more=$state<Snapshot[]>([]),olderChanges=$state<Change[]>([]);
 let token=0,loadVersion=0,pageVersion=0,timer:ReturnType<typeof setTimeout>|undefined;
 function distinctByID<T extends {id:number}>(items:T[]):T[]{return [...new Map(items.map(item=>[item.id,item])).values()]}
 function currency(v:Money|undefined){if(!v||v.state==='missing')return 'Not supplied';if(v.state==='empty')return 'Empty in source';if(v.state==='invalid')return 'Invalid in source';return new Intl.NumberFormat('en-US',{style:'currency',currency:'USD'}).format((v.cents??0)/100)}
 function date(v:string|undefined|null){return v?new Date(v).toLocaleString():'Not available'}
 function changeValue(v:unknown,field:string){
  if(v===null||v===undefined)return 'Not supplied';
  if(field.endsWith('.state')&&typeof v==='string'){if(v==='missing')return 'Not supplied';if(v==='empty')return 'Empty in source';if(v==='invalid')return 'Invalid in source'}
  if(typeof v==='number'&&field.endsWith('.cents'))return currency({state:'value',cents:v});
  if(Array.isArray(v))return v.length===0?'No source rows':v.map(row=>{
   if(field==='sales')return `${row.row?.date_of_sale??'?'} · document ${row.row?.document_number??'?'} · ${currency(row.price)} · ${row.subdata?.grantor??''} to ${row.subdata?.grantee??''}`;
   if(field==='land')return `${row.property_use??'?'} · ${row.acres??'?'} acres · ${row.land_desc??''}`;
   if(field==='payment_history')return `${row.year??'?'} · due ${currency(row.due)} · paid ${currency(row.paid)} · unpaid ${currency(row.unpaid)} · date paid ${row.date_paid||'Not supplied'}`;
   if(field==='structures')return `${row.PROPERTY_USE??row.class??'?'} · ${row.AREA_GROSS??row.finished_area??'?'} area · built ${row.YEARBLT??row.year_built??'?'} · ${(row.attributes??[]).map((x:{label:string;value:string})=>`${x.label}: ${x.value}`).join(', ')}`;
   if(field==='assessments')return `${row.parcel_year??row.year??'?'} · ${row.assess_date??''} · ${row.change_reason??''} · ${currency(row.total)}`;
   return 'Source row (compare saved observations)';
  }).join('; ');
  return String(v)
 }
 function fieldName(field:string){const names:Record<string,string>={'identity.PHYSSTRADD':'Site address','identity.ownernames':'Owners','identity.PID':'Parcel number','classification.PropClassDesc':'Property class','classification.LEGDESC_1':'Legal description','values.market_total.cents':'Market value','values.assessed_total.cents':'Assessed value','payment_history':'Payment history','total_tax.state':'Total tax'};return names[field]??field.replace(/^identity\.|^classification\.|^values\./,'').replaceAll('_',' ').replaceAll('.',' · ')}
 function sourceLabel(source:string){return source==='spatialest'?'Spatialest':source==='devnet_history'?'DevNet payment history':'DevNet'}
 async function load(id:string,t:number){
  const version=++loadVersion;
  try{const res=await fetch(`/api/me/favorites/${id}/records`);if(id!==parcel||t!==token||version!==loadVersion)return;
   if(!res.ok){status=res.status===503?'Property record collection is not configured. Saved information is unavailable.':'Saved property records are unavailable.';return}
   const fetched:Records=await res.json();if(t!==token||id!==parcel||version!==loadVersion)return;pageVersion++;olderChanges=[];more=[];records=fetched;minutes=records?.settings.interval_minutes??1440;status='';
   if(records?.operation && ['queued','running'].includes(records.operation.status)){timer=setTimeout(()=>{if(t===token)void load(id,t)},2500)}
  }catch{if(t===token&&id===parcel&&version===loadVersion)status='Could not read saved property records.'}
 }
 $effect(()=>{const id=parcel,enabled=active;clearTimeout(timer);const current=++token;loadVersion++;pageVersion++;records=null;more=[];olderChanges=[];busy=false;status='';if(enabled)void load(id,current);return()=>{clearTimeout(timer);token++;loadVersion++;pageVersion++}});
 onDestroy(()=>{clearTimeout(timer);token++;loadVersion++;pageVersion++});
 async function send(path:string,body:object){if(busy)return;const id=parcel,t=token;busy=true;status='';try{
  const res=await fetch(`/api/me/favorites/${id}/records${path}`,{method:path==='/settings'?'PUT':'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
  if(t!==token||id!==parcel)return;
  if(!res.ok){status=res.status===409?'Settings changed in another tab. Reload and try again.':res.status===404?'This is no longer an active Union County favorite.':'Could not save the request.';return}
  if(!path){status='Property record collection queued. You can close this page.'}
  await load(id,t);onchange?.();
 }catch{if(t===token)status='Could not send the request.'}finally{if(t===token)busy=false}}
 const displayedChanges=$derived(distinctByID([...(records?.changes??[]),...olderChanges]));
 const allChangesDisplayed=$derived(!!records && displayedChanges.filter(change=>change.id>records!.settings.reviewed_change_id && change.id<=records!.latest_change_id).length>=records.unreviewed_changes);
async function reviewChanges(){if(!records||busy||!allChangesDisplayed||!records.latest_change_id)return;const last=records.latest_change_id;await send('/changes/review',{through:last,revision:records.settings.revision})}
 async function loadOlderChanges(){if(!records?.next_change||busy)return;const t=token,id=parcel,version=pageVersion;busy=true;try{const res=await fetch(`/api/me/favorites/${id}/records?changes_before=${records.next_change}`);if(!res.ok)throw Error();const next:Records=await res.json();if(t===token&&id===parcel&&version===pageVersion){olderChanges=distinctByID([...olderChanges,...next.changes]);records.next_change=next.next_change}}catch{if(t===token&&version===pageVersion)status='Could not load older changes.'}finally{if(t===token)busy=false}}
 async function loadMore(){if(!records?.next_snapshot||busy)return;const t=token,id=parcel,version=pageVersion;busy=true;try{const res=await fetch(`/api/me/favorites/${id}/records?before=${records.next_snapshot}`);if(!res.ok)throw Error();const next:Records=await res.json();if(t===token&&id===parcel&&version===pageVersion){more=distinctByID([...more,...next.snapshots]);records.next_snapshot=next.next_snapshot}}catch{if(t===token&&version===pageVersion)status='Could not load older observations.'}finally{if(t===token)busy=false}}
 const latest=$derived(distinctByID([...((records?.snapshots??[])),...more]));
</script>
{#if active}<section aria-label="Private property records" class="record-panel">
 <h3>Saved property records</h3>
 <p>Saved records are not a payoff quote.</p>
 {#if sourceState === 'missing'}<p role="status">A parcel number is required to fetch or schedule property records.</p>
 {:else if sourceState === 'unavailable'}<p role="status">Parcel details are unavailable. Property records cannot be fetched or scheduled until parcel details load.</p>{/if}
 {#if status}<p role="status">{status}</p>{/if}
<button class="btn preset-filled-primary-500" onclick={()=>send('',{})} disabled={sourceState!=='available'||!records||busy||records.operation?.status==='queued'||records.operation?.status==='running'}>Fetch property records</button>
 {#if records}
  <p role="status">{#if records.operation}Last request: {records.operation.status} · {date(records.operation.created_at)}{:else}No request yet.{/if}</p>
  <fieldset><legend>Scheduled checks</legend>
   <label for="record-interval">Days between checks</label>
   <input id="record-interval" type="number" min="1" max="90" step="1" value={minutes/1440} oninput={e=>minutes=Number(e.currentTarget.value)*1440} />
   <button class="btn preset-outlined-surface-300-700" disabled={sourceState!=='available'||busy||minutes<1440||minutes>129600||!Number.isInteger(minutes)} onclick={()=>send('/settings',{enabled:true,interval_minutes:minutes,revision:records?.settings.revision})}>Enable or update</button>
   <button class="btn preset-outlined-surface-300-700" disabled={busy||!records.settings.enabled} onclick={()=>send('/settings',{enabled:false,revision:records?.settings.revision})}>Turn off</button>
   <p>{records.settings.enabled?`Next check: ${date(records.settings.next_due)}`:'Automatic checks are off.'}</p>
   {#if excluded && records.settings.enabled}<p>Checks paused until you restore this lead.</p>{/if}
   {#if records.settings.spatialest_paused||records.settings.devnet_paused}
   <p role="alert">A source denied access. Scheduled requests for that source are paused.</p>
   <button class="btn preset-outlined-surface-300-700" disabled={busy} onclick={()=>send('/settings',{enabled:records?.settings.enabled,interval_minutes:records?.settings.interval_minutes,revision:records?.settings.revision,resume_spatialest:records?.settings.spatialest_paused,resume_devnet:records?.settings.devnet_paused})}>Resume paused sources</button>
   {/if}
  </fieldset>
  <details><summary>Check history</summary>
    <p>Last successful checks: Spatialest {date(records.settings.spatialest_last_success_at)} · DevNet (all years) {date(records.settings.devnet_last_success_at)}.</p>
    {#if records.attempts.length===0}<p>No attempts yet.</p>{:else}<ul>{#each records.attempts as attempt}<li>{sourceLabel(attempt.source)}{attempt.year?` · ${attempt.year}`:''}: {attempt.status} · {date(attempt.attempted_at)}{attempt.error?` · ${attempt.error}`:''}</li>{/each}</ul>{/if}
  </details>
  <h4>Changes in saved records</h4>
  {#if records.unreviewed_changes>0}<p role="status">{records.unreviewed_changes} unreviewed {records.unreviewed_changes===1?'change':'changes'}.</p><button class="btn preset-outlined-surface-300-700" disabled={busy||!allChangesDisplayed} onclick={reviewChanges}>Mark changes reviewed</button>{:else}<p>No unreviewed changes.</p>{/if}
  {#if (records.changes??[]).length}<ul class="changes">{#each displayedChanges as change (change.id)}<li><strong>{sourceLabel(change.source)}{change.year?` · ${change.year}`:''} · {fieldName(change.field)}</strong> · {date(change.changed_at)}<br/>Previous: {changeValue(change.old,change.field)}<br/>Current: {changeValue(change.new,change.field)}</li>{/each}</ul>{/if}
  {#if records.next_change}<button class="btn preset-outlined-surface-300-700" disabled={busy} onclick={loadOlderChanges}>Older changes</button>{/if}
  <h4>Saved observations</h4>
  {#if latest.length===0}<p>No saved observations yet.</p>{/if}
  {#each latest as item (item.id)}
   <details><summary>{sourceLabel(item.source)}{item.year?` · ${item.year}`:''} · Saved {date(item.observed_at)}</summary>
    {#if item.source==='devnet_history'}
<ul>{#each item.facts as payment}<li>{payment.year} · Due {currency(payment.due)} · Paid {currency(payment.paid)} · Unpaid {currency(payment.unpaid)} · Date paid {payment.date_paid||'Not supplied'}</li>{/each}</ul>
{:else if item.source==='spatialest'}
     <dl><dt>Parcel</dt><dd>{item.facts.identity?.PID}</dd><dt>Site address</dt><dd>{item.facts.identity?.PHYSSTRADD}</dd><dt>Owners</dt><dd>{item.facts.identity?.ownernames}</dd><dt>Class</dt><dd>{item.facts.classification?.PropClassDesc}</dd><dt>Legal description</dt><dd>{item.facts.classification?.LEGDESC_1}</dd><dt>Market value</dt><dd>{currency(item.facts.values?.market_total)}</dd><dt>Assessed value</dt><dd>{currency(item.facts.values?.assessed_total)}</dd></dl>
     <h5>Land</h5><ul>{#each item.facts.land??[] as land}<li>{land.property_use} · {land.acres} acres · {land.land_desc}</li>{/each}</ul>
     <h5>Structures</h5><ul>{#each item.facts.structures??[] as structure}<li>{structure.PROPERTY_USE} · Built {structure.YEARBLT} · Gross area {structure.AREA_GROSS} · {structure.XBEDRM} bedrooms · {structure.XBATHS} baths · Heat {structure.HEAT}</li>{/each}</ul>
     <h5>Sales</h5><ul>{#each item.facts.sales??[] as sale}<li>{sale.row.date_of_sale} · Document {sale.row.document_number} · {currency(sale.price)} · {sale.subdata.grantor} to {sale.subdata.grantee}</li>{/each}</ul>
     <h5>Assessments</h5><ul>{#each item.facts.assessments??[] as assessment}<li>{assessment.parcel_year} · {assessment.assess_date} · {assessment.change_reason} · {currency(assessment.total)}</li>{/each}</ul>
    {:else}
     <dl><dt>Parcel</dt><dd>{item.facts.pid}</dd><dt>Address</dt><dd>{item.facts.address}</dd><dt>Class</dt><dd>{item.facts.class}</dd><dt>Deeded acres</dt><dd>{item.facts.deeded_acres}</dd><dt>Legal description</dt><dd>{item.facts.legal_description}</dd><dt>Market value</dt><dd>{currency(item.facts.full_market)}</dd><dt>Assessed value</dt><dd>{currency(item.facts.assessed)}</dd><dt>Total tax</dt><dd>{currency(item.facts.total_tax)}</dd></dl>
     <h5>Billing for selected year</h5><ul>{#each Object.entries(item.facts.billing??{}) as [label, value]}<li>{label}: {currency(value as Money)}</li>{/each}</ul>
     <h5>Assessment years</h5><ul>{#each item.facts.assessments??[] as assessment}<li>{assessment.year}: land {currency(assessment.land)}, building {currency(assessment.building)}, total {currency(assessment.total)}</li>{/each}</ul>
     <h5>Structures</h5><ul>{#each item.facts.structures??[] as structure}<li>{structure.class} · {structure.description} · {structure.finished_area} · Built {structure.year_built}{#if structure.attributes?.length}<ul>{#each structure.attributes as attribute}<li>{attribute.label}: {attribute.value}</li>{/each}</ul>{/if}</li>{/each}</ul>
    {/if}
   </details>
  {/each}
  {#if records.next_snapshot}<button class="btn preset-outlined-surface-300-700" onclick={loadMore} disabled={busy}>Older observations</button>{/if}
 {/if}
 </section>{/if}
<style>
.record-panel{border-top:1px solid var(--border);padding:14px;font-size:13px;line-height:1.5}.record-panel h3,.record-panel h4{font-weight:600;margin:12px 0 4px}.record-panel p{margin:8px 0}.record-panel button{margin:4px;min-height:40px}.record-panel fieldset{margin:12px 0;padding:10px;border:1px solid var(--border);border-radius:8px}.record-panel input{max-width:75px;min-height:40px;margin:4px 8px;background:var(--color-surface-800);color:inherit}.record-panel details{border-top:1px solid var(--border);padding:8px 0;overflow-wrap:anywhere}.record-panel summary{cursor:pointer;color:var(--color-primary-300);min-height:36px}.record-panel dl{display:grid;grid-template-columns:minmax(100px,35%) 1fr;gap:4px}.record-panel dt{color:var(--muted)}.record-panel ul{padding-left:20px;max-height:270px;overflow:auto}.record-panel li{padding:3px 0}
</style>
