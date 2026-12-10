import { Head, router } from '@inertiajs/react';
import { useState } from 'react';
import { Workspace, PageHead, Panel, Empty } from '../components/Workspace';
type Agent={id:string;name:string;description:string;instructions:string;model:string;commerce:boolean;documents:string[];delegates:string[]};
type Studio={default:string;gateways:Record<string,string>;agents:Agent[]};
type Doc={id:string;title:string};
type Props={role:string;studio:Studio;revision:string;documents:Doc[];gateways:string[];result:string};
export default function Agents(p:Props){
 const [s,setS]=useState<Studio>(()=>({default:p.studio.default??'',gateways:p.studio.gateways??{},agents:(p.studio.agents??[]).map(a=>({...a,documents:a.documents??[],delegates:a.delegates??[]}))}));
 const [selected,setSelected]=useState(s.agents[0]?.id??'');
 const [title,setTitle]=useState('');const [body,setBody]=useState('');const [file,setFile]=useState<File|null>(null);const [busy,setBusy]=useState(false);const [error,setError]=useState('');
 const a=s.agents.find(x=>x.id===selected),docs=p.documents??[];
 function update(v:Partial<Agent>){setS(old=>({...old,agents:old.agents.map(x=>x.id===selected?{...x,...v}:x)}))}
 function add(){if(s.agents.length>=16)return;const id='agent-'+crypto.randomUUID();setS(old=>({...old,agents:[...old.agents,{id,name:'New agent',description:'',instructions:'',model:'',commerce:false,documents:[],delegates:[]}]}));setSelected(id)}
 function remove(){if(!a||!window.confirm('Remove this agent? Save to apply.'))return;setS(old=>({...old,default:old.default===a.id?'':old.default,gateways:Object.fromEntries(Object.entries(old.gateways).filter(([,v])=>v!==a.id)),agents:old.agents.filter(x=>x.id!==a.id).map(x=>({...x,delegates:x.delegates.filter(v=>v!==a.id)}))}));setSelected('')}
 function save(){router.post('/admin/agents',{snapshot:JSON.stringify(s),revision:p.revision},{preserveState:false,onStart:()=>setBusy(true),onFinish:()=>setBusy(false)})}
 async function upload(){
  setError('');if(!title.trim()||(!file&&!body.trim())){setError('Enter a title and choose a file or paste text.');return}
  if(file&&file.size>2*1024*1024){setError('File exceeds 2 MiB.');return}
  setBusy(true);try{let data='';if(file){const bytes=new Uint8Array(await file.arrayBuffer());for(let i=0;i<bytes.length;i+=8192)data+=String.fromCharCode(...bytes.subarray(i,i+8192));data=btoa(data)}
   router.post('/admin/agents/documents',{action:'upload',title,text:body,filename:file?.name??'',data},{preserveState:false,onFinish:()=>setBusy(false)})
  }catch{setError('Unable to read file.');setBusy(false)}
 }
 const selectAgent=(v:string,change:(v:string)=>void)=><select value={v} onChange={e=>change(e.target.value)}><option value="">Legacy commerce assistant</option>{s.agents.map(x=><option key={x.id} value={x.id}>{x.name}</option>)}</select>;
 return <Workspace role={p.role} section="agents"><Head title="AI Agent Studio"/><PageHead title="AI Agent Studio" description="Build independent agents, route channels, and attach approved documents."><button disabled={busy} onClick={save}>Save configuration</button></PageHead>
 {p.result&&<p role="status">Studio: {p.result}</p>}
 <Panel title="Agents" description="Up to 16 agents. Changes are drafts until saved."><div><button onClick={add} disabled={s.agents.length>=16}>Add agent</button></div>
 <label>Select agent<select value={selected} onChange={e=>setSelected(e.target.value)}><option value="">Choose an agent</option>{s.agents.map(x=><option key={x.id} value={x.id}>{x.name}</option>)}</select></label>
 {!a?<Empty>No agent selected. The legacy assistant remains available.</Empty>:<>
 <label>Name<input value={a.name} maxLength={100} onChange={e=>update({name:e.target.value})}/></label>
 <label>Specialization / routing description<input value={a.description} maxLength={500} onChange={e=>update({description:e.target.value})}/></label>
 <label>System instructions<textarea rows={8} maxLength={4000} value={a.instructions} onChange={e=>update({instructions:e.target.value})}/></label>
 <label>Model override (same configured provider)<input value={a.model} maxLength={191} placeholder="Use global model" onChange={e=>update({model:e.target.value})}/></label>
 <label><input type="checkbox" checked={a.commerce} onChange={e=>update({commerce:e.target.checked})}/> Enable legacy commerce, catalog and authorized transaction tools</label>
 <h3>Document knowledge</h3>{docs.length===0?<Empty>Upload a document below.</Empty>:docs.map(d=><label key={d.id}><input type="checkbox" checked={a.documents.includes(d.id)} disabled={!a.documents.includes(d.id)&&a.documents.length>=8} onChange={e=>update({documents:e.target.checked?[...a.documents,d.id]:a.documents.filter(x=>x!==d.id)})}/>{d.title}</label>)}
 <h3>Allowed agent handoffs</h3>{s.agents.filter(x=>x.id!==a.id).map(x=><label key={x.id}><input type="checkbox" checked={a.delegates.includes(x.id)} disabled={!a.delegates.includes(x.id)&&a.delegates.length>=8} onChange={e=>update({delegates:e.target.checked?[...a.delegates,x.id]:a.delegates.filter(v=>v!==x.id)})}/>{x.name} — {x.description}</label>)}
 <button onClick={remove}>Remove agent</button></>}
 </Panel>
 <Panel title="Channel routing" description="A channel without an override uses the default. Leaving the default empty preserves existing behavior.">
 <label>Default agent{selectAgent(s.default,v=>setS(old=>({...old,default:v})))}</label>
 {(p.gateways??[]).map(id=><label key={id}>{id}<select value={s.gateways[id]??''} onChange={e=>{const next={...s.gateways};if(e.target.value)next[id]=e.target.value;else delete next[id];setS(old=>({...old,gateways:next}))}}><option value="">Use default</option>{s.agents.map(x=><option key={x.id} value={x.id}>{x.name}</option>)}</select></label>)}
 </Panel>
 <Panel title="Document knowledge" description="Local lexical retrieval, no vector service required. Upload only documents approved for customer-facing use. Save agent edits before uploading or deleting.">
 <label>Document title<input value={title} onChange={e=>setTitle(e.target.value)} maxLength={180}/></label><label>Text, Markdown, DOCX, or PDF<input type="file" accept=".txt,.md,.docx,.pdf" onChange={e=>setFile(e.target.files?.[0]??null)}/></label>
 <label>Or paste text<textarea rows={6} value={body} onChange={e=>setBody(e.target.value)} disabled={!!file}/></label><p>2 MiB file / 28 KB extracted text. PDF requires local Poppler pdftotext; scanned PDFs are not supported.</p>
 {error&&<p role="alert">{error}</p>}<button disabled={busy} onClick={()=>void upload()}>Upload document</button>
 {docs.map(d=><div key={d.id}><span>{d.title}</span> <button disabled={busy||s.agents.some(x=>x.documents.includes(d.id))} onClick={()=>{if(window.confirm('Delete this document?'))router.post('/admin/agents/documents',{action:'delete',id:d.id},{preserveState:false})}}>Delete</button></div>)}
 </Panel></Workspace>
}
