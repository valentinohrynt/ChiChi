import { useEffect, useState } from 'react';
import { Panel, Empty, Status } from './Workspace';

export type CrmFieldDefinition={id:string;workspace?:string;name:string;type:string;options?:string[];required?:boolean;revision?:string};
export type CrmScoreCondition={field:string;operator:string;value?:unknown;points:number};
export type CrmScoringRule={id:string;workspace?:string;name:string;enabled:boolean;conditions:CrmScoreCondition[];revision?:string};
export type CrmSegment={id:string;workspace?:string;name:string;filter:Record<string,unknown>;revision?:string};
export type CrmPipelineStage={id:string;name:string;order:number;required_fields?:string[];allowed_transitions?:string[]};
export type CrmPipeline={id:string;workspace?:string;name:string;stages:CrmPipelineStage[];revision?:string};

type FieldValue={field_id:string;value:unknown;revision?:string;updated_at?:string};
type ScoreRecord={score:number;source:string;contributions?:{rule_id:string;field:string;points:number;reason:string}[];actor?:string;reason?:string;created_at:string};
type ConversationSummary={needs?:string[];unresolved?:string[];commitments?:string[];next_actions?:string[];product_references?:string[];source_message_ids?:number[];message_count?:number;generated_by?:string;updated_at?:string;scope?:string};
type Preference={id:string;name:string;value:string;consent:boolean;source_message_id?:number|null;updated_by?:string;updated_at?:string};
type TimelineEvent={id:string;kind:string;at:string;status?:string;summary:string;metadata?:Record<string,unknown>};
type CopilotDraft={draft:string;intent:string;suggested_actions:string[];recommended_products:{sku:string;name:string}[];knowledge_sources:string[];provider_id?:string;provider?:string;model?:string;fallback_used?:boolean;created_at?:string};
type AdvancedData={scope:string;field_definitions?:CrmFieldDefinition[];field_values?:FieldValue[];scoring_rules?:CrmScoringRule[];latest_score?:ScoreRecord|null;score_history?:ScoreRecord[];segments?:CrmSegment[];pipelines?:CrmPipeline[];summary?:ConversationSummary;summary_stale?:boolean;preferences?:Preference[];timeline?:TimelineEvent[];copilot_enabled?:boolean};
type Props={scope:string;role:string;advancedEnabled:boolean;copilotEnabled:boolean;onChanged?:()=>void};

const csrfHeaders=()=>{const cookie=document.cookie.split('; ').find(x=>x.startsWith('XSRF-TOKEN='));return {'Content-Type':'application/json','Accept':'application/json','X-Requested-With':'XMLHttpRequest','X-XSRF-TOKEN':decodeURIComponent(cookie?.slice(11)??'')}};
const fieldTypes=['text','number','boolean','date','datetime','single_select','multi_select','url'];
const sampleRule='{\n  "id":"rule-1",\n  "name":"Lead stage",\n  "enabled":true,\n  "conditions":[{"field":"stage","operator":"equals","value":"lead","points":20}]\n}';
const sampleSegment='{\n  "id":"high-intent",\n  "name":"High intent leads",\n  "filter":{"min_score":60,"stages":["lead","qualified"]}\n}';
const samplePipeline='{\n  "id":"sales","name":"Sales pipeline","stages":[\n    {"id":"new","name":"New","order":1,"allowed_transitions":["qualified"]},\n    {"id":"qualified","name":"Qualified","order":2,"required_fields":["budget"],"allowed_transitions":["won"]},\n    {"id":"won","name":"Won","order":3}\n  ]\n}';

