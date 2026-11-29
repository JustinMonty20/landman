<script lang="ts">
import { onMount } from 'svelte';
import { Tabs } from '@skeletonlabs/skeleton-svelte';
import type { Address, Contacts, Lookup, Research, Result, Source } from './ownerContacts';

type Scope = {parcel:string;fingerprint:string;epoch:number};
type Attempt = {kind:'person'|'research';scope:Scope;controller:AbortController;requestId:string};
type UncertainAttempt = {scope:Scope;requestId:string};
type MetadataRead = {lifetime:number;token:number;parcel:string};
let {parcel}: {parcel:string} = $props();
let tab=$state<'person'|'brave'>('person');
let loaded=$state(false), loading=$state(false), posting=$state<Attempt|null>(null);
let contacts=$state<Contacts|null>(null), research=$state<Research|null>(null);
const cardExcluded=$derived(contacts?.excluded ?? false);
let error=$state(''), personError=$state(''), researchError=$state('');
let query=$state(''), results=$state<Result[]>([]), moreResults=$state(false), searched=$state(false);
let ownerSlot=$state(1), first=$state(''), middle=$state(''), last=$state(''), line1=$state(''), line2=$state(''), city=$state(''), mailState=$state(''), postal=$state(''), page=$state(1);
let acknowledged=$state<UncertainAttempt|null>(null);
let scope=$state<Scope|null>(null), formBinding=$state<{scope:Scope;ownerSlot:number}|null>(null);
let uncertainAttempt=$state<UncertainAttempt|null>(null), sourceChanged=$state(false);
let epoch=0, lastKnownFingerprint:string|null=null, active=true;
let readLifetime=0, readToken=0, currentRead:MetadataRead|null=null;
const base=$derived(`/api/me/favorites/${encodeURIComponent(parcel)}`);
const source=$derived(contacts?.source);
const selectedOwner=$derived(ownerSlot===1?source?.owner_1:source?.owner_2);
const validForm=$derived(Boolean(scope && formBinding?.scope.epoch===scope.epoch && formBinding.ownerSlot===ownerSlot && scope.parcel===parcel && scope.fingerprint===source?.fingerprint && !cardExcluded));
const uncertainty:UncertainAttempt|null=$derived.by(()=>{
 if(!scope)return null;
 if(uncertainAttempt?.scope.epoch===scope.epoch)return uncertainAttempt;
 const latest=contacts?.lookups[0];
 return latest?.status==='unknown' || latest?.status==='pending' ? {scope,requestId:latest.request_id} : null;
});
const recentUncertain=$derived(Boolean(uncertainty));
const acknowledgedUncertainty=$derived(Boolean(uncertainty && acknowledged?.scope.epoch===uncertainty.scope.epoch && acknowledged.requestId===uncertainty.requestId));
const nameValid=$derived(Boolean((first.trim() || middle.trim()) && last.trim()));
const addressValid=$derived(Boolean(line1.trim() && city.trim() && mailState.trim()));
function owns(attempt:Attempt){return active && scope?.epoch===attempt.scope.epoch && scope.parcel===attempt.scope.parcel && scope.parcel===parcel && scope.fingerprint===attempt.scope.fingerprint && posting?.requestId===attempt.requestId && !cardExcluded}
const queryBytes=$derived(new TextEncoder().encode(query).length);
const queryValid=$derived(queryBytes>=2 && queryBytes<=256 && query===query.trim() && !/[\x00-\x1f\x7f]/.test(query) && new TextEncoder().encode(JSON.stringify({query,source_fingerprint:source?.fingerprint??''})).length<=512);
function preset(kind:'business'|'mailing'){
 if(!source)return;
 query=kind==='business' ? `${source.owner_1 || source.owner_2} ${source.mailing.city} ${source.mailing.state} contact information`.trim() : `${[source.mailing.line1,source.mailing.line2,source.mailing.city,source.mailing.state,source.mailing.postal_code].filter(Boolean).join(' ')} contact information`;
}
function safeURL(value:string){try{const url=new URL(value);return (url.protocol==='https:'||url.protocol==='http:') && !url.username && !url.password ? url.href : null}catch{return null}}
class RequestError extends Error {status:number;constructor(status:number){super(`Request failed (${status}).`);this.status=status}}
async function request<T>(url:string,options?:RequestInit):Promise<T>{const response=await fetch(url,{cache:'no-store',...options});if(!response.ok)throw new RequestError(response.status);return response.json()}
function fillMailing(next:Source){line1=next.mailing.line1??'';line2=next.mailing.line2??'';city=next.mailing.city??'';mailState=next.mailing.state??'';postal=next.mailing.postal_code??''}
function clearScopedState(){
 posting?.kind==='research' && posting.controller.abort();posting=null;
 scope=null;formBinding=null;uncertainAttempt=null;first='';middle='';last='';acknowledged=null;
 results=[];moreResults=false;searched=false;research=null;researchError='';personError='';
}
function invalidateScope(){
 readLifetime++;currentRead=null;loading=false;loaded=false;
 clearScopedState();
}
function ownsRead(read:MetadataRead){return active && currentRead?.token===read.token && read.lifetime===readLifetime && read.parcel===parcel}
function selectOwner(){first='';middle='';last='';acknowledged=null;formBinding=scope?{scope,ownerSlot}:null}
function formatAddress(address:Address){
 if(address.full_address)return address.full_address;
 const street=[address.house_number,address.street_pre_direction,address.street_name,address.street_type,address.street_post_direction].filter(Boolean).join(' ');
 const unit=[address.unit_type,address.unit].filter(Boolean).join(' ');
 const zip=[address.zip,address.zip4].filter(Boolean).join('-');
 return [street,unit,[address.city,address.state,zip].filter(Boolean).join(' ')].filter(Boolean).join(', ');
}
async function load(more=false){
 if(loading || (more && !contacts?.next))return;
 const read:MetadataRead={lifetime:readLifetime,token:++readToken,parcel};currentRead=read;
 loading=true;error='';const cursor=more?contacts?.next:'';
 try{
  const data=await request<Contacts>(`${base}/contacts${cursor?`?cursor=${encodeURIComponent(cursor)}`:''}`);
  if(!ownsRead(read))return;
  const previous=scope?.fingerprint ?? lastKnownFingerprint;
  const changed=Boolean(previous && previous!==data.source.fingerprint);
  const entityChanged=contacts!==null && contacts.source.entity_owner!==data.source.entity_owner;
  if(!scope || scope.parcel!==parcel || changed || entityChanged){
   clearScopedState();scope={parcel,fingerprint:data.source.fingerprint,epoch:++epoch};
   fillMailing(data.source);ownerSlot=data.source.owner_1?1:2;formBinding={scope,ownerSlot};
   query=`${data.source.owner_1 || data.source.owner_2} ${data.source.mailing.city} ${data.source.mailing.state} contact information`.trim();
   if(changed || entityChanged)sourceChanged=true;
   if(data.source.entity_owner)tab='brave';
  }
  lastKnownFingerprint=data.source.fingerprint;
  contacts=more?{...data,lookups:[...(contacts?.lookups??[]),...data.lookups]}:data;
  const resolved=contacts.lookups.find(item=>item.request_id===uncertainAttempt?.requestId);
  if(Boolean(scope && uncertainAttempt?.scope.epoch===scope.epoch) && resolved && !['pending','unknown'].includes(resolved.status))uncertainAttempt=null;
  if(!more || changed || entityChanged){const bound=scope;const availability=await request<Research>(`${base}/research`);if(!ownsRead(read))return;if(scope?.epoch===bound?.epoch && !cardExcluded)research=availability}
  if(ownsRead(read))loaded=true;
 }catch(e){if(ownsRead(read)){const removed=e instanceof RequestError && e.status===404;if(removed){invalidateScope();contacts=null}error=removed?'This parcel is no longer a saved lead.':'Could not load saved contacts. Try reloading.'}}
 finally{if(ownsRead(read)){loading=false;currentRead=null}}
}
async function runResearch(){
 if(!source || !scope || !validForm || !research?.enabled || !queryValid || posting)return;
 const attempt:Attempt={kind:'research',scope,controller:new AbortController(),requestId:crypto.randomUUID()};posting=attempt;researchError='';
 try{const data=await request<{results:Result[];more_results_available:boolean}>(`${base}/research`,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({query,source_fingerprint:attempt.scope.fingerprint}),signal:attempt.controller.signal});if(owns(attempt)){results=data.results;moreResults=data.more_results_available;searched=true}}
 catch(e){if(owns(attempt) && !attempt.controller.signal.aborted){
  if(e instanceof RequestError && e.status===404){invalidateScope();contacts=null;error='This parcel is no longer a saved lead.'}
  else researchError=e instanceof RequestError && e.status===409?'Source changed or research unavailable. Reload and review before searching again.':'Research did not complete. Previous results remain available; choose whether to search again.'
 }}
 finally{if(active && posting?.requestId===attempt.requestId)posting=null}
}
async function runPerson(){
 if(!source || source.entity_owner || !scope || !validForm || !contacts?.enabled || contacts.excluded || !selectedOwner || !nameValid || !addressValid || posting || (recentUncertain && !acknowledgedUncertainty))return;
 const attempt:Attempt={kind:'person',scope,controller:new AbortController(),requestId:crypto.randomUUID()};
 const duplicatePermission=recentUncertain && acknowledgedUncertainty;
 posting=attempt;personError='';acknowledged=null;
 try{const lookup=await request<Lookup>(`${base}/contacts`,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({request_id:attempt.requestId,source_fingerprint:attempt.scope.fingerprint,kind:'person',owner_slot:ownerSlot,first_name:first.trim(),middle_name:middle.trim(),last_name:last.trim(),address_line1:line1.trim(),address_line2:line2.trim(),city:city.trim(),state:mailState.trim(),postal_code:postal.trim(),page:Number(page),confirm_uncertain:duplicatePermission}),signal:attempt.controller.signal});if(owns(attempt) && contacts){
  contacts={...contacts,lookups:[lookup,...contacts.lookups.filter(item=>item.id!==lookup.id)]};
  if(lookup.request_id===attempt.requestId && !['pending','unknown'].includes(lookup.status))uncertainAttempt=null;
  else uncertainAttempt={scope:attempt.scope,requestId:attempt.requestId};
  if(lookup.status==='failed'||lookup.status==='unknown'||lookup.status==='pending')personError=`Search status: ${lookup.status}. Check stored history before another paid search.`
 }}
 catch(e){if(owns(attempt) && !attempt.controller.signal.aborted){
  if(e instanceof RequestError && e.status===404){invalidateScope();contacts=null;error='This parcel is no longer a saved lead.'}
  else {uncertainAttempt={scope:attempt.scope,requestId:attempt.requestId};personError=e instanceof RequestError && e.status===409?'Search not started. The recorded source may have changed, or a prior search may still be pending. Reload saved history and review before another paid search.':'Search outcome uncertain. Check saved history before deciding whether to start another paid search. Your form remains unchanged.'}
 }}
 finally{if(active && posting?.requestId===attempt.requestId)posting=null}
}
onMount(()=>{void load();return ()=>{active=false;posting?.controller.abort();results=[];query=''}});
</script>
<svelte:head><title>Owner details | Landman</title></svelte:head>
<main class="owner-details"><a class="back" href="/leads">← Back to Leads</a><h1>Owner details</h1><p class="intro">County owner labels and provider contacts are not verified ownership.</p>
  <div class="owner-body">
   {#if loading && !loaded}<p role="status">Loading saved contacts…</p>{/if}
   {#if error}<p role="alert">{error}</p><button class="btn btn-sm preset-outlined-surface-300-700" onclick={()=>void load()}>Reload saved history</button>{/if}
   {#if contacts && source}
    <section class="source"><h3>County recorded owners and mailing address</h3>{#if sourceChanged}<p class="hint" role="status">Recorded owner or mailing address changed, or the entity label changed. Review the new source before searching.</p>{/if}<p>Owner 1: {source.owner_1 || 'Not recorded'} · Owner 2: {source.owner_2 || 'Not recorded'}</p><p>Owner mailing: {[source.mailing.line1,source.mailing.line2,source.mailing.city,source.mailing.state,source.mailing.postal_code].filter(Boolean).join(', ') || 'Not recorded'}</p><p>Person contact provider: {source.provider}. Research matches may be tenants or other occupants. Review sources before choosing a person to search.</p></section>
    <Tabs value={tab} onValueChange={({value})=>tab=value as 'person'|'brave'}>
     <Tabs.List class="owner-tabs" aria-label="Owner research providers">
      <Tabs.Trigger value="person" class="btn">Enformion</Tabs.Trigger>
      <Tabs.Trigger value="brave" class="btn">Brave Search</Tabs.Trigger>
     </Tabs.List>
     <Tabs.Content value="person">
      {#if source.entity_owner}<p role="status">Paid person search is unavailable for an entity-name match. Saved searches remain below.</p>{/if}
    {#if !source.entity_owner}<section aria-label="Person search"><h3>Separate person search</h3><p>Review a recorded owner and county mailing address. Searching a person associated with a company does not establish parcel ownership. An explicit search may use an allowance or incur a charge.</p>
     <form onsubmit={(event)=>{event.preventDefault();void runPerson()}}>
      <label>Recorded owner<select class="select" bind:value={ownerSlot} onchange={selectOwner}><option value={1} disabled={!source.owner_1}>Owner 1: {source.owner_1 || 'Not recorded'}</option><option value={2} disabled={!source.owner_2}>Owner 2: {source.owner_2 || 'Not recorded'}</option></select></label>
      <div class="fields"><label>First name<input class="input" bind:value={first} /></label><label>Middle name<input class="input" bind:value={middle} /></label><label>Last name<input class="input" bind:value={last} /></label></div>
      <p class="hint">Enter the reviewed person's name yourself. Web excerpts do not fill these fields.</p>
      <label>Owner mailing line 1<input class="input" bind:value={line1} /></label><label>Owner mailing line 2<input class="input" bind:value={line2} /></label>
      <div class="fields"><label>City<input class="input" bind:value={city} /></label><label>State<input class="input" bind:value={mailState} /></label><label>Postal code<input class="input" bind:value={postal} /></label></div>
      <label>Results page (each page is a new search)<select class="select" bind:value={page}>{#each Array.from({length:10},(_,index)=>index+1) as number}<option value={number}>{number}</option>{/each}</select></label>
      {#if uncertainty}{#key `${uncertainty.scope.epoch}:${uncertainty.requestId}`}<label class="warning"><input type="checkbox" checked={acknowledgedUncertainty} disabled={Boolean(posting)} onchange={(event)=>{if(!posting && uncertainty && !cardExcluded)acknowledged=event.currentTarget.checked?uncertainty:null}} /> A previous search is pending or uncertain. I reviewed saved history and accept that another search may incur a duplicate charge.</label>{/key}{/if}
      <button type="submit" class="btn btn-sm preset-filled-primary-500" disabled={!contacts.enabled || contacts.excluded || !validForm || !selectedOwner || !nameValid || !addressValid || Boolean(posting) || (recentUncertain && !acknowledgedUncertainty)}>Search person (paid)</button>
     </form>
     {#if !contacts.enabled || contacts.excluded || cardExcluded || !scope}<p role="status">{contacts.excluded || cardExcluded?'This lead is excluded. Restore it before searching.':!scope?'Reload saved history to review this lead before searching.':'Person search is unavailable.'}</p>{/if}
     {#if !scope}<button class="btn btn-sm preset-outlined-surface-300-700" onclick={()=>void load()}>Reload saved history</button>{/if}
     {#if personError}<p role="alert">{personError}</p>{/if}
     {#if scope && (personError || sourceChanged)}<button class="btn btn-sm preset-outlined-surface-300-700" onclick={()=>void load()}>Reload saved history</button>{/if}
    </section>{/if}
    <section aria-label="Stored person candidates"><h3>Stored person candidates</h3><p>Every candidate is unreviewed. A provider connected flag does not verify current ownership.</p>
     {#if contacts.lookups.length===0}<p>No person searches stored yet.</p>{/if}
     {#each contacts.lookups as lookup (lookup.id)}<article class="lookup"><h4>Owner {lookup.snapshot.owner_slot ?? '?'} · {lookup.snapshot.recorded_owner || 'Recorded owner unavailable'} · {new Date(lookup.created_at).toLocaleString()}</h4><p>Search page {lookup.snapshot.page ?? 1} · {lookup.status} · {lookup.snapshot.submitted_address ? [lookup.snapshot.submitted_address.line1,lookup.snapshot.submitted_address.line2,lookup.snapshot.submitted_address.city,lookup.snapshot.submitted_address.state,lookup.snapshot.submitted_address.postal_code].filter(Boolean).join(', ') : 'Submitted address unavailable'}</p>
      {#if lookup.snapshot.fingerprint && lookup.snapshot.fingerprint!==source.fingerprint}<p class="hint">Owner or mailing address changed. Review this stored match.</p>{/if}
      {#if lookup.status==='no_matches'}<p>No matching people returned for this search.</p>{:else if lookup.status==='failed' || lookup.status==='unknown' || lookup.status==='pending'}<p>Search {lookup.status}. Older stored results remain below. Do not assume no contacts.</p>{/if}
      <div class="candidates">{#each lookup.candidates as candidate}<div class="candidate"><h5>{candidate.full_name || [candidate.name?.first_name,candidate.name?.middle_name,candidate.name?.last_name].filter(Boolean).join(' ') || 'Unnamed candidate'} · Unreviewed</h5><p>Names: {candidate.name_variants?.join(' · ') || 'None returned'}</p><p>Addresses: {candidate.addresses?.length ? '' : 'None returned'}</p><ul>{#each candidate.addresses ?? [] as address}<li>{formatAddress(address)}{address.last_reported_date?' · Last reported '+address.last_reported_date:''}</li>{/each}</ul><p>Phones: {candidate.phones?.length ? '' : 'None returned'}</p><ul>{#each candidate.phones ?? [] as phone}<li>{phone.number}{phone.type?' · '+phone.type:''}{phone.connected===true?' · Provider marked connected':phone.connected===false?' · Provider marked not connected':''}{phone.last_reported_date?' · Last reported '+phone.last_reported_date:''}</li>{/each}</ul><p>Emails: {candidate.emails?.join(' · ') || 'None returned'}</p></div>{/each}</div>
     </article>{/each}
     {#if contacts.next}<button class="btn btn-sm preset-outlined-surface-300-700" disabled={loading} onclick={()=>void load(true)}>Load older history</button>{/if}
    </section>
     </Tabs.Content>
     <Tabs.Content value="brave">
    <section aria-label="Business research"><h3>Business research</h3><p>Search links are not verified owner identities or contacts. Open and review a source yourself.</p>
     <div class="buttons"><button type="button" class="btn btn-sm preset-outlined-surface-300-700" onclick={()=>preset('business')}>Use business name</button><button type="button" class="btn btn-sm preset-outlined-surface-300-700" onclick={()=>preset('mailing')}>Use owner mailing address</button></div>
     <form onsubmit={(event)=>{event.preventDefault();void runResearch()}}><label>Research query<input class="input" bind:value={query} disabled={!research?.enabled || !validForm} /></label>
      {#if query && !queryValid}<p class="hint">Use a short query without extra spaces or line breaks.</p>{/if}
      <button type="submit" class="btn btn-sm preset-filled-primary-500" disabled={!research?.enabled || !validForm || !queryValid || Boolean(posting)}>Search business web</button></form>
     {#if !research?.enabled}<p role="status">{research?.reason || 'Research unavailable.'}</p>{/if}
     {#if researchError}<p role="alert">{researchError}</p>{/if}
     {#if searched}<p>Web results are not verified owners or contacts. Only the first ten links are shown.{moreResults?' More results may exist.':''}</p>
      {#if results.length===0}<p>No web results returned.</p>{/if}
      <ul class="research-links">{#each results as result}<li>{#if safeURL(result.url)}<a href={safeURL(result.url) ?? undefined} target="_blank" rel="noopener noreferrer">{result.title}</a>{:else}<strong>{result.title}</strong><span> · Link unavailable</span>{/if}<p class="url">{safeURL(result.url) || 'Unsafe link omitted'}</p><p>{result.description}</p></li>{/each}</ul>{/if}
    </section>
     </Tabs.Content>
    </Tabs>
   {/if}
  </div>
</main>
<style>
:global(.owner-details .owner-tabs){display:flex;gap:8px;border-bottom:1px solid #525a62;margin-top:18px}:global(.owner-details .owner-tabs [data-selected]){border-bottom:2px solid #70b9ff}
:global(.owner-details :focus-visible){outline:2px solid #70b9ff;outline-offset:2px}

:global(.owner-details){max-width:900px;margin:0 auto;min-width:0;background:#303438;color:#f1f3f5;border:1px solid #747c85;border-radius:9px;box-shadow:0 16px 42px #0009;font-size:12px;line-height:1.45;overflow:hidden;overflow-wrap:anywhere}
:global(.owner-details * ){min-width:0;box-sizing:border-box}
:global(.owner-details .owner-body){padding:12px 14px;overflow-x:hidden}
:global(.owner-details section){padding:9px 0;border-bottom:1px solid #525a62}
:global(.owner-details h3){font-size:14px;font-weight:700;margin:0 0 6px}
:global(.owner-details h4){font-size:12px;font-weight:700}
:global(.owner-details h5){font-size:12px;font-weight:650}
:global(.owner-details p){margin:5px 0}
:global(.owner-details .hint){color:#f4c896}
:global(.owner-details .buttons){display:flex;flex-wrap:wrap;gap:6px;margin:8px 0}
:global(.owner-details form){display:grid;gap:8px;margin:8px 0;max-width:680px}
:global(.owner-details label){display:grid;gap:3px}
:global(.owner-details .fields){display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:7px}
:global(.owner-details .input),:global(.owner-details .select){width:100%;font-size:12px;background:#252a2f;color:white;border:1px solid #68747d;border-radius:5px;padding:6px}
:global(.owner-details .warning){display:flex;align-items:flex-start;gap:7px;color:#f4c896}
:global(.owner-details .research-links),:global(.owner-details .lookup ul){padding-left:17px}
:global(.owner-details li){margin:5px 0}
:global(.owner-details a){color:#85c5ff;text-decoration:underline}
:global(.owner-details .url){color:#b1c1ce;overflow-wrap:anywhere}
:global(.owner-details .lookup){padding:9px;margin:7px 0;background:#262b30;border:1px solid #535b63;border-radius:6px}
:global(.owner-details .candidates){display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,200px),1fr));gap:7px}
:global(.owner-details .candidate){padding:8px;border:1px solid #535b63;border-radius:5px;overflow-wrap:anywhere}
:global(.owner-details .candidate h5){margin:0 0 6px}
@media(max-width:480px){:global(.owner-details .fields){grid-template-columns:repeat(2,minmax(0,1fr))}}
.back{color:#85c5ff;text-decoration:underline}.intro{color:#b8c3cd;margin:5px 0 16px}main.owner-details{padding:24px 20px 60px}.owner-details h1{font-size:24px;font-weight:700;margin:12px 0 2px}.owner-details form button[type=submit]{justify-self:start}
</style>
