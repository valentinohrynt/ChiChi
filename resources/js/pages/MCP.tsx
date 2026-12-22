import { Head, router } from '@inertiajs/react';
import { useState } from 'react';
import { Workspace, PageHead, Panel, Empty, Status } from '../components/Workspace';
type Token={id:string;workspace:string;label:string;tools:string[];enabled:boolean;expires_at?:string;last_used_at?:string;created_at:string};
type Props={role:string;enabled?:boolean;tokens?:Token[];available_tools?:string[];endpoint?:string};
function csrfHeaders(){const cookie=document.cookie.split('; ').find(x=>x.startsWith('XSRF-TOKEN='));return {'Content-Type':'application/json','Accept':'application/json','X-XSRF-TOKEN':decodeURIComponent(cookie?.slice(11)??'')};}
export default function MCP(p:Props){
 const enabled=p.enabled!==false;
 const [label,setLabel]=useState(''),[tools,setTools]=useState<string[]>(p.available_tools??[]),[expires,setExpires]=useState(''),[rawToken,setRawToken]=useState(''),[error,setError]=useState(''),[busy,setBusy]=useState(false);
 async function create(){setError('');setBusy(true);try{const res=await fetch('/admin/mcp',{method:'POST',credentials:'same-origin',headers:csrfHeaders(),body:JSON.stringify({action:'create',label,tools,expires:expires?new Date(expires).toISOString():null})});const v=await res.json();if(!res.ok)throw Error(v.error??'Unable to create token');setRawToken(v.token);setLabel('');setExpires('');router.reload({only:['tokens']})}catch(e){setError(e instanceof Error?e.message:'Unable to create token')}finally{setBusy(false)}}
 async function revoke(id:string){if(!window.confirm('Revoke this MCP token immediately?'))return;setError('');try{const res=await fetch('/admin/mcp',{method:'POST',credentials:'same-origin',headers:csrfHeaders(),body:JSON.stringify({action:'revoke',id})});const v=await res.json();if(!res.ok)throw Error(v.error??'Unable to revoke token');router.reload({only:['tokens']})}catch(e){setError(e instanceof Error?e.message:'Unable to revoke token')}}
 if(!enabled)return <Workspace role={p.role} section="mcp"><Head title="ChiChi · MCP server"/><PageHead title="MCP server" description="Expose a token-scoped, read-only subset of ChiChi capabilities to external MCP clients."/><Panel title="MCP server is disabled"><p>Set <code>CHICHI_MCP_SERVER_ENABLED=true</code> after sandbox acceptance.</p></Panel></Workspace>;
 return <Workspace role={p.role} section="mcp"><Head title="ChiChi · MCP server"/>
 <PageHead title="MCP server" description="Read-only MCP over HTTP JSON-RPC. Tokens are hashed at rest, scoped to this workspace and an explicit tool allowlist, and rate limited."/>
 {error&&<p role="alert" className="cc-notice error">{error}</p>}
 <Panel title="Server endpoint" description="External clients authenticate with Authorization: Bearer <token>. Only read-only tools are exposed; administrative and mutating capabilities are not available."><p className="font-mono">POST {p.endpoint??'/api/mcp'}</p><p>Protocol versions: 2025-11-25 and 2026-07-28. Available tool allowlist: {(p.available_tools??[]).join(', ')}.</p></Panel>
 <Panel title="Create access token" description="The raw token is shown once after creation and never stored in plaintext.">
  <div className="cc-grid"><label className="cc-field">Label<input value={label} maxLength={100} onChange={e=>setLabel(e.target.value)} placeholder="Reporting assistant"/></label><label className="cc-field">Expires (optional)<input type="datetime-local" value={expires} onChange={e=>setExpires(e.target.value)}/></label></div>
  <div className="cc-grid">{(p.available_tools??[]).map(tool=><label key={tool} className="flex gap-2 items-center"><input type="checkbox" checked={tools.includes(tool)} onChange={e=>setTools(e.target.checked?[...tools,tool]:tools.filter(x=>x!==tool))}/>{tool}</label>)}</div>
  <div className="cc-actions"><button className="cc-btn" disabled={busy||!label.trim()||tools.length===0} onClick={()=>void create()}>{busy?'Creating…':'Create token'}</button></div>
  {rawToken&&<div className="cc-notice" role="status"><strong>Copy this token now — it will not be shown again:</strong><pre className="whitespace-pre-wrap break-all">{rawToken}</pre><button className="cc-btn secondary" onClick={()=>{void navigator.clipboard.writeText(rawToken);setRawToken('')}}>Copy & hide</button></div>}
 </Panel>
 <Panel title="Tokens">{!(p.tokens??[]).length?<Empty>No MCP tokens created.</Empty>:<div className="cc-table"><table><thead><tr><th>Label / ID</th><th>Tools</th><th>Status</th><th>Expires</th><th>Last used</th><th/></tr></thead><tbody>{(p.tokens??[]).map(t=><tr key={t.id}><td><strong>{t.label}</strong><p className="cc-hint font-mono">{t.id}</p></td><td>{t.tools.join(', ')}</td><td><Status value={t.enabled?'enabled':'disabled'}/></td><td>{t.expires_at?new Date(t.expires_at).toLocaleString():'never'}</td><td>{t.last_used_at?new Date(t.last_used_at).toLocaleString():'never'}</td><td>{t.enabled&&<button className="cc-btn secondary" onClick={()=>void revoke(t.id)}>Revoke</button>}</td></tr>)}</tbody></table></div>}</Panel>
 </Workspace>;
}
