import { Head } from '@inertiajs/react';
import { useState } from 'react';
import { Workspace, PageHead, Panel, Empty, Status } from '../components/Workspace';

type Payment={id:string;provider:string;provider_ref:string;url:string;reference:string;amount_minor:number;currency:string;status:string;payment_status?:string;created_at:string};
type Refund={id:string;provider:string;provider_ref:string;payment_ref:string;amount_minor:number;currency:string;status:string;created_at:string};
type Props={role:string;enabled?:boolean;configured?:boolean;config_error?:string;webhook_configured?:boolean;payments?:Payment[];refunds?:Refund[]};
const csrfHeaders=()=>{const cookie=document.cookie.split('; ').find(x=>x.startsWith('XSRF-TOKEN='));return {'Content-Type':'application/json','Accept':'application/json','X-Requested-With':'XMLHttpRequest','X-XSRF-TOKEN':decodeURIComponent(cookie?.slice(11)??'')}};
const randomKey=()=>typeof crypto.randomUUID==='function'?crypto.randomUUID():'pay-'+Date.now().toString(36)+'-'+Math.random().toString(36).slice(2);
const money=(minor:number,currency:string)=>{try{return new Intl.NumberFormat(undefined,{style:'currency',currency:currency||'IDR'}).format(minor/100)}catch{return currency+' '+(minor/100).toFixed(2)}};

