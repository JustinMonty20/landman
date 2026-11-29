export type Phone = {number:string;type?:string;connected?:boolean;last_reported_date?:string};
export type Address = {full_address?:string;house_number?:string;street_pre_direction?:string;street_name?:string;street_type?:string;street_post_direction?:string;unit_type?:string;unit?:string;city?:string;state?:string;zip?:string;zip4?:string;first_reported_date?:string;last_reported_date?:string};
export type Candidate = {source_id:string;full_name:string;name:{first_name?:string;middle_name?:string;last_name?:string};name_variants:string[];addresses:Address[];phones:Phone[];emails:string[];review_status:'Unreviewed'};
export type Lookup = {id:string;request_id:string;status:'pending'|'success'|'no_matches'|'failed'|'unknown';snapshot:{fingerprint?:string;recorded_owner?:string;owner_slot?:number;submitted_address?:Source['mailing'];first_name?:string;middle_name?:string;last_name?:string;page?:number;provider?:string};created_at:string;finished_at?:string;error_code?:string;candidates:Candidate[]};
export type Source = {owner_1:string;owner_2:string;mailing:{line1:string;line2:string;city:string;state:string;postal_code:string};provider:string;fingerprint:string;entity_owner:boolean};
export type Contacts = {enabled:boolean;business_enabled:false;business_reason:string;source:Source;excluded:boolean;lookups:Lookup[];next:string};
export type Research = {enabled:boolean;reason:string};
export type Result = {title:string;url:string;description:string};
