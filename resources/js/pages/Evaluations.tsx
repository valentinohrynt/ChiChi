import { Head, router } from '@inertiajs/react';
import { useState } from 'react';
import { Workspace, PageHead, Panel, Empty, Status, Metric } from '../components/Workspace';

type EvalCase={id:string;input:string;expected_output?:string;must_contain?:string[];must_not_contain?:string[];expected_tools?:string[];forbidden_tools?:string[];output_schema?:Record<string,unknown>;context?:string;max_latency_ms?:number};
type Dataset={id:string;workspace:string;name:string;version?:string;cases:EvalCase[];revision?:string};
type RunSummary={run_id:string;dataset_id:string;subject_id:string;subject_type:string;passed:boolean;pass_rate:number;average_score:number;case_count:number;completed_at:string};
type Review={id:number;scope?:string;message_id?:number;operator:string;rating:number;categories?:string[];incorrect_tool?:boolean;missing_context?:boolean;hallucination?:boolean;suggested_correction?:string;created_at:string};
type Score={name:string;value:number;passed:boolean;weight:number;explanation?:string};
type CaseResult={case_id:string;passed:boolean;score:number;scores:Score[]};
type Report={run_id:string;dataset_id:string;subject_id:string;passed:boolean;cases_passed:number;case_count:number;pass_rate:number;average_score:number;metrics:Record<string,number>;cases:CaseResult[]};
type Props={role:string;enabled?:boolean;datasets?:Dataset[];runs?:RunSummary[];reviews?:Review[];agents?:{id:string;name:string}[];result?:string};
const blankDataset:Dataset={id:'custom-eval',workspace:'default',name:'Custom Evaluation',version:'1',cases:[{id:'case-1',input:'Hello',must_contain:['Hello']}],revision:''};

function csrfHeaders(){const cookie=document.cookie.split('; ').find(x=>x.startsWith('XSRF-TOKEN='));return {'Content-Type':'application/json','Accept':'application/json','X-Requested-With':'XMLHttpRequest','X-XSRF-TOKEN':decodeURIComponent(cookie?.slice(11)??'')};}

