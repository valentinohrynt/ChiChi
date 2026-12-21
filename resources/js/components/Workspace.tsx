import { Link } from '@inertiajs/react';
import { useState, type ReactNode } from 'react';

const groups=[
 {label:'Workspace',items:[['overview','Overview','grid'],['conversations','Conversations','chat'],['crm','Contacts & CRM','building'],['workspaces','Workspaces','layers']]},
 {label:'Data & catalog',items:[['databases','Database connections','layers'],['catalog','Products & services','box'],['indexing','AI indexing','layers'],['knowledge','Knowledge base','book'],['retrieval','Retrieval & sources','layers'],['booking','Booking & reservations','book']]},
 {label:'Chatbot & channels',items:[['agents','AI Agent Studio','sliders'],['providers','Providers & routing','link'],['workflows','Workflow Studio','layers'],['audio','Voice & audio','activity'],['tools','Custom tools','link'],['mcp','MCP server','link'],['plugins','Plugin catalog','box'],['automation','Automation','layers'],['campaigns','Consent campaigns','send'],['behavior','Bot behavior','sliders'],['gateways','Gateway connections','link'],['social','Social operations','send']]},
 {label:'Operations',items:[['monitoring','System monitoring','activity'],['observability','Observability & audit','activity'],['evaluations','Evaluation & quality','chart'],['payments','Payments','chart'],['usage','AI usage','chart'],['analytics','Analytics','chart'],['finance','Billing & revenue','chart']]},
 {label:'Settings',items:[['company','Business profile','building'],['security','Access & security','shield'],['configuration','System configuration','settings']]}
];
export const titles=Object.fromEntries(groups.flatMap(g=>g.items.map(i=>[i[0],i[1]])));
const paths:Record<string,string>={grid:'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',chat:'M4 4h16v13H9l-5 4z M8 9h8 M8 13h5',box:'M3 7l9-4 9 4v10l-9 4-9-4z M3 7l9 4 9-4 M12 11v10',layers:'M3 7l9-4 9 4-9 4z M3 12l9 4 9-4 M3 17l9 4 9-4',book:'M4 4h12a3 3 0 0 1 3 3v13H7a3 3 0 0 1-3-3z M7 4v16 M10 9h6 M10 13h6',sliders:'M4 6h16 M4 12h16 M4 18h16 M8 3v6 M16 9v6 M10 15v6',link:'M9 15l6-6 M8 12l-2 2a4 4 0 0 0 6 6l3-3 M9 7l3-3a4 4 0 0 1 6 6l-2 2',send:'M3 4l18 8-18 8 4-8z M7 12h14',activity:'M2 12h5l3-8 4 16 3-8h5',chart:'M4 4v16h16 M8 16v-4 M12 16V8 M16 16v-7',building:'M4 21V3h12v18 M16 9h4v12 M8 7h4 M8 11h4 M8 15h4 M2 21h20',shield:'M12 3l8 3v6c0 5-8 9-8 9s-8-4-8-9V6z M8 12l3 3 5-6',settings:'M4 7h16 M4 17h16 M9 4v6 M15 14v6',search:'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14z M16 16l4 4',plus:'M12 5v14 M5 12h14',bell:'M6 17V10a6 6 0 0 1 12 0v7l2 1H4z M10 21h4',panel:'M3 4h18v16H3z M9 4v16',arrow:'M5 12h14 M13 6l6 6-6 6'};
export function Glyph({name}:{name:string}){return <svg className="cc-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.65" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={paths[name]??paths.grid}/></svg>}
export function allowsSection(role:string,section:string){
 if(role==='admin')return true;
 if(section==='overview')return true;
 if(role==='catalog')return ['catalog','knowledge','indexing','retrieval'].includes(section);
 if(role==='publisher')return section==='social';
 return ['viewer','support'].includes(role)&&['conversations','monitoring','usage','crm','analytics'].includes(section);
}
export function hrefFor(section:string){return ['tools','crm','automation','analytics','workspaces','finance','campaigns','plugins','workflows','providers','observability','evaluations','mcp','audio','payments','booking','retrieval'].includes(section)?'/admin/'+section:section==='agents'?'/admin/agents':section==='databases'?'/admin/databases':section==='social'?'/admin/social':section==='overview'?'/admin':'/admin?section='+section}
export function Workspace({role,section,children,business='ChiChi workspace',gateways=[]}:{role:string;section:string;children:ReactNode;business?:string;gateways?:string[]}){
 const [menu,setMenu]=useState(false);
 const can=(k:string)=>allowsSection(role,k);
 const link=(key:string,icon:string,cls:string,label?:string)=>can(key)&&<Link key={key} href={hrefFor(key)} className={cls+(section===key?' cc-active':'')} aria-current={section===key?'page':undefined} aria-label={label?undefined:titles[key]} title={titles[key]}><Glyph name={icon}/>{label}</Link>;
 return <div className="cc-shell" onKeyDown={e=>{if(e.key==='Escape')setMenu(false)}}><a className="cc-skip" href="#cc-content">Skip navigation</a>
 {menu&&<button aria-label="Close navigation" className="cc-overlay" onClick={()=>setMenu(false)}/>}
 <aside className={'cc-sidebar'+(menu?' cc-open':'')} id="cc-sidebar"><Link href="/admin" className="cc-brand"><img src="/brand/chichi-icon.svg" alt="" width="36" height="36"/><div><strong>ChiChi</strong><small>{business||'Workspace'}</small></div></Link>
 <nav aria-label="All sections">{groups.map(g=>{const items=g.items.filter(([k])=>can(k));return items.length>0&&<div className="cc-nav-group" key={g.label}><div className="cc-nav-label">{g.label}</div>{items.map(([k,l,i])=>link(k,i,'cc-nav-link',l))}</div>})}</nav></aside>
 <div className="cc-rail"><Link href="/admin" className="cc-logo" aria-label="ChiChi home"><img src="/brand/chichi-icon.svg" alt="" width="24" height="24"/></Link>
 <div className="cc-rail-mid">{[['overview','grid'],['conversations','chat'],['agents','sliders'],['catalog','box'],['analytics','chart']].map(([k,i])=>link(k,i,'cc-round'))}<button className="cc-round" aria-label="All sections" title="All sections" aria-expanded={menu} aria-controls="cc-sidebar" onClick={()=>setMenu(true)}><Glyph name="layers"/></button></div>
 {link('configuration','settings','cc-round')}</div>
 <div className="cc-main"><header className="cc-topbar">{link('overview','grid','cc-tab','Dashboard')}{link('conversations','chat','cc-tab','Conversations')}{link('crm','building','cc-tab','Contacts')}<button className="cc-round" aria-label="Find a section" onClick={()=>setMenu(true)}><Glyph name="search"/></button>
 <div className="cc-avatars">{gateways.slice(0,3).map(g=><span key={g} title={g}>{g.slice(0,2).toUpperCase()}</span>)}{gateways.length>3&&<span>{gateways.length-3}+</span>}</div>
 {link('gateways','plus','cc-tab','Add gateway')}<span className="cc-me" title={role}>{role.slice(0,1).toUpperCase()}</span>{link('monitoring','bell','cc-round')}</header>
 <main id="cc-content" className="cc-content" tabIndex={-1}>{children}</main></div></div>
}
export function PageHead({title,description,children}:{title:string;description:string;children?:ReactNode}){return <div className="cc-page-head"><div><h1>{title}</h1><p>{description}</p></div>{children}</div>}
export function Panel({title,description,children}:{title:string;description?:string;children:ReactNode}){return <section className="cc-card"><h2>{title}</h2>{description&&<p className="cc-hint">{description}</p>}{children}</section>}
export function Empty({children}:{children:ReactNode}){return <div className="cc-empty">{children}</div>}
export function Status({value}:{value:string}){const tone=['sent','confirmed','enabled','published','success'].includes(value)?'good':['failed','delivery_rejected','unknown','delivery_unknown','invalid'].includes(value)?'bad':['pending','ready','sending','human_pending','queued'].includes(value)?'wait':'';return <span className={'cc-pill '+tone}>{value.replaceAll('_',' ')}</span>}
export function Metric({label,value,note,progress}:{label:string;value:string|number;note:string;progress?:number}){return <div className="cc-stat"><span>{label}</span><strong>{value}</strong>{progress!==undefined&&<div className="cc-meter" role="progressbar" aria-label={label} aria-valuenow={Math.round(progress)} aria-valuemin={0} aria-valuemax={100}><i style={{width:Math.max(0,Math.min(100,progress))+'%'}}/></div>}<small>{note}</small></div>}
