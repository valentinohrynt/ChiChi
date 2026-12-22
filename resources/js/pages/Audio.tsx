import { Head } from '@inertiajs/react';
import { useState } from 'react';
import { Workspace, PageHead, Panel, Empty } from '../components/Workspace';

type Props={role:string;enabled?:boolean;tts_ready?:boolean;stt_ready?:boolean;tts_error?:string;stt_error?:string;default_voice?:string;default_format?:string;default_model?:string};
type TTSResult={audio_base64:string;mime:string;format:string;provider:string;bytes:number;warning?:string};
type STTResult={text:string;language?:string;duration_ms?:number;provider:string;warning?:string};

function csrfHeaders(){const cookie=document.cookie.split('; ').find(x=>x.startsWith('XSRF-TOKEN='));return {'Accept':'application/json','X-Requested-With':'XMLHttpRequest','X-XSRF-TOKEN':decodeURIComponent(cookie?.slice(11)??'')}}

export default function Audio(p:Props){
 const enabled=p.enabled!==false;
 const [text,setText]=useState(''),[voice,setVoice]=useState(p.default_voice??'alloy'),[format,setFormat]=useState(p.default_format??'mp3'),[model,setModel]=useState(p.default_model??'gpt-4o-mini-tts'),[language,setLanguage]=useState(''),[speed,setSpeed]=useState('1');
 const [tts,setTts]=useState<TTSResult|null>(null),[ttsBusy,setTtsBusy]=useState(false),[ttsError,setTtsError]=useState('');
 const [file,setFile]=useState<File|null>(null),[stt,setStt]=useState<STTResult|null>(null),[sttBusy,setSttBusy]=useState(false),[sttError,setSttError]=useState('');
 async function synthesize(){
  setTtsError('');setTts(null);if(!text.trim()){setTtsError('Enter text to synthesize.');return}
  setTtsBusy(true);
  try{const res=await fetch('/admin/audio/tts',{method:'POST',credentials:'same-origin',headers:{...csrfHeaders(),'Content-Type':'application/json'},body:JSON.stringify({text,voice,format,model,language,speed:Number(speed)||1})});const v=await res.json();if(!res.ok)throw Error(v.error??'Speech synthesis failed');setTts(v as TTSResult)}
  catch(e){setTtsError(e instanceof Error?e.message:'Speech synthesis failed')}finally{setTtsBusy(false)}
 }
 async function transcribe(){
  setSttError('');setStt(null);if(!file){setSttError('Choose an audio file to transcribe.');return}if(file.size>10*1024*1024){setSttError('Audio file must be 10 MiB or smaller.');return}
  setSttBusy(true);
  try{const form=new FormData();form.append('file',file);const res=await fetch('/admin/audio/transcribe',{method:'POST',credentials:'same-origin',headers:csrfHeaders(),body:form});const v=await res.json();if(!res.ok)throw Error(v.error??'Transcription failed');setStt(v as STTResult)}
  catch(e){setSttError(e instanceof Error?e.message:'Transcription failed')}finally{setSttBusy(false)}
 }
 if(!enabled)return <Workspace role={p.role} section="audio"><Head title="ChiChi · Voice & audio"/><PageHead title="Voice & audio" description="Optional speech synthesis and transcription using configured speech providers."/><Panel title="Speech processing is disabled"><p>Set <code>CHICHI_TTS_ENABLED=true</code> and configure a speech provider after sandbox acceptance. Text-only conversations are unaffected.</p></Panel></Workspace>;
 return <Workspace role={p.role} section="audio"><Head title="ChiChi · Voice & audio"/><PageHead title="Voice & audio" description="Synthesize optional audio replies and transcribe audio with configured providers. Text-only messaging remains the default."/>
  <Panel title="Text to speech" description="Generated with the configured TTS provider. Customer text is sent to that provider; audio is returned only to this operator page and is not stored by this endpoint.">
   <p className="cc-hint">Automated workflow audio replies are executable only when <code>CHICHI_TTS_ENABLED=true</code>, live messaging is enabled, and a WhatsApp, Instagram or Telegram gateway explicitly enables <code>outbound_audio</code>.</p>
   {!p.tts_ready?<Empty>TTS provider is not configured{p.tts_error?': '+p.tts_error:'.'} Set CHICHI_TTS_API_KEY or a local endpoint (CHICHI_TTS_LOCAL=true).</Empty>:<>
    <label className="cc-field">Text<textarea rows={5} maxLength={4096} value={text} onChange={e=>setText(e.target.value)}/></label>
    <div className="cc-grid">
     <label className="cc-field">Voice<input value={voice} onChange={e=>setVoice(e.target.value)} placeholder="alloy"/></label>
     <label className="cc-field">Model<input value={model} onChange={e=>setModel(e.target.value)}/></label>
     <label className="cc-field">Format<select value={format} onChange={e=>setFormat(e.target.value)}>{['mp3','opus','aac','flac','wav'].map(v=><option key={v}>{v}</option>)}</select></label>
     <label className="cc-field">Language (optional)<input value={language} onChange={e=>setLanguage(e.target.value)} placeholder="id"/></label>
     <label className="cc-field">Speed<input type="number" min={0.25} max={4} step={0.05} value={speed} onChange={e=>setSpeed(e.target.value)}/></label>
    </div>
    <div className="cc-actions"><button className="cc-btn" disabled={ttsBusy||!text.trim()} onClick={()=>void synthesize()}>{ttsBusy?'Synthesizing…':'Generate speech'}</button></div>
    {ttsError&&<p role="alert" className="cc-notice error">{ttsError}</p>}
    {tts&&<div className="cc-card"><p role="status">Generated {tts.bytes} bytes with {tts.provider} ({tts.mime}).</p>{tts.warning&&<p className="cc-notice">{tts.warning}</p>}<audio controls src={`data:${tts.mime};base64,${tts.audio_base64}`}/><p><a href={`data:${tts.mime};base64,${tts.audio_base64}`} download={`chichi-speech.${tts.format}`}>Download audio</a></p></div>}
   </>}
  </Panel>
  <Panel title="Speech to text" description="Transcribe an operator-selected audio file with the configured STT provider. Audio is processed immediately and not stored by this endpoint.">
   {!p.stt_ready?<Empty>STT provider is not configured{p.stt_error?': '+p.stt_error:'.'} Set CHICHI_STT_API_KEY / CHICHI_STT_BASE_URL and CHICHI_STT_MODEL.</Empty>:<>
    <label className="cc-field">Audio file<input type="file" accept="audio/*" onChange={e=>setFile(e.target.files?.[0]??null)}/></label>
    <div className="cc-actions"><button className="cc-btn" disabled={sttBusy||!file} onClick={()=>void transcribe()}>{sttBusy?'Transcribing…':'Transcribe audio'}</button></div>
    {sttError&&<p role="alert" className="cc-notice error">{sttError}</p>}
    {stt&&<div className="cc-card"><p role="status">Provider: {stt.provider}{stt.language?` · language ${stt.language}`:''}{stt.duration_ms?` · ${stt.duration_ms} ms`:''}</p>{stt.warning&&<p className="cc-notice">{stt.warning}</p>}<label className="cc-field">Transcript<textarea rows={5} value={stt.text} readOnly/></label></div>}
   </>}
  </Panel>
 </Workspace>;
}
