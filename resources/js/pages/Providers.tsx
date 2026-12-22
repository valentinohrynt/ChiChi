import { Head, router } from '@inertiajs/react';
import { useState } from 'react';
import { Workspace, PageHead, Panel, Empty, Status } from '../components/Workspace';

type Caps={chat?:boolean;structured_output?:boolean;tool_calling?:boolean;streaming?:boolean;image_input?:boolean;audio_input?:boolean;embeddings?:boolean};
type Provider={id:string;workspace?:string;type:string;display_name:string;base_url?:string;model:string;api_mode?:string;timeout_ms?:number;max_retries?:number;enabled:boolean;has_key?:boolean;revision?:string;capabilities?:Caps};
type Route={id:string;workspace?:string;primary:string;fallbacks?:string[];max_attempts?:number;total_timeout_ms?:number;max_cost_microusd?:number;input_cost_per_million?:number;output_cost_per_million?:number;required_capabilities?:string[];revision?:string};
type Props={role:string;enabled?:boolean;providers?:Provider[];routes?:Route[];types?:string[];result?:string};

const blankProvider={id:'',display_name:'',type:'openai',base_url:'',model:'',api_key:'',api_mode:'chat_completions',timeout_ms:30000,max_retries:0,enabled:false};
const blankRoute:Route={id:'',primary:'',fallbacks:[],max_attempts:2,total_timeout_ms:45000,max_cost_microusd:0,input_cost_per_million:0,output_cost_per_million:0,required_capabilities:[]};

