<script lang="ts">
import { onMount, untrack } from 'svelte';
import { Popover, Portal } from '@skeletonlabs/skeleton-svelte';
import type { Contacts } from './ownerContacts';
let {parcel,parcelAddress,cardExcluded=false}: {parcel:string;parcelAddress:string|null;cardExcluded?:boolean}=$props();
let open=$state(false), loading=$state(false), contacts=$state<Contacts|null>(null), error=$state('');
let keyboardEntry=$state(false), restoreOnDismiss=$state(false), restoringFocus=false;
let content:HTMLDivElement|undefined;
let lifetime=0, active=true, closeTimer:ReturnType<typeof setTimeout>|undefined, hoverTimer:ReturnType<typeof setTimeout>|undefined;
const saved=$derived((contacts?.lookups ?? []).flatMap(lookup=>lookup.candidates ?? []));
const shown=$derived(saved.slice(0,3));
const omitted=$derived(saved.length-shown.length);
const sourceChanged=$derived(Boolean(contacts?.lookups.some(lookup=>lookup.snapshot.fingerprint && lookup.snapshot.fingerprint!==contacts?.source.fingerprint)));
$effect(()=>{parcel;cardExcluded;untrack(()=>{lifetime++;contacts=null;error='';loading=false;if(open)void load()})});
async function load(){if(loading)return;const current=lifetime;loading=true;error='';try{const response=await fetch(`/api/me/favorites/${encodeURIComponent(parcel)}/contacts`,{cache:'no-store'});if(!response.ok)throw new Error(response.status===404?'This parcel is no longer a saved lead.':'Could not load saved contacts.');const data:Contacts=await response.json();if(active && current===lifetime)contacts=data}catch(e){if(active && current===lifetime)error=e instanceof Error?e.message:'Could not load saved contacts.'}finally{if(active && current===lifetime)loading=false}}
function stopClose(){if(closeTimer)clearTimeout(closeTimer);closeTimer=undefined}
function stopHover(){if(hoverTimer)clearTimeout(hoverTimer);hoverTimer=undefined}
function ownsFocus(){return !!content?.contains(content.ownerDocument.activeElement)}
function closeSoon(){stopClose();closeTimer=setTimeout(()=>{if(!ownsFocus())opened(false)},350)}
function opened(value:boolean){
 if(open===value)return;
 if(!value){restoreOnDismiss=ownsFocus();restoringFocus=restoreOnDismiss;stopHover()}
 open=value;stopClose();lifetime++;
 if(value){contacts=null;error='';loading=false;void load()}
 else{keyboardEntry=false;loading=false}
}
function focusEntered(event:FocusEvent){
 if(restoringFocus){restoringFocus=false;return}
 if(!open && (event.currentTarget as HTMLElement).matches(':focus-visible')){keyboardEntry=true;opened(true)}
}
onMount(()=>()=>{active=false;lifetime++;stopClose();stopHover()});
</script>
<Popover {open} onOpenChange={({open:value})=>opened(value)} autoFocus={keyboardEntry} restoreFocus={restoreOnDismiss} positioning={{placement:'bottom-start',offset:{mainAxis:5},flip:true,slide:true,fitViewport:true,overflowPadding:10,strategy:'fixed'}}>
 <Popover.Trigger type="button" class="btn btn-sm preset-outlined-surface-300-700 owner-trigger" onpointerenter={()=>{stopClose();stopHover();if(!open)hoverTimer=setTimeout(()=>opened(true),120)}} onpointerleave={()=>{stopHover();closeSoon()}} onpointerdown={stopHover} onfocusin={focusEntered} onfocusout={()=>{restoringFocus=false}}>Owner contacts</Popover.Trigger>
 <Portal><Popover.Positioner class="owner-positioner"><Popover.Content class="owner-popup" onpointerenter={(event)=>{content=event.currentTarget as HTMLDivElement;stopClose()}} onpointerleave={closeSoon} onfocusin={(event)=>{content=event.currentTarget as HTMLDivElement}} aria-label="Owner contacts">
  <header><Popover.Title>Saved contacts</Popover.Title><Popover.CloseTrigger type="button" class="btn btn-sm preset-outlined-surface-300-700 close" data-autofocus aria-label="Close owner contacts">×</Popover.CloseTrigger></header>
  <div class="popup-body"><p>Saved parcel · {parcelAddress || 'Address unavailable'}</p>
  {#if loading}<p role="status">Loading saved contacts…</p>{/if}
  {#if error}<p role="alert">{error}</p><button type="button" class="btn btn-sm preset-outlined-surface-300-700" onclick={()=>void load()}>Reload saved contacts</button>{/if}
  {#if contacts}
   {#if sourceChanged}<p class="hint">Owner or mailing address changed. Review stored matches.</p>{/if}
   {#if cardExcluded || contacts.excluded}<p class="hint">This lead is excluded. Saved contacts remain readable.</p>{/if}
   {#if shown.length===0}<p>No saved contacts yet.</p>{/if}
   {#each shown as candidate}<div class="candidate"><strong>{candidate.full_name || [candidate.name?.first_name,candidate.name?.middle_name,candidate.name?.last_name].filter(Boolean).join(' ') || 'Unnamed candidate'} · Unreviewed</strong><p>Phones: {candidate.phones?.map(phone=>phone.number).join(' · ') || 'None returned'}</p><p>Emails: {candidate.emails?.join(' · ') || 'None returned'}</p></div>{/each}
   {#if omitted>0}<p>{omitted} more saved {omitted===1?'candidate':'candidates'} omitted.</p>{/if}
   {#if contacts.next}<p>Older saved history is on the details page.</p>{/if}
  {/if}</div>
 </Popover.Content></Popover.Positioner></Portal>
</Popover>
<style>
:global(.owner-trigger){font-size:11px;margin-top:7px;min-height:30px}
:global(.owner-trigger:focus-visible),:global(.owner-popup :focus-visible){outline:2px solid #70b9ff;outline-offset:2px}
:global(.owner-positioner){z-index:50!important;max-width:calc(100vw - 20px)}
:global(.owner-popup){width:min(350px,calc(100vw - 20px));max-height:min(calc(100dvh - 20px),var(--available-height,calc(100dvh - 20px)));display:flex;flex-direction:column;background:#303438;color:#f1f3f5;border:1px solid #747c85;border-radius:9px;box-shadow:0 16px 42px #0009;font-size:12px;line-height:1.45;overflow:hidden;overflow-wrap:anywhere}
:global(.owner-popup *){min-width:0;box-sizing:border-box}
:global(.owner-popup header){display:flex;justify-content:space-between;align-items:center;padding:10px 12px;border-bottom:1px solid #525a62}
:global(.owner-popup .close){font-size:18px;line-height:1}
:global(.owner-popup .popup-body){padding:10px 12px;overflow:auto;overscroll-behavior:contain}
:global(.owner-popup p){margin:5px 0}
:global(.owner-popup .hint){color:#f4c896}
:global(.owner-popup .candidate){padding:7px 0;border-top:1px solid #525a62}
</style>