export default function CRMAdvanced({scope,role,advancedEnabled,copilotEnabled,onChanged}:Props){
 const [data,setData]=useState<AdvancedData|null>(null),[loading,setLoading]=useState(false),[busy,setBusy]=useState(false);
 const [error,setError]=useState(''),[notice,setNotice]=useState('');
 const [fieldInputs,setFieldInputs]=useState<Record<string,string>>({});
 const [fieldForm,setFieldForm]=useState({id:'',name:'',type:'text',options:'',required:false});
 const [ruleSnapshot,setRuleSnapshot]=useState(sampleRule),[seedRevision,setSeedRevision]=useState('');
 const [segmentSnapshot,setSegmentSnapshot]=useState(sampleSegment),[pipelineSnapshot,setPipelineSnapshot]=useState(samplePipeline);
 const [overrideScore,setOverrideScore]=useState(''),[overrideReason,setOverrideReason]=useState('');
 const [transitionPipeline,setTransitionPipeline]=useState(''),[transitionStage,setTransitionStage]=useState('');
 const [segmentMatches,setSegmentMatches]=useState<Record<string,string[]>>({});
 const [prefForm,setPrefForm]=useState({id:'',name:'',value:'',consent:false,source_message_id:''});
 const [copilot,setCopilot]=useState<CopilotDraft|null>(null),[draftText,setDraftText]=useState('');
 const viewer=role==='viewer',admin=role==='admin';

 async function load(){
  if(!advancedEnabled||!scope)return;
  setLoading(true);setError('');
  try{const res=await fetch('/admin/crm/advanced?scope='+encodeURIComponent(scope),{credentials:'same-origin',headers:{'Accept':'application/json'}});const v=await res.json();if(!res.ok)throw new Error(v.error??'CRM intelligence unavailable');setData(v as AdvancedData);const inputs:Record<string,string>={};for(const row of (v.field_values??[]) as FieldValue[]){const def=((v.field_definitions??[]) as CrmFieldDefinition[]).find(x=>x.id===row.field_id);let value=row.value;if(Array.isArray(value))inputs[row.field_id]=value.join(', ');else if(def?.type==='boolean')inputs[row.field_id]=value===true?'true':'false';else inputs[row.field_id]=value==null?'':String(value)}setFieldInputs(inputs);setDraftText((v as AdvancedData).copilot_enabled?(copilot?.draft??''):'')}
  catch(e){setError(e instanceof Error?e.message:'CRM intelligence unavailable')}finally{setLoading(false)}
 }
 useEffect(()=>{setCopilot(null);setDraftText('');setSegmentMatches({});void load()},[scope,advancedEnabled]);

 async function post(body:Record<string,unknown>){
  setBusy(true);setError('');setNotice('');
  try{const res=await fetch('/admin/crm/advanced',{method:'POST',credentials:'same-origin',headers:csrfHeaders(),body:JSON.stringify({scope,...body})});const v=await res.json();if(!res.ok)throw new Error(v.error??'CRM action failed');await load();onChanged?.();return v}
  catch(e){setError(e instanceof Error?e.message:'CRM action failed');return null}finally{setBusy(false)}
 }
 async function generateSummary(){const v=await post({action:'summary_refresh'});if(v){setNotice('Conversation summary refreshed from existing messages.')}}
 async function saveField(def:CrmFieldDefinition){
  const raw=fieldInputs[def.id]??'';let value:unknown=raw;
  if(def.type==='number'){if(raw.trim()==='')value=null;else{const n=Number(raw);if(Number.isNaN(n)){setError(def.name+' must be a number.');return}value=n}}
  else if(def.type==='boolean'){value=raw==='true'}
  else if(def.type==='multi_select'){value=raw.split(',').map(x=>x.trim()).filter(Boolean)}
  const existing=data?.field_values?.find(x=>x.field_id===def.id);
  const v=await post({action:'field_value',field_id:def.id,value,revision:existing?.revision??''});
  if(v)setNotice('Custom field saved.');
 }
 async function saveFieldDefinition(){
  const existing=data?.field_definitions?.find(x=>x.id===fieldForm.id);
  const v=await post({action:'field_save',id:fieldForm.id,revision:existing?.revision??'',name:fieldForm.name,field_type:fieldForm.type,options:fieldForm.options,required:fieldForm.required});
  if(v){setNotice('Custom field definition saved.');setFieldForm({id:'',name:'',type:'text',options:'',required:false})}
 }
 async function saveRule(){
  let parsed:Record<string,unknown>;try{parsed=JSON.parse(ruleSnapshot)}catch{setError('Scoring rule must be valid JSON.');return}
  const id=String(parsed.id??'');const existing=data?.scoring_rules?.find(x=>x.id===id);
  const v=await post({action:'rule_save',id,revision:existing?.revision??seedRevision,snapshot:ruleSnapshot});
  if(v)setNotice('Scoring rule saved.');
 }
 async function saveSegment(){
  let parsed:Record<string,unknown>;try{parsed=JSON.parse(segmentSnapshot)}catch{setError('Segment must be valid JSON.');return}
  const id=String(parsed.id??'');const existing=data?.segments?.find(x=>x.id===id);
  const v=await post({action:'segment_save',id,revision:existing?.revision??'',snapshot:segmentSnapshot});
  if(v)setNotice('Customer segment saved.');
 }
 async function evaluateSegment(id:string){const v=await post({action:'segment_evaluate',id});if(v)setSegmentMatches(old=>({...old,[id]:(v.matches??[]) as string[]}))}
 async function savePipeline(){
  let parsed:Record<string,unknown>;try{parsed=JSON.parse(pipelineSnapshot)}catch{setError('Pipeline must be valid JSON.');return}
  const id=String(parsed.id??'');const existing=data?.pipelines?.find(x=>x.id===id);
  const v=await post({action:'pipeline_save',id,revision:existing?.revision??'',snapshot:pipelineSnapshot});
  if(v)setNotice('CRM pipeline saved.');
 }
 async function recalculateScore(){const v=await post({action:'score_recalculate'});if(v)setNotice('Lead score recalculated from rules.')}
 async function overrideScoreAction(){
  const score=Number(overrideScore);if(!Number.isInteger(score)||score<0||score>100){setError('Score must be an integer from 0 to 100.');return}
  if(!overrideReason.trim()){setError('A reason is required for a manual score override.');return}
  const confirmation=window.prompt('This changes the lead score with an audit trail. Type OVERRIDE to confirm.');if(confirmation!=='OVERRIDE')return;
  const v=await post({action:'score_override',score,reason:overrideReason,confirmation});if(v){setNotice('Lead score overridden with audit trail.');setOverrideScore('');setOverrideReason('')}
 }
 async function applyTransition(){
  if(!transitionPipeline||!transitionStage){setError('Select a pipeline and target stage.');return}
  const v=await post({action:'transition',pipeline_id:transitionPipeline,target_stage:transitionStage});if(v){setNotice('Pipeline stage transitioned.');setTransitionStage('')}
 }
 async function savePreference(){
  if(!prefForm.consent){setError('Explicit customer consent is required before saving a preference.');return}
  const source=prefForm.source_message_id.trim()===''?null:Number(prefForm.source_message_id);
  if(source!==null&&!Number.isInteger(source)){setError('Source message ID must be an integer.');return}
  const v=await post({action:'preference_save',preference_id:prefForm.id,preference_name:prefForm.name,preference_value:prefForm.value,consent:prefForm.consent,source_message_id:source});
  if(v){setNotice('Customer preference saved with consent.');setPrefForm({id:'',name:'',value:'',consent:false,source_message_id:''})}
 }
 async function deletePreference(id:string){if(!window.confirm('Delete this customer preference?'))return;const v=await post({action:'preference_delete',preference_id:id});if(v)setNotice('Customer preference deleted.')}
 async function generateCopilot(){
  setBusy(true);setError('');setNotice('');
  try{const res=await fetch('/admin/crm/copilot',{method:'POST',credentials:'same-origin',headers:csrfHeaders(),body:JSON.stringify({scope})});const v=await res.json();if(!res.ok)throw new Error(v.error??'Copilot draft unavailable');const draft=v.draft as CopilotDraft;setCopilot(draft);setDraftText(draft.draft);setNotice('Draft generated for operator review. Nothing was sent.')}
  catch(e){setError(e instanceof Error?e.message:'Copilot draft unavailable')}finally{setBusy(false)}
 }
 if(!advancedEnabled)return null;
 const fields=data?.field_definitions??[],values=data?.field_values??[],rules=data?.scoring_rules??[],segments=data?.segments??[],pipelines=data?.pipelines??[],summary=data?.summary,latest=data?.latest_score,history=data?.score_history??[],preferences=data?.preferences??[],timeline=data?.timeline??[];
 const selectedPipeline=pipelines.find(x=>x.id===transitionPipeline);
 const stageValues=fields.find(x=>x.id==='stage')?.options??[];
 return <>
  {loading&&<p role="status">Loading CRM intelligence…</p>}
  {error&&<p role="alert" className="cc-notice error">{error}</p>}
  {notice&&<p role="status" className="cc-notice">{notice}</p>}
  <Panel title="Custom CRM fields" description="Typed workspace field definitions. Values are validated and encrypted; viewers are read-only.">
   {fields.length===0?<Empty>No custom fields configured.</Empty>:fields.map(def=><div className="cc-grid" key={def.id}>
    <label className="cc-field">{def.name} ({def.type}{def.required?', required':''})
     {def.type==='boolean'?<select disabled={viewer} value={fieldInputs[def.id]??''} onChange={e=>setFieldInputs(old=>({...old,[def.id]:e.target.value}))}><option value="">Not set</option><option value="true">True</option><option value="false">False</option></select>
     :def.type==='single_select'?<select disabled={viewer} value={fieldInputs[def.id]??''} onChange={e=>setFieldInputs(old=>({...old,[def.id]:e.target.value}))}><option value="">Not set</option>{(def.options??[]).map(option=><option key={option}>{option}</option>)}</select>
     :<input disabled={viewer} value={fieldInputs[def.id]??''} placeholder={def.type==='multi_select'?'Comma-separated options':def.type} onChange={e=>setFieldInputs(old=>({...old,[def.id]:e.target.value}))}/>}
    </label>
    {!viewer&&<div className="cc-actions"><button className="cc-btn secondary" disabled={busy} onClick={()=>void saveField(def)}>Save value</button></div>}
   </div>)}
   <p className="cc-hint">Saved values: {values.length===0?'none':values.map(v=>v.field_id).join(', ')}</p>
   {admin&&<div className="mt-4"><h3>Manage field definitions</h3><div className="cc-grid">
    <label className="cc-field">Field ID<input value={fieldForm.id} onChange={e=>setFieldForm({...fieldForm,id:e.target.value})} placeholder="budget_range"/></label>
    <label className="cc-field">Display name<input value={fieldForm.name} onChange={e=>setFieldForm({...fieldForm,name:e.target.value})}/></label>
    <label className="cc-field">Type<select value={fieldForm.type} onChange={e=>setFieldForm({...fieldForm,type:e.target.value})}>{fieldTypes.map(type=><option key={type}>{type}</option>)}</select></label>
    {(fieldForm.type==='single_select'||fieldForm.type==='multi_select')&&<label className="cc-field">Options (comma separated)<input value={fieldForm.options} onChange={e=>setFieldForm({...fieldForm,options:e.target.value})}/></label>}
    <label><input type="checkbox" checked={fieldForm.required} onChange={e=>setFieldForm({...fieldForm,required:e.target.checked})}/> Required</label>
   </div><button className="cc-btn secondary" disabled={busy||!fieldForm.id||!fieldForm.name} onClick={()=>void saveFieldDefinition()}>Save field definition</button></div>}
  </Panel>

  <Panel title="Lead scoring" description="Rule-based scoring with bounded 0-100 values, explanations, history and audited manual override.">
   {latest?<div className="cc-card"><strong>Current score: {latest.score}/100</strong> · {latest.source} · {new Date(latest.created_at).toLocaleString()}{latest.reason&&<p>Reason: {latest.reason}</p>}{(latest.contributions??[]).length>0&&<ul>{(latest.contributions??[]).map((c,i)=><li key={i}>{c.points>0?'+':''}{c.points} · {c.field} · {c.reason}</li>)}</ul>}</div>:<Empty>No lead score calculated yet.</Empty>}
   {!viewer&&<div className="cc-actions"><button className="cc-btn secondary" disabled={busy} onClick={()=>void recalculateScore()}>Recalculate score</button></div>}
   {!viewer&&<div className="cc-grid"><label className="cc-field">Manual override score<input type="number" min={0} max={100} value={overrideScore} onChange={e=>setOverrideScore(e.target.value)}/></label><label className="cc-field">Override reason<input value={overrideReason} maxLength={500} onChange={e=>setOverrideReason(e.target.value)}/></label><button className="cc-btn secondary" disabled={busy} onClick={()=>void overrideScoreAction()}>Override with audit</button></div>}
   {history.length>1&&<div className="mt-3"><h3>Score history</h3>{history.slice(0,10).map((item,i)=><p key={i}>{new Date(item.created_at).toLocaleString()} · {item.score}/100 · {item.source}{item.actor?` · ${item.actor}`:''}</p>)}</div>}
   {admin&&<><h3>Scoring rules</h3>{rules.map(rule=><div key={rule.id} className="cc-card"><strong>{rule.name}</strong> · {rule.id} · {rule.enabled?'enabled':'disabled'} · {rule.conditions.length} condition(s) <button className="cc-btn secondary" onClick={()=>{setRuleSnapshot(JSON.stringify({id:rule.id,name:rule.name,enabled:rule.enabled,conditions:rule.conditions},null,2));setSeedRevision(rule.revision??'')}}>Edit JSON</button></div>)}
    <label className="cc-field">Rule JSON<textarea rows={8} className="font-mono text-xs" value={ruleSnapshot} onChange={e=>setRuleSnapshot(e.target.value)}/></label><button className="cc-btn secondary" disabled={busy} onClick={()=>void saveRule()}>Save scoring rule</button></>}
  </Panel>

  <Panel title="Customer segments" description="Typed saved filters. Evaluation uses existing CRM data and never executes generated SQL.">
   {segments.length===0?<Empty>No customer segments saved.</Empty>:segments.map(segment=><div key={segment.id} className="cc-card"><strong>{segment.name}</strong> · {segment.id}<p className="cc-hint font-mono text-xs">{JSON.stringify(segment.filter)}</p><button className="cc-btn secondary" disabled={busy} onClick={()=>void evaluateSegment(segment.id)}>Evaluate (up to 100 recent contacts)</button>{segmentMatches[segment.id]&&<p>Matches: {segmentMatches[segment.id].length} {segmentMatches[segment.id].length>0?'· '+segmentMatches[segment.id].map(x=>x.slice(0,10)).join(', '):''}</p>}</div>)}
   {admin&&<><label className="cc-field">Segment JSON<textarea rows={8} className="font-mono text-xs" value={segmentSnapshot} onChange={e=>setSegmentSnapshot(e.target.value)}/></label><button className="cc-btn secondary" disabled={busy} onClick={()=>void saveSegment()}>Save segment</button></>}
  </Panel>

  <Panel title="Pipelines and stage transitions" description="Custom pipelines validate allowed transitions and required fields. Built-in pipeline stages remain compatible.">
   {pipelines.length===0?<Empty>No custom pipelines configured.</Empty>:pipelines.map(pipeline=><div key={pipeline.id} className="cc-card"><strong>{pipeline.name}</strong> · {pipeline.id}<p className="cc-hint">{[...pipeline.stages].sort((a,b)=>a.order-b.order).map(stage=>`${stage.name} (${stage.id})${stage.required_fields?.length?' requires '+stage.required_fields.join(', '):''}`).join(' → ')}</p></div>)}
   {!viewer&&pipelines.length>0&&<div className="cc-grid"><label className="cc-field">Pipeline<select value={transitionPipeline} onChange={e=>{setTransitionPipeline(e.target.value);setTransitionStage('')}}><option value="">Choose pipeline</option>{pipelines.map(p=><option key={p.id} value={p.id}>{p.name}</option>)}</select></label><label className="cc-field">Target stage<select value={transitionStage} onChange={e=>setTransitionStage(e.target.value)}><option value="">Choose stage</option>{(selectedPipeline?.stages??[]).map(stage=><option key={stage.id} value={stage.id}>{stage.name} ({stage.id})</option>)}</select></label><button className="cc-btn secondary" disabled={busy||!transitionStage} onClick={()=>void applyTransition()}>Apply transition</button></div>}
   {admin&&<><label className="cc-field">Pipeline JSON<textarea rows={10} className="font-mono text-xs" value={pipelineSnapshot} onChange={e=>setPipelineSnapshot(e.target.value)}/></label><button className="cc-btn secondary" disabled={busy} onClick={()=>void savePipeline()}>Save pipeline</button></>}
   {stageValues.length>0&&<p className="cc-hint">Configured stage values are applied through the transition validator; missing required fields are rejected.</p>}
  </Panel>

  <Panel title="Conversation summary" description="Operator-facing summary linked to source message IDs. Refreshing never modifies customer data or sends messages.">
   {!summary||!summary.updated_at?<Empty>No saved summary. Generate one from the existing conversation.</Empty>:<div>
    {data?.summary_stale&&<p className="cc-notice">Summary may be stale: newer messages exist.</p>}
    <p className="cc-hint">Generated {new Date(summary.updated_at).toLocaleString()} by {summary.generated_by} · messages {summary.message_count} · sources {(summary.source_message_ids??[]).join(', ')}</p>
    {([['Needs','needs'],['Unresolved questions','unresolved'],['Commitments','commitments'],['Next actions','next_actions'],['Product references','product_references']] as const).map(([label,key])=>{const list=summary[key]??[];return <div key={key}><h3>{label}</h3>{list.length===0?<p className="cc-hint">None</p>:<ul>{list.map((item,i)=><li key={i}>{item}</li>)}</ul>}</div>})}
   </div>}
   {!viewer&&<button className="cc-btn secondary" disabled={busy} onClick={()=>void generateSummary()}>Refresh conversation summary</button>}
  </Panel>

  <Panel title="Customer preferences" description="Only store explicit customer preferences with consent and source attribution. Operators can correct or delete entries.">
   {preferences.length===0?<Empty>No customer preferences stored with consent.</Empty>:preferences.map(pref=><div key={pref.id} className="cc-card"><strong>{pref.name}</strong>: {pref.value}<p className="cc-hint">Consent: {pref.consent?'yes':'no'} · {pref.source_message_id?`message ${pref.source_message_id}`:'no source message'} · updated {pref.updated_at?new Date(pref.updated_at).toLocaleString():''}</p>{!viewer&&<div className="cc-actions"><button className="cc-btn secondary" onClick={()=>setPrefForm({id:pref.id,name:pref.name,value:pref.value,consent:pref.consent,source_message_id:pref.source_message_id!=null?String(pref.source_message_id):''})}>Edit</button><button className="cc-btn secondary" disabled={busy} onClick={()=>void deletePreference(pref.id)}>Delete</button></div>}</div>)}
   {!viewer&&<><div className="cc-grid"><label className="cc-field">Preference name<input value={prefForm.name} maxLength={120} onChange={e=>setPrefForm({...prefForm,name:e.target.value})}/></label><label className="cc-field">Preference value<input value={prefForm.value} maxLength={2000} onChange={e=>setPrefForm({...prefForm,value:e.target.value})}/></label><label className="cc-field">Source message ID (optional)<input value={prefForm.source_message_id} onChange={e=>setPrefForm({...prefForm,source_message_id:e.target.value})}/></label><label><input type="checkbox" checked={prefForm.consent} onChange={e=>setPrefForm({...prefForm,consent:e.target.checked})}/> Explicit customer consent recorded</label></div><button className="cc-btn secondary" disabled={busy||!prefForm.consent||!prefForm.name.trim()||!prefForm.value.trim()} onClick={()=>void savePreference()}>Save preference</button></>}
  </Panel>

  <Panel title="AI Copilot" description="Generates an operator draft, intent, suggested actions, verified product references and knowledge sources. Drafts are never sent automatically.">
   {!copilotEnabled||!data?.copilot_enabled?<Empty>AI Copilot is disabled. Set CHICHI_ADVANCED_CRM_ENABLED and CHICHI_AI_COPILOT_ENABLED after sandbox acceptance.</Empty>:<>
    {!viewer&&<div className="cc-actions"><button className="cc-btn" disabled={busy} onClick={()=>void generateCopilot()}>{busy?'Drafting…':'Generate draft (not sent)'}</button></div>}
    {!copilot?<Empty>No draft generated. Drafting does not write CRM data or send messages.</Empty>:<div className="cc-card">
     <p><strong>Draft only — not sent.</strong> {copilot.provider_id?`Provider ${copilot.provider_id}`:copilot.provider} / {copilot.model}</p>
     <label className="cc-field">Suggested reply draft<textarea rows={7} value={draftText} onChange={e=>setDraftText(e.target.value)}/></label>
     <button className="cc-btn secondary" onClick={()=>void navigator.clipboard?.writeText(draftText)}>Copy draft</button>
     <p>Intent: {copilot.intent||'—'}</p>
     {(copilot.suggested_actions??[]).length>0&&<><h3>Suggested actions</h3><ul>{(copilot.suggested_actions??[]).map((action,i)=><li key={i}>{action}</li>)}</ul></>}
     {(copilot.recommended_products??[]).length>0&&<><h3>Verified published products</h3><ul>{(copilot.recommended_products??[]).map(p=><li key={p.sku}>{p.sku} — {p.name}</li>)}</ul></>}
     {(copilot.knowledge_sources??[]).length>0&&<><h3>Knowledge sources</h3><ul>{(copilot.knowledge_sources??[]).map((source,i)=><li key={i}>{source}</li>)}</ul></>}
    </div>}
   </>}
  </Panel>

  <Panel title="Customer timeline" description="Unified, read-only view built from existing messages, requests, pipeline changes, tool approvals, feedback, preferences and summaries without duplicating storage.">
   {timeline.length===0?<Empty>No timeline events yet.</Empty>:timeline.map(event=><div key={event.id} className="cc-card"><strong>{new Date(event.at).toLocaleString()}</strong> · {event.kind} {event.status&&<Status value={event.status}/>}<p>{event.summary}</p>{event.metadata&&Object.keys(event.metadata).length>0&&<p className="cc-hint font-mono text-xs">{JSON.stringify(event.metadata)}</p>}</div>)}
  </Panel>
 </>;
}