export default function Payments(p:Props){
 const enabled=p.enabled!==false;
 const [reference,setReference]=useState(''),[amount,setAmount]=useState(''),[currency,setCurrency]=useState('IDR'),[description,setDescription]=useState('');
 const [successURL,setSuccessURL]=useState(()=>typeof window!=='undefined'?window.location.origin+'/admin/payments':''),[cancelURL,setCancelURL]=useState(()=>typeof window!=='undefined'?window.location.origin+'/admin/payments':'');
 const [idempotency,setIdempotency]=useState(randomKey);
 const [busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState(''),[created,setCreated]=useState<Payment|null>(null),[version,setVersion]=useState(0);
 async function post(body:Record<string,unknown>){
  setBusy(true);setError('');setNotice('');
  try{const res=await fetch('/admin/payments/action',{method:'POST',credentials:'same-origin',headers:csrfHeaders(),body:JSON.stringify(body)});const v=await res.json();if(!res.ok&&!v.link&&!v.refund)throw new Error(v.error??'Payment action failed');await Promise.resolve();window.location.reload();return v}
  catch(e){setError(e instanceof Error?e.message:'Payment action failed');return null}finally{setBusy(false)}
 }
 async function createLink(){
  const minor=Number(amount);if(!reference.trim()||!Number.isInteger(minor)||minor<=0||!description.trim()){setError('Reference, positive amount in minor units, and description are required.');return}
  setBusy(true);setError('');setNotice('');
  try{const res=await fetch('/admin/payments/action',{method:'POST',credentials:'same-origin',headers:csrfHeaders(),body:JSON.stringify({action:'create',reference,amount_minor:minor,currency,description,success_url:successURL,cancel_url:cancelURL,idempotency_key:idempotency})});const v=await res.json();if(!res.ok)throw new Error(v.error??'Payment link creation failed');setCreated(v.link as Payment);setNotice('Payment link created by the provider. A redirect or browser return is not payment confirmation.');setIdempotency(randomKey())}
  catch(e){setError(e instanceof Error?e.message:'Payment link creation failed')}finally{setBusy(false)}
 }
 async function sync(providerRef:string){setBusy(true);setError('');setNotice('');try{const res=await fetch('/admin/payments/action',{method:'POST',credentials:'same-origin',headers:csrfHeaders(),body:JSON.stringify({action:'sync',provider_ref:providerRef})});const v=await res.json();if(!res.ok)throw new Error(v.error??'Payment sync failed');setNotice(`Provider state: ${v.link?.status??v.state?.status??'updated'}`);setVersion(v=>v+1)}catch(e){setError(e instanceof Error?e.message:'Payment sync failed')}finally{setBusy(false)}}
 async function refund(payment:Payment){
  const confirmation=window.prompt('Refunds are irreversible external money movements. Type REFUND to continue.');if(confirmation!=='REFUND')return;
  const raw=window.prompt('Refund amount in minor units (blank = full remaining amount):','');const reason=window.prompt('Refund reason:','Customer request')??'';if(reason.length>200){setError('Refund reason must be 200 characters or fewer.');return}
  const amountMinor=raw&&raw.trim()!==''?Number(raw):0;if(!Number.isInteger(amountMinor)||amountMinor<0){setError('Invalid refund amount.');return}
  await post({action:'refund',provider_ref:payment.provider_ref,refund_amount_minor:amountMinor,reason,confirmation,idempotency_key:randomKey()});
  setVersion(v=>v+1);
 }
 if(!enabled)return <Workspace role={p.role} section="payments"><Head title="ChiChi · Payments"/><PageHead title="Payments" description="Provider-verified payment links, status synchronization and refunds."/><Panel title="Payments are disabled"><p>Set <code>CHICHI_PAYMENT_ENABLED=true</code>, configure Stripe API credentials and webhook secret, then perform sandbox acceptance before enabling live payments.</p></Panel></Workspace>;
 const payments=p.payments??[],refunds=p.refunds??[];
 return <Workspace role={p.role} section="payments"><Head title="ChiChi · Payments"/><PageHead title="Payments" description="Create provider checkout links, verify state via provider API/webhooks, and refund verified paid payments. Browser redirects are never treated as payment proof."/>
  {error&&<p role="alert" className="cc-notice error">{error}</p>}{notice&&<p role="status" className="cc-notice">{notice}</p>}
  <Panel title="Provider configuration" description="Only provider-verified state is displayed. The Stripe webhook endpoint verifies signatures and tolerates bounded clock skew.">
   {!p.configured?<Empty>Stripe API credentials are not configured. {p.config_error??'Set CHICHI_STRIPE_API_KEY (and optional CHICHI_STRIPE_BASE_URL).'}</Empty>:<p role="status">Stripe provider is configured for server-side API calls.</p>}
   <p className="cc-hint">Webhook endpoint: <code>/api/payments/stripe/webhook</code> · webhook secret: {p.webhook_configured?'configured':'not configured'}. Refunds require provider-verified paid state and an idempotency key.</p>
  </Panel>
  <Panel title="Create payment link" description={p.configured?'Calls the configured payment provider and stores an idempotent record. No payment is marked paid until verified.':'Provider configuration is required before links can be created.'}>
   {!p.configured?<Empty>Configure the payment provider first.</Empty>:<>
    <div className="cc-grid">
     <label className="cc-field">Order/reference ID<input value={reference} maxLength={128} onChange={e=>setReference(e.target.value)}/></label>
     <label className="cc-field">Amount (minor units)<input type="number" min={1} value={amount} onChange={e=>setAmount(e.target.value)}/></label>
     <label className="cc-field">Currency<input value={currency} maxLength={3} onChange={e=>setCurrency(e.target.value)}/></label>
     <label className="cc-field">Idempotency key<input value={idempotency} maxLength={128} onChange={e=>setIdempotency(e.target.value)}/></label>
    </div>
    <label className="cc-field">Description<input value={description} maxLength={500} onChange={e=>setDescription(e.target.value)}/></label>
    <div className="cc-grid"><label className="cc-field">Success URL<input value={successURL} onChange={e=>setSuccessURL(e.target.value)}/></label><label className="cc-field">Cancel URL<input value={cancelURL} onChange={e=>setCancelURL(e.target.value)}/></label></div>
    <div className="cc-actions"><button className="cc-btn" disabled={busy} onClick={()=>void createLink()}>{busy?'Creating…':'Create payment link'}</button><button className="cc-btn secondary" disabled={busy} onClick={()=>setIdempotency(randomKey())}>New idempotency key</button></div>
    {created&&<div className="cc-card"><p role="status">Link {created.id} · {money(created.amount_minor,created.currency)} · status {created.status}</p><p><a href={created.url} target="_blank" rel="noreferrer">{created.url}</a></p><p className="cc-hint">This link alone is not proof of payment. Use Sync state to verify with the provider or wait for the signed webhook.</p></div>}
   </>}
  </Panel>
  <Panel title="Payment links" description="Provider-reported state is updated through signed webhooks or direct provider status checks.">
   {payments.length===0?<Empty>No payment links recorded.</Empty>:<div className="cc-table"><table><thead><tr><th>Reference / ID</th><th>Amount</th><th>Status</th><th>Provider ref</th><th>Created</th><th/></tr></thead><tbody>{payments.map(pay=><tr key={pay.id}><td><strong>{pay.reference}</strong><p className="cc-hint font-mono text-xs">{pay.id}</p></td><td>{money(pay.amount_minor,pay.currency)}</td><td><Status value={pay.status}/>{pay.payment_status?` · ${pay.payment_status}`:''}</td><td className="font-mono text-xs">{pay.provider_ref}</td><td>{new Date(pay.created_at).toLocaleString()}</td><td><button className="cc-btn secondary" disabled={busy} onClick={()=>void sync(pay.provider_ref)}>Sync state</button>{pay.status==='paid'&&<button className="cc-btn secondary" disabled={busy} onClick={()=>void refund(pay)}>Refund</button>}</td></tr>)}</tbody></table></div>}
   <p className="cc-hint">Form revision {version} used only to refresh local state after actions.</p>
  </Panel>
  <Panel title="Refund history" description="Refunds are only recorded after provider confirmation. Unknown refund outcomes must be reconciled at the provider before retrying with a new key.">
   {refunds.length===0?<Empty>No refund records.</Empty>:<div className="cc-table"><table><thead><tr><th>Refund</th><th>Payment ref</th><th>Amount</th><th>Status</th><th>Created</th></tr></thead><tbody>{refunds.map(refund=><tr key={refund.id}><td className="font-mono text-xs">{refund.id}<p>{refund.provider_ref}</p></td><td className="font-mono text-xs">{refund.payment_ref}</td><td>{money(refund.amount_minor,refund.currency)}</td><td><Status value={refund.status}/></td><td>{new Date(refund.created_at).toLocaleString()}</td></tr>)}</tbody></table></div>}
  </Panel>
 </Workspace>;
}
