import { Head, router } from '@inertiajs/react';
import { useState } from 'react';
import { Workspace, PageHead, Panel, Empty, Metric, Status } from '../components/Workspace';

type UsageRow={provider:string;model:string;calls:number;input_tokens:number;output_tokens:number;cached_tokens:number;embedding_tokens:number;reported_cost_microusd:number;estimated_cost_microusd:number;errors:number;average_latency_ms:number};
type Usage={from:string;to:string;rows:UsageRow[];total_calls:number;total_tokens:number;reported_cost_microusd:number;estimated_cost_microusd:number};
type Performance={window_minutes:number;calls:number;errors:number;error_rate:number;throughput_per_minute:number;p50_latency_ms:number;p95_latency_ms:number;p99_latency_ms:number;average_latency_ms:number};
type Breakdown={key:string;calls:number;errors:number;cost_microusd:number;average_latency_ms:number;p95_latency_ms:number};
type Audit={id:number;workspace:string;actor:string;action:string;resource_type:string;resource_id?:string;outcome:string;details?:Record<string,unknown>;created_at:string};
type Trace={trace_id:string;span_id:string;parent_span_id?:string;run_id:string;workflow_id?:string;agent_id?:string;kind:string;name?:string;status:string;provider?:string;model?:string;duration_ms:number;input_tokens:number;output_tokens:number;cost_microusd:number;cost_reported?:boolean;started_at:string};
type Resources={captured_at:string;goroutines:number;alloc_bytes:number;heap_alloc_bytes:number;heap_sys_bytes:number;stack_inuse_bytes:number;sys_bytes:number;num_gc:number;cpu_count:number};
type Props={role:string;enabled?:boolean;usage?:Usage;performance?:Performance;agents?:Breakdown[];workflows?:Breakdown[];audit?:Audit[];traces?:Trace[];resources?:Resources;trace_query?:string;run_query?:string};
const bytes=(v:number)=>(v/1024/1024).toFixed(1)+' MiB';
const usd=(v:number)=>(v/1000000).toFixed(6);

