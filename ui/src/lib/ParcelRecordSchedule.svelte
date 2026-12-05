<script lang="ts">
import RecordCheckRow, {type Check} from './RecordCheckRow.svelte';
let {parcel,parcelNumber,excluded}: {parcel:string;parcelNumber:string|null;excluded:boolean}=$props();
let check=$state<Check|null>(null),error=$state('');
const displayed=$derived(check?{...check,excluded,parcel_number:parcelNumber??check.parcel_number}:null);
let request=0;
async function load(id:string,version:number){try{
const response=await fetch(`/api/me/favorites/${id}/records`);
if(!response.ok)throw Error();
const data=await response.json();
if(version!==request||id!==parcel)return;
check=data.settings.enabled?{parcel_id:id,parcel_number:parcelNumber??'',address:'',revision:data.settings.revision,interval_minutes:data.settings.interval_minutes,excluded,next_due:data.settings.next_due,spatialest_paused:data.settings.spatialest_paused,devnet_paused:data.settings.devnet_paused,latest_status:data.operation?.status??'',latest_at:data.operation?.created_at??null}:null;
error='';
}catch{if(version===request&&id===parcel)error='Could not read scheduled checks.'}}
$effect(()=>{const id=parcel,version=++request;check=null;error='';void load(id,version);return()=>{request++}});
</script>
{#if error}<p role="alert">{error}</p>{/if}
{#if displayed}<section aria-label="Parcel property record schedule"><h3>Scheduled property record check</h3><RecordCheckRow check={displayed} ondisabled={()=>check=null} onconflict={()=>{void load(parcel,request)}} /></section>{/if}
