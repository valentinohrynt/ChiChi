import { Link, router } from '@inertiajs/react';
import { useState, type CSSProperties } from 'react';
import { BrandLogo } from './Brand';
import { Glyph, allowsSection, titles, hrefFor } from './Workspace';
type Row={id:number;gateway:string;scope:string;status:string;created_at:string};
type Props={role:string;rows:Row[];gateways:{id:string;enabled:boolean}[];published:number;catalog:number;indexed:number;knowledge:number};
const day=(d:Date)=>d.toLocaleDateString('en-CA');
const tone=(s:string)=>['sent','confirmed'].includes(s)?'green':['failed','delivery_rejected','unknown','delivery_unknown','invalid'].includes(s)?'red':['pending','ready','manual_ready','sending','queued','human_pending'].includes(s)?'blue':'purple';
const label={green:'Sent',red:'Failed',blue:'Pending',purple:'Other'};
export default function Overview(p:Props){
 const today=day(new Date()),[anchor,setAnchor]=useState(today),[status,setStatus]=useState('all'),[query,setQuery]=useState('');
 const can=(k:string)=>allowsSection(p.role,k),talk=can('conversations');
 const start=new Date(anchor+'T12:00');start.setDate(start.getDate()-((start.getDay()+6)%7)-7);
 const days=Array.from({length:17},(_,i)=>{const d=new Date(start);d.setDate(d.getDate()+i);return d});
 const names=[...new Set([...p.gateways.map(g=>g.id),...p.rows.map(r=>r.gateway)])];
 const bars=(name:string)=>{const out:{from:number;span:number;t:keyof typeof label;n:number}[]=[];days.forEach((d,i)=>{const list=p.rows.filter(r=>r.gateway===name&&day(new Date(r.created_at))===day(d)&&(status==='all'||tone(r.status)===status));if(!list.length)return;const t=(['red','blue','purple','green'] as const).find(x=>list.some(r=>tone(r.status)===x))!,last=out[out.length-1];if(last&&last.t===t&&last.from+last.span===i){last.span++;last.n+=list.length}else out.push({from:i,span:1,t,n:list.length})});return out};
 const all=(href:string)=><Link className="cc-chip" href={href}>↗ View all</Link>;
 const found=Object.keys(titles).filter(k=>can(k)&&query&&titles[k].toLowerCase().includes(query.toLowerCase()));
 return <div className="ov">
 {talk&&<section className="ov-panel ov-wide"><div className="ov-head"><h1>Message activity</h1><input type="date" aria-label="Date" className="cc-chip" value={anchor} onChange={e=>setAnchor(e.target.value||today)}/><select aria-label="Filter by status" className="cc-chip" value={status} onChange={e=>setStatus(e.target.value)}><option value="all">Filter</option>{Object.entries(label).map(([v,l])=><option key={v} value={v}>{l}</option>)}</select>{all(hrefFor('conversations'))}</div>
 <div className="ov-scroll"><div className="ov-line"><span>Gateways</span><div className="ov-days">{days.map(d=><div key={day(d)} className={'ov-date'+(d.getDay()%6===0?' off':'')+(day(d)===today?' now':'')}>{d.toLocaleDateString('en',{weekday:'short'})}<b>{d.getDate()}</b></div>)}</div></div>
 {names.map(n=><div className="ov-line" key={n}><div className="ov-who"><i>{n.slice(0,2).toUpperCase()}</i><div><strong>{n}</strong><small>{p.gateways.find(g=>g.id===n)?.enabled?'Enabled':'Disabled'}</small></div></div><div className="ov-days">{days.map((d,i)=><div key={i} style={{gridColumn:i+1}} className={'ov-cell'+(d.getDay()%6===0?' off':'')+(day(d)===today?' now':'')}/>)}{bars(n).map(b=><Link key={b.from} href={hrefFor('conversations')} className={'ov-bar '+b.t} style={{gridColumn:`${b.from+1} / span ${b.span}`} as CSSProperties} title={`${b.n} ${label[b.t]}`}><span>{label[b.t]}</span><em>{b.n}</em></Link>)}</div></div>)}
 {!names.length&&<p className="cc-empty">No gateways yet. Add one to see message activity.</p>}</div></section>}
 {talk&&<section className="ov-panel"><div className="ov-head"><h2>Recent messages</h2>{all(hrefFor('conversations'))}</div><div className="ov-list">{p.rows.slice(0,6).map((r,i)=><Link key={r.id} href={'/admin/messages/'+r.id} className={'ov-event'+(i?'':' first')}><strong>•••• {r.scope}</strong><p>{r.gateway} · {r.status.replaceAll('_',' ')}</p><span>{new Date(r.created_at).toLocaleTimeString([],{hour:'2-digit',minute:'2-digit'})}</span><span>{new Date(r.created_at).toLocaleDateString('en',{month:'short',day:'numeric'})}</span></Link>)}{!p.rows.length&&<p className="cc-empty">No messages yet.</p>}</div></section>}
 <section className="ov-panel"><div className="ov-head"><h2>Setup</h2>{can('catalog')&&all(hrefFor('catalog'))}</div><div className="ov-tiles">{([['catalog','box','Catalog',p.published+'/'+p.catalog+' published'],['indexing','layers','Indexing',p.indexed+' indexed'],['knowledge','book','Knowledge',p.knowledge+' entries'],['gateways','link','Gateways',p.gateways.filter(g=>g.enabled).length+'/'+p.gateways.length+' enabled']]).filter(t=>can(t[0])).map(([k,i,t,v])=><Link key={k} href={hrefFor(k)} className="ov-tile"><i><Glyph name={i}/></i><strong>{t}</strong><span>{v}</span></Link>)}</div></section>
 <section className="ov-panel ov-ask"><BrandLogo variant="symbol" decorative className="ov-orb"/><h2>Welcome back<br/>Where do you want to go?</h2><div className="ov-chips">{[['agents','Agents'],['analytics','Get reports'],['security','Manage users']].filter(c=>can(c[0])).map(([k,l])=><Link key={k} className="cc-chip" href={hrefFor(k)}>{l}</Link>)}</div>
 <form className="ov-input" onSubmit={e=>{e.preventDefault();if(found[0])router.visit(hrefFor(found[0]))}}><input aria-label="Find a section" placeholder="Search sections" value={query} onChange={e=>setQuery(e.target.value)}/><button aria-label="Go"><Glyph name="send"/></button><div className="ov-chips">{found.slice(0,4).map(k=><Link key={k} className="cc-chip" href={hrefFor(k)}>{titles[k]}</Link>)}</div></form></section>
 </div>
}