export default function Evaluations(p:Props){
 const enabled=p.enabled!==false;
 const [datasetText,setDatasetText]=useState(JSON.stringify(blankDataset,null,2)),[revision,setRevision]=useState(''),[error,setError]=useState('');
 const [datasetID,setDatasetID]=useState((p.datasets??[])[0]?.id??''),[agentID,setAgentID]=useState((p.agents??[])[0]?.id??''),[running,setRunning]=useState(false),[report,setReport]=useState<Report|null>(null);
 const [review,setReview]=useState({scope:'',message_id:'',rating:1,categories:['wrong_answer'],incorrect_tool:false,missing_context:false,hallucination:false,suggested_correction:''});
 function load(d:Dataset){setDatasetText(JSON.stringify(d,null,2));setRevision(d.revision??'')}
 function save(){setError('');let obj:Record<string,unknown>;try{obj=JSON.parse(datasetText) as Record<string,unknown>;if(!obj||typeof obj!=='object'||Array.isArray(obj))throw Error()}catch{setError('Dataset must be a valid JSON object.');return}router.post('/admin/evaluations',{action:'save',snapshot:JSON.stringify(obj),revision},{preserveState:false})}
 async function run(){if(!datasetID||!agentID)return;if(window.prompt('This runs real model calls for every dataset case and may incur provider cost. Type RUN to confirm.')!=='RUN')return;setRunning(true);setError('');setReport(null);try{const res=await fetch('/admin/evaluations/run',{method:'POST',credentials:'same-origin',headers:csrfHeaders(),body:JSON.stringify({dataset_id:datasetID,agent_id:agentID,confirmation:'RUN'})});const v=await res.json();if(!res.ok)throw Error(v.error??'Evaluation failed');setReport(v.report)}catch(e){setError(e instanceof Error?e.message:'Evaluation failed')}finally{setRunning(false)}}
 function submitReview(){setError('');const categories=(review.categories as string[]).filter(Boolean);router.post('/admin/evaluations/reviews',{...review,message_id:review.message_id?Number(review.message_id):0,categories},{preserveState:false})}
 if(!enabled)return <Workspace role={p.role} section="evaluations"><Head title="ChiChi · Evaluation & quality"/><PageHead title="Evaluation & quality" description="Datasets, regression comparison and conversation quality review."/><Panel title="Evaluation is disabled"><p>Set <code>CHICHI_EVALUATION_ENABLED=true</code> after sandbox acceptance.</p></Panel></Workspace>;
 return <Workspace role={p.role} section="evaluations"><Head title="ChiChi · Evaluation & quality"/>
 <PageHead title="Evaluation & quality" description="Reusable datasets, deterministic scoring, regression comparisons and operator conversation reviews. No automatic training or fine-tuning."/>
 {p.result&&<p role="status">Evaluation: {p.result}</p>}{error&&<p role="alert" className="cc-notice error">{error}</p>}
 <Panel title="Evaluation datasets" description="Datasets cover agent behavior, tool selection, structured output, RAG grounding, visual search, security and regression. Built-ins are synthetic fixtures.">
  <div className="cc-actions"><button className="cc-btn secondary" onClick={()=>router.post('/admin/evaluations',{action:'seed'},{preserveState:false})}>Install built-in datasets (skips existing)</button><button className="cc-btn secondary" onClick={()=>{setRevision('');load(blankDataset)}}>New custom dataset</button></div>
  {!(p.datasets??[]).length?<Empty>No datasets saved.</Empty>:(p.datasets??[]).map(d=><div className="cc-card" key={d.id}><div className="flex justify-between"><strong>{d.name} · {d.id}</strong><span>{d.cases.length} cases · v{d.version||'1'}</span></div><button className="cc-btn secondary" onClick={()=>load(d)}>Edit JSON</button></div>)}
 </Panel>
 <Panel title="Dataset JSON editor" description="Typed schema v1. Output schemas are validated before execution; expectations are bounded.">
  <textarea rows={18} className="font-mono text-xs" spellCheck={false} value={datasetText} onChange={e=>setDatasetText(e.target.value)}/>
  <div className="cc-actions"><button className="cc-btn" onClick={save}>Save dataset</button>{revision&&<span className="cc-hint">Editing revision {revision.slice(0,8)}…</span>}</div>
 </Panel>
 <Panel title="Run evaluation" description="Executes every case against a saved Agent Studio profile using real configured providers. Costs may be incurred. Results are persisted with the exact dataset ID.">
  <div className="cc-grid">
   <label className="cc-field">Dataset<select value={datasetID} onChange={e=>setDatasetID(e.target.value)}><option value="">Choose dataset</option>{(p.datasets??[]).map(d=><option key={d.id} value={d.id}>{d.name} ({d.cases.length})</option>)}</select></label>
   <label className="cc-field">Agent profile<select value={agentID} onChange={e=>setAgentID(e.target.value)}><option value="">Choose agent</option>{(p.agents??[]).map(a=><option key={a.id} value={a.id}>{a.name} ({a.id})</option>)}</select></label>
  </div>
  <div className="cc-actions"><button className="cc-btn" disabled={running||!datasetID||!agentID} onClick={()=>void run()}>{running?'Running cases…':'Run evaluation'}</button></div>
  {report&&<div className="mt-4">
   <div className="cc-grid-4"><Metric label="Pass rate" value={Math.round(report.pass_rate*100)+'%'} note={`${report.cases_passed}/${report.case_count} cases`}/><Metric label="Average score" value={Math.round(report.average_score*100)+'%'} note={report.passed?'All passed':'Some cases failed'}/><Metric label="Subject" value={report.subject_id} note={report.dataset_id}/></div>
   <div className="cc-table mt-3"><table><thead><tr><th>Case</th><th>Status</th><th>Score</th><th>Metrics</th></tr></thead><tbody>{report.cases.map(c=><tr key={c.case_id}><td>{c.case_id}</td><td><Status value={c.passed?'passed':'failed'}/></td><td>{Math.round(c.score*100)}%</td><td>{c.scores.map(s=><span key={s.name} title={s.explanation} className={s.passed?'':'text-red-700'}>{s.name}:{Math.round(s.value*100)}% </span>)}</td></tr>)}</tbody></table></div>
  </div>}
 </Panel>
 <Panel title="Recent evaluation runs" description="Historical runs remain workspace-scoped; model comparison uses identical cases and conditions.">
  {!(p.runs??[]).length?<Empty>No evaluation runs recorded.</Empty>:<div className="cc-table"><table><thead><tr><th>Run</th><th>Dataset / subject</th><th>Result</th><th>Pass rate</th><th>Score</th><th>When</th></tr></thead><tbody>{(p.runs??[]).map(r=><tr key={r.run_id}><td className="font-mono text-xs">{r.run_id.slice(0,12)}…</td><td>{r.dataset_id} / {r.subject_id}</td><td><Status value={r.passed?'passed':'failed'}/></td><td>{Math.round(r.pass_rate*100)}%</td><td>{Math.round(r.average_score*100)}%</td><td>{new Date(r.completed_at).toLocaleString()}</td></tr>)}</tbody></table></div>}
 </Panel>
 <Panel title="Conversation quality review" description="Operator feedback records categories and suggested corrections. It never triggers automatic training or fine-tuning.">
  <div className="cc-grid">
   <label className="cc-field">Conversation scope (optional 64 hex)<input value={review.scope} onChange={e=>setReview({...review,scope:e.target.value})}/></label>
   <label className="cc-field">Message ID (optional)<input type="number" min={0} value={review.message_id} onChange={e=>setReview({...review,message_id:e.target.value})}/></label>
   <label className="cc-field">Rating<select value={review.rating} onChange={e=>setReview({...review,rating:Number(e.target.value)})}><option value={1}>Positive</option><option value={-1}>Negative</option></select></label>
   <label className="cc-field">Category<select value={review.categories[0]} onChange={e=>setReview({...review,categories:[e.target.value]})}>{['wrong_answer','incorrect_tool','missing_context','hallucination','tone','policy','other'].map(c=><option key={c}>{c}</option>)}</select></label>
  </div>
  <div className="cc-grid"><label><input type="checkbox" checked={review.incorrect_tool} onChange={e=>setReview({...review,incorrect_tool:e.target.checked})}/> Incorrect tool</label><label><input type="checkbox" checked={review.missing_context} onChange={e=>setReview({...review,missing_context:e.target.checked})}/> Missing context</label><label><input type="checkbox" checked={review.hallucination} onChange={e=>setReview({...review,hallucination:e.target.checked})}/> Hallucination</label></div>
  <label className="cc-field">Suggested correction<textarea rows={3} maxLength={2000} value={review.suggested_correction} onChange={e=>setReview({...review,suggested_correction:e.target.value})}/></label>
  <div className="cc-actions"><button className="cc-btn" onClick={submitReview}>Record review</button></div>
  {(p.reviews??[]).length>0&&<div className="cc-table mt-4"><table><thead><tr><th>When</th><th>Operator</th><th>Rating</th><th>Categories / flags</th><th>Correction</th></tr></thead><tbody>{(p.reviews??[]).map(r=><tr key={r.id}><td>{new Date(r.created_at).toLocaleString()}</td><td>{r.operator}</td><td><Status value={r.rating>0?'positive':'negative'}/></td><td>{(r.categories??[]).join(', ')} {r.incorrect_tool?'tool ':''}{r.missing_context?'context ':''}{r.hallucination?'hallucination':''}</td><td>{r.suggested_correction}</td></tr>)}</tbody></table></div>}
 </Panel>
 </Workspace>;
}