export default function Providers(p:Props){
 const enabled=p.enabled!==false;
 const [selected,setSelected]=useState(''),[form,setForm]=useState<Provider>({...blankProvider} as Provider),[key,setKey]=useState(''),[route,setRoute]=useState<Route>({...blankRoute}),[error,setError]=useState('');
 function edit(v:Provider){setSelected(v.id);setForm({...blankProvider,...v,base_url:v.base_url??'',api_mode:v.api_mode||defaultMode(v.type)});setKey('')}
 const apiModes=(type:string)=>type==='gemini'?['generate_content']:type==='ollama'?['chat_completions','ollama_chat']:['chat_completions'];
 const defaultMode=(type:string)=>type==='gemini'?'generate_content':'chat_completions';
 function save(){setError('');const payload={...form,api_key:key,workspace:form.workspace??'default'};router.post('/admin/providers',{action:'save',snapshot:JSON.stringify(payload),revision:form.revision??''},{preserveState:false})}
 function remove(v:Provider){if(!window.confirm('Delete provider '+v.id+'? Routes using it must be removed first.'))return;router.post('/admin/providers',{action:'delete',id:v.id,revision:v.revision??'',confirmation:'DELETE'},{preserveState:false})}
 function saveRoute(){setError('');router.post('/admin/providers',{action:'route',route_snapshot:JSON.stringify(route),revision:route.revision??''},{preserveState:false})}
 function removeRoute(v:Route){if(!window.confirm('Delete model route '+v.id+'?'))return;router.post('/admin/providers',{action:'route_delete',id:v.id,revision:v.revision??'',confirmation:'DELETE'},{preserveState:false})}
 if(!enabled)return <Workspace role={p.role} section="providers"><Head title="ChiChi · Providers & routing"/><PageHead title="Providers & routing" description="Unified encrypted model provider registry and deterministic fallback routing."/><Panel title="Unified provider registry is disabled"><p>Set <code>CHICHI_UNIFIED_PROVIDER_ENABLED=true</code> after sandbox acceptance. Existing Agent Studio provider configuration remains active.</p></Panel></Workspace>;
 return <Workspace role={p.role} section="providers"><Head title="ChiChi · Providers & routing"/>
 <PageHead title="Providers & routing" description="Encrypted provider configurations, explicit capability detection and bounded deterministic primary/fallback routing."/>
 {p.result&&<p role="status">Provider registry: {p.result}</p>}{error&&<p role="alert">{error}</p>}
 <Panel title="Configured providers" description="API keys are encrypted and never rendered. Capabilities are declared, not assumed for every model.">
  <div className="cc-actions"><button className="cc-btn secondary" onClick={()=>{setSelected('');setForm({...blankProvider} as Provider);setKey('')}}>New provider</button><button className="cc-btn secondary" onClick={()=>{if(window.confirm('Import current global AI settings as an encrypted provider and create a default route?'))router.post('/admin/providers',{action:'import_legacy'},{preserveState:false})}}>Import legacy global AI</button></div>
  {!(p.providers??[]).length?<Empty>No unified providers configured. Legacy Agent Studio settings still work.</Empty>:(p.providers??[]).map(v=><div className="cc-card" key={v.id}><div className="flex justify-between"><strong>{v.display_name||v.id} · {v.id}</strong><Status value={v.enabled?'enabled':'disabled'}/></div><p>{v.type} · {v.model} {v.base_url?`· ${v.base_url}`:''}</p><p className="cc-hint">Key stored: {v.has_key?'yes':'no'} · timeout {v.timeout_ms??30000} ms · retries {v.max_retries??0}</p><p className="cc-hint">Capabilities: {Object.entries(v.capabilities??{}).filter(([,on])=>on).map(([k])=>k).join(', ')||'none'}</p><div className="cc-actions"><button className="cc-btn secondary" onClick={()=>edit(v)}>Edit</button><button className="cc-btn secondary" onClick={()=>remove(v)}>Delete</button></div></div>)}
 </Panel>
 <Panel title={selected?'Edit provider '+selected:'New provider'} description="Ollama and OpenAI-compatible endpoints may use local HTTP; cloud endpoints require HTTPS. Leave API key blank to retain it when type/base URL are unchanged.">
  <div className="cc-grid">
   <label className="cc-field">ID<input value={form.id} disabled={!!selected} onChange={e=>setForm({...form,id:e.target.value})} placeholder="openai-main"/></label>
   <label className="cc-field">Display name<input value={form.display_name} onChange={e=>setForm({...form,display_name:e.target.value})}/></label>
   <label className="cc-field">Type<select value={form.type} onChange={e=>{const type=e.target.value;setForm({...form,type,api_mode:defaultMode(type)})}}>{(p.types??['openai','gemini','openrouter','ollama','openai_compatible']).map(t=><option key={t}>{t}</option>)}</select></label>
   <label className="cc-field">Model<input value={form.model} onChange={e=>setForm({...form,model:e.target.value})}/></label>
   <label className="cc-field">Base URL (optional)<input value={form.base_url??''} onChange={e=>setForm({...form,base_url:e.target.value})} placeholder="https://api.openai.com/v1"/></label>
   <label className="cc-field">API key<input type="password" autoComplete="new-password" value={key} onChange={e=>setKey(e.target.value)} placeholder={form.has_key?'Stored — leave blank to retain':'Enter key (optional for local/custom)'}/></label>
   <label className="cc-field">API mode<select value={form.api_mode??defaultMode(form.type)} onChange={e=>setForm({...form,api_mode:e.target.value})}>{apiModes(form.type).map(x=><option key={x}>{x}</option>)}</select></label>
   <label className="cc-field">Timeout ms<input type="number" min={100} max={120000} value={form.timeout_ms??30000} onChange={e=>setForm({...form,timeout_ms:Number(e.target.value)})}/></label>
   <label className="cc-field">Max retries<input type="number" min={0} max={5} value={form.max_retries??0} onChange={e=>setForm({...form,max_retries:Number(e.target.value)})}/></label>
   <label className="cc-field"><input type="checkbox" checked={form.enabled} onChange={e=>setForm({...form,enabled:e.target.checked})}/> Enabled</label>
  </div>
  <div className="cc-actions"><button className="cc-btn" onClick={save}>Save provider</button></div>
 </Panel>
 <Panel title="Model routes" description="Ordered fallbacks apply only to transient provider failures (timeout, unavailable, 429, 5xx). Auth, request, permission, refusal and validation failures never fail over.">
  {!(p.routes??[]).length?<Empty>No explicit routes configured.</Empty>:(p.routes??[]).map(r=><div className="cc-card" key={r.id}><strong>{r.id}</strong>: {r.primary}{(r.fallbacks??[]).length?` → ${(r.fallbacks??[]).join(' → ')}`:''}<p className="cc-hint">max attempts {r.max_attempts??'auto'} · timeout {r.total_timeout_ms??'provider'} ms · budget {r.max_cost_microusd??0} micro-USD · capabilities {(r.required_capabilities??[]).join(', ')||'chat'}</p><div className="cc-actions"><button className="cc-btn secondary" onClick={()=>setRoute({...blankRoute,...r,fallbacks:r.fallbacks??[],required_capabilities:r.required_capabilities??[]})}>Edit route</button><button className="cc-btn secondary" onClick={()=>removeRoute(r)}>Delete route</button></div></div>)}
  <div className="cc-grid mt-4">
   <label className="cc-field">Route ID<input value={route.id} onChange={e=>setRoute({...route,id:e.target.value})}/></label>
   <label className="cc-field">Primary provider<select value={route.primary} onChange={e=>setRoute({...route,primary:e.target.value})}><option value="">Choose provider</option>{(p.providers??[]).map(v=><option key={v.id}>{v.id}</option>)}</select></label>
   <label className="cc-field">Fallbacks (comma separated IDs)<input value={(route.fallbacks??[]).join(', ')} onChange={e=>setRoute({...route,fallbacks:e.target.value.split(',').map(x=>x.trim()).filter(Boolean)})}/></label>
   <label className="cc-field">Required capabilities (comma separated)<input value={(route.required_capabilities??[]).join(', ')} onChange={e=>setRoute({...route,required_capabilities:e.target.value.split(',').map(x=>x.trim()).filter(Boolean)})} placeholder="structured_output, tool_calling"/></label>
   <label className="cc-field">Max attempts<input type="number" min={0} max={16} value={route.max_attempts??2} onChange={e=>setRoute({...route,max_attempts:Number(e.target.value)})}/></label>
   <label className="cc-field">Total timeout ms<input type="number" min={0} max={300000} value={route.total_timeout_ms??45000} onChange={e=>setRoute({...route,total_timeout_ms:Number(e.target.value)})}/></label>
   <label className="cc-field">Max budget micro-USD<input type="number" min={0} value={route.max_cost_microusd??0} onChange={e=>setRoute({...route,max_cost_microusd:Number(e.target.value)})}/></label>
   <label className="cc-field">Input cost / million tokens<input type="number" min={0} step="any" value={route.input_cost_per_million??0} onChange={e=>setRoute({...route,input_cost_per_million:Number(e.target.value)})}/></label>
   <label className="cc-field">Output cost / million tokens<input type="number" min={0} step="any" value={route.output_cost_per_million??0} onChange={e=>setRoute({...route,output_cost_per_million:Number(e.target.value)})}/></label>
  </div>
  <div className="cc-actions"><button className="cc-btn" onClick={saveRoute}>Save model route</button></div>
 </Panel>
 </Workspace>;
}
