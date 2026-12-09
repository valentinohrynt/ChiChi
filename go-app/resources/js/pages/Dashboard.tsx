import { Head, useForm } from '@inertiajs/react';
type State = {status:string; total:number};
type Gateway = {id:string; type:string; enabled:boolean};
type Row = {id:number;gateway:string;scope:string;status:string;created_at:string};
type Offering = {sku:string;name:string;kind:string;category:string;description:string;price_minor:number|null;currency:string;stock:number|null};
type Knowledge = {title:string;body:string};
type Settings = {provider:string;model:string;business:string;has_key:boolean;revision:string};
interface Props {live:boolean;config_invalid:boolean;counts:State[];gateways:Gateway[];rows:Row[];offerings:Offering[];knowledge:Knowledge[];settings:Settings}
const panel="rounded-2xl border border-neutral-200 bg-white p-5";
const input="w-full rounded-lg border border-neutral-300 px-3 py-2 text-sm";
const button="rounded-lg bg-neutral-900 px-4 py-2 text-sm font-medium text-white disabled:opacity-40";
export default function Dashboard({live,config_invalid,counts,gateways,rows,offerings,knowledge,settings}:Props){
 const form=useForm({provider:settings.provider,model:settings.model,key:'',business:settings.business,revision:settings.revision});
 return <main className="mx-auto max-w-6xl px-5 py-8"><Head title="ChiChi — Workspace"/>
 <header className="flex flex-wrap items-center justify-between gap-4 border-b border-neutral-200 pb-5"><div className="flex items-center gap-3"><img src="/brand/chichi-icon.svg" alt="ChiChi" width={52} height={52} className="rounded-[23%]"/><div className="font-semibold">ChiChi<p className="text-xs font-normal text-neutral-500">Laravel Go workspace</p></div></div><span className="rounded-full bg-neutral-200 px-3 py-1 text-xs">{live?'Sandbox text enabled':'Messaging disabled'}</span></header>
 <nav className="my-4 flex flex-wrap gap-4 text-sm">{['Overview','Inbox','Catalog','Knowledge','Settings'].map((n)=><a key={n} href={'#'+n.toLowerCase()}>{n}</a>)}</nav>
 <h1 id="overview" className="my-6 text-3xl font-semibold tracking-tight">Operations</h1>
 <p className="mb-5 text-sm text-neutral-600">Migration preview. Text-only sandbox; not a production replacement. {config_invalid?'Gateway configuration is invalid.':''}</p>
 <div className="grid grid-cols-2 gap-3 md:grid-cols-4">{(counts??[]).map(c=><div key={c.status} className={panel}><p className="text-xs text-neutral-500">{c.status}</p><p className="mt-2 text-3xl font-semibold">{c.total}</p></div>)}</div>
 <section className={panel+' mt-4'}><h2 className="font-semibold">Gateway connections</h2>{(gateways??[]).map(g=><div key={g.id} className="flex justify-between border-b border-neutral-100 py-3 text-sm"><span>{g.id} · {g.type}</span><span>{g.enabled?'Configured':'Disabled'} — text only</span></div>)}{!gateways?.length&&<p className="mt-3 text-sm text-neutral-500">No gateway configured.</p>}</section>
 <section id="inbox" className={panel+' mt-4 overflow-auto'}><h2 className="font-semibold">Unified inbox</h2><table className="mt-3 w-full text-left text-sm"><thead><tr className="border-b border-neutral-200"><th className="p-2">Message</th><th>Gateway</th><th>State</th><th>Created</th></tr></thead><tbody>{(rows??[]).map(m=><tr key={m.id} className="border-b border-neutral-100"><td className="p-2"><a className="underline" href={'/admin/messages/'+m.id}>#{m.id}</a> · {m.scope}</td><td>{m.gateway}</td><td>{m.status}</td><td>{new Date(m.created_at).toLocaleString()}</td></tr>)}</tbody></table>{!rows?.length&&<p className="mt-3 text-sm text-neutral-500">No messages yet.</p>}</section>
 <section id="catalog" className={panel+' mt-4'}><h2 className="font-semibold">Published catalog</h2>{(offerings??[]).map(o=><article key={o.sku} className="border-b border-neutral-100 py-3"><div className="flex flex-wrap justify-between gap-2 text-sm"><strong>{o.name}</strong><span>{o.price_minor===null?'Quote only':o.currency+' '+(o.price_minor/100).toFixed(2)}</span></div><p className="text-xs text-neutral-500">{o.sku} · {o.category} · {o.kind} · Stock: {o.stock??'unspecified'}</p></article>)}{!offerings?.length&&<p className="mt-3 text-sm text-neutral-500">No published offerings. Import an approved catalog using the CLI.</p>}</section>
 <section id="knowledge" className={panel+' mt-4'}><h2 className="font-semibold">Published knowledge</h2>{(knowledge??[]).map((k,i)=><article key={i} className="border-b border-neutral-100 py-3"><strong className="text-sm">{k.title}</strong><p className="mt-1 whitespace-pre-wrap text-sm text-neutral-600">{k.body}</p></article>)}{!knowledge?.length&&<p className="mt-3 text-sm text-neutral-500">No published entries.</p>}</section>
 <section id="settings" className={panel+' mt-4'}><h2 className="font-semibold">AI settings</h2><form className="mt-4 grid gap-3 md:grid-cols-2" onSubmit={e=>{e.preventDefault();form.post('/admin/settings',{onSuccess:()=>form.reset('key')});}}>
 <label className="text-sm">Business name<input className={input} value={form.data.business} onChange={e=>form.setData('business',e.target.value)} required/></label>
 <label className="text-sm">Provider<select className={input} value={form.data.provider} onChange={e=>form.setData('provider',e.target.value)}>{['openrouter','openai','gemini'].map(p=><option key={p}>{p}</option>)}</select></label>
 <label className="text-sm">Model ID<input className={input} value={form.data.model} onChange={e=>form.setData('model',e.target.value)} required/></label>
 <label className="text-sm">API key<input className={input} type="password" autoComplete="new-password" value={form.data.key} placeholder={settings.has_key?'Leave blank to retain same provider key':'Enter a new key'} onChange={e=>form.setData('key',e.target.value)}/></label>
 <div><button className={button} disabled={form.processing}>Save settings</button></div></form></section>
 </main>;
}