export default function Observability(p:Props){
 const enabled=p.enabled!==false;
 const [query,setQuery]=useState(p.trace_query??p.run_query??''),[mode,setMode]=useState(p.trace_query?'trace':'run');
 function search(){const q=mode==='trace'?'trace=':'run=';router.get('/admin/observability?'+q+encodeURIComponent(query.trim()),{},{preserveState:false})}
 if(!enabled)return <Workspace role={p.role} section="observability"><Head title="ChiChi · Observability & audit"/><PageHead title="Observability & audit" description="Workspace execution traces, cost analytics, performance percentiles and append-only audit logs."/><Panel title="Observability is disabled"><p>Set <code>CHICHI_OPENTELEMETRY_ENABLED=true</code> after sandbox acceptance. Existing usage and analytics dashboards remain available.</p></Panel></Workspace>;
 const u=p.usage, perf=p.performance, r=p.resources;
 return <Workspace role={p.role} section="observability"><Head title="ChiChi · Observability & audit"/>
 <PageHead title="Observability & audit" description="Workspace-scoped execution traces, provider-reported vs estimated costs, latency percentiles, resources and audit events."/>
 <div className="cc-grid-4">
  <Metric label="Traced calls · 7d" value={perf?.calls??0} note={`${((perf?.error_rate??0)*100).toFixed(1)}% error rate`}/>
  <Metric label="P95 latency" value={`${Math.round(perf?.p95_latency_ms??0)} ms`} note={`P50 ${Math.round(perf?.p50_latency_ms??0)} · P99 ${Math.round(perf?.p99_latency_ms??0)}`}/>
  <Metric label="Reported cost" value={'$'+usd(u?.reported_cost_microusd??0)} note="Provider-reported only"/>
  <Metric label="Estimated cost" value={'$'+usd(u?.estimated_cost_microusd??0)} note="Local rates, not invoice"/>
 </div>
 <Panel title="Trace lookup" description="Inspect spans by trace ID or run ID. Event payloads are encrypted at rest and sensitive values are not rendered here.">
  <div className="cc-actions"><select value={mode} onChange={e=>setMode(e.target.value)}><option value="run">Run ID</option><option value="trace">Trace ID</option></select><input value={query} onChange={e=>setQuery(e.target.value)} placeholder="Enter ID"/><button className="cc-btn" onClick={search}>Load trace</button></div>
  {!(p.traces??[]).length?<Empty>No trace spans loaded.</Empty>:<div className="cc-table"><table><thead><tr><th>Trace / span</th><th>Kind</th><th>Status</th><th>Agent / workflow</th><th>Provider / model</th><th>Tokens</th><th>Cost</th><th>ms</th></tr></thead><tbody>{(p.traces??[]).map(t=><tr key={t.trace_id+t.span_id}><td className="font-mono text-xs">{t.trace_id.slice(0,10)} · {t.span_id.slice(0,8)}{t.parent_span_id?` ← ${t.parent_span_id.slice(0,8)}`:''}</td><td>{t.kind} {t.name?`· ${t.name}`:''}</td><td><Status value={t.status}/></td><td>{t.agent_id||'—'} {t.workflow_id?`/ ${t.workflow_id}`:''}</td><td>{t.provider||'—'} {t.model?`/ ${t.model}`:''}</td><td>{t.input_tokens} in / {t.output_tokens} out</td><td>{usd(t.cost_microusd)} {t.cost_reported?'reported':'est.'}</td><td>{t.duration_ms}</td></tr>)}</tbody></table></div>}
 </Panel>
 <Panel title="Usage and cost by provider/model · 7 days" description="Provider-reported cost is kept separate from locally estimated cost. Estimated values are not invoices.">
  {!(u?.rows??[]).length?<Empty>No traced provider usage.</Empty>:<div className="cc-table"><table><thead><tr><th>Provider / model</th><th>Calls</th><th>Tokens</th><th>Reported USD</th><th>Estimated USD</th><th>Errors</th><th>Avg ms</th></tr></thead><tbody>{(u?.rows??[]).map(row=><tr key={row.provider+row.model}><td>{row.provider||'—'} / {row.model||'—'}</td><td>{row.calls}</td><td>{row.input_tokens} / {row.output_tokens} / {row.cached_tokens} / {row.embedding_tokens}</td><td>{usd(row.reported_cost_microusd)}</td><td>{usd(row.estimated_cost_microusd)}</td><td>{row.errors}</td><td>{Math.round(row.average_latency_ms)}</td></tr>)}</tbody></table></div>}
 </Panel>
 <div className="cc-grid">
  <Panel title="Agent performance · 7 days">{!(p.agents??[]).length?<Empty>No agent spans.</Empty>:<div className="cc-table"><table><thead><tr><th>Agent</th><th>Calls</th><th>Errors</th><th>P95 ms</th><th>Cost</th></tr></thead><tbody>{(p.agents??[]).map(row=><tr key={row.key}><td>{row.key||'—'}</td><td>{row.calls}</td><td>{row.errors}</td><td>{Math.round(row.p95_latency_ms)}</td><td>{usd(row.cost_microusd)}</td></tr>)}</tbody></table></div>}</Panel>
  <Panel title="Workflow performance · 7 days">{!(p.workflows??[]).length?<Empty>No workflow spans.</Empty>:<div className="cc-table"><table><thead><tr><th>Workflow</th><th>Calls</th><th>Errors</th><th>P95 ms</th><th>Cost</th></tr></thead><tbody>{(p.workflows??[]).map(row=><tr key={row.key}><td>{row.key||'—'}</td><td>{row.calls}</td><td>{row.errors}</td><td>{Math.round(row.p95_latency_ms)}</td><td>{usd(row.cost_microusd)}</td></tr>)}</tbody></table></div>}</Panel>
 </div>
 <Panel title="Process resource snapshot" description="Lightweight runtime statistics for this process only; cluster-wide resource metrics belong to external monitoring.">{r?<div className="cc-grid-4"><Metric label="Goroutines" value={r.goroutines} note={`${r.cpu_count} CPUs`}/><Metric label="Heap alloc" value={bytes(r.heap_alloc_bytes)} note={`Heap sys ${bytes(r.heap_sys_bytes)}`}/><Metric label="Stack in use" value={bytes(r.stack_inuse_bytes)} note={`Sys ${bytes(r.sys_bytes)}`}/><Metric label="GC cycles" value={r.num_gc} note={new Date(r.captured_at).toLocaleString()}/></div>:<Empty>No snapshot.</Empty>}</Panel>
 <Panel title="Audit log" description="Append-only, workspace-scoped record of sensitive configuration and operational actions.">
  {!(p.audit??[]).length?<Empty>No audit events recorded yet.</Empty>:<div className="cc-table"><table><thead><tr><th>When</th><th>Actor</th><th>Action</th><th>Resource</th><th>Outcome</th><th>Details</th></tr></thead><tbody>{(p.audit??[]).map(a=><tr key={a.id}><td>{new Date(a.created_at).toLocaleString()}</td><td>{a.actor}</td><td>{a.action}</td><td>{a.resource_type} {a.resource_id?`· ${a.resource_id}`:''}</td><td><Status value={a.outcome}/></td><td className="font-mono text-xs">{JSON.stringify(a.details??{})}</td></tr>)}</tbody></table></div>}
 </Panel>
 </Workspace>;
}
