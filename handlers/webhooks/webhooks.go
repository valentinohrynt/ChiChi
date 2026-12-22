package webhooks

import (
	"encoding/json"
	"io"
	"net/http"
	"app/services"
	"app/services/gateways"
    "app/services/inbox"
 "app/services/social"
)
func reply(w http.ResponseWriter,status int,value string){
	w.Header().Set("Content-Type","application/json")
	w.Header().Set("Cache-Control","no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"status":value})
}
func Receive(w http.ResponseWriter,r *http.Request){
	s:=services.From(r.Context())
	if s.GatewayConfigInvalid{reply(w,503,"configuration_invalid");return}
	c,ok:=s.Gateways[r.PathValue("gateway")]
	if !ok||!c.Enabled{reply(w,404,"gateway_not_configured");return}
	body,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,65536))
	if err!=nil{reply(w,413,"invalid_or_oversized_body");return}
	if c.Type=="telegram"{
		if !s.Features.TelegramEnabled{reply(w,404,"gateway_not_configured");return}
		if !gateways.VerifyTelegramSecret(c,r.Header.Get("X-Telegram-Bot-Api-Secret-Token")){reply(w,401,"invalid_signature");return}
		if !s.InboundEnabled{reply(w,503,"inbound_disabled");return}
		if !c.InboundSenderPolicyConfigured(){reply(w,503,"sandbox_allowlist_required");return}
		m,e:=gateways.NormalizeTelegramUpdate(c,body);if e!=nil{reply(w,200,"ignored");return}
		if s.AutomaticRepliesEnabled(){
			duplicate,e:=inbox.Enqueue(r.Context(),r.PathValue("gateway"),c,m);if e!=nil{reply(w,503,"queue_unavailable");return}
			if duplicate{reply(w,200,"duplicate");return};reply(w,202,"queued");return
		}
		duplicate,e:=inbox.StoreInbound(r.Context(),r.PathValue("gateway"),c,m);if e!=nil{reply(w,503,"storage_unavailable");return}
		if duplicate{reply(w,200,"duplicate");return};reply(w,202,"stored");return
	}
	if c.Type=="email"{
		if !s.Features.EmailEnabled{reply(w,404,"gateway_not_configured");return}
		if !gateways.Verify(c.Secret,r.Header.Get("X-Hub-Signature-256"),body){reply(w,401,"invalid_signature");return}
		if !s.InboundEnabled{reply(w,503,"inbound_disabled");return}
		if !c.InboundSenderPolicyConfigured(){reply(w,503,"sandbox_allowlist_required");return}
		m,e:=gateways.NormalizeEmail(c,body);if e!=nil{reply(w,200,"ignored");return}
		if s.AutomaticRepliesEnabled(){
			duplicate,e:=inbox.Enqueue(r.Context(),r.PathValue("gateway"),c,m);if e!=nil{reply(w,503,"queue_unavailable");return}
			if duplicate{reply(w,200,"duplicate");return};reply(w,202,"queued");return
		}
		duplicate,e:=inbox.StoreInbound(r.Context(),r.PathValue("gateway"),c,m);if e!=nil{reply(w,503,"storage_unavailable");return}
		if duplicate{reply(w,200,"duplicate");return};reply(w,202,"stored");return
	}
	if !gateways.Verify(c.Secret,r.Header.Get("X-Hub-Signature-256"),body){reply(w,401,"invalid_signature");return}
	e,err:=gateways.Decode(body)
	if err!=nil{reply(w,400,"invalid_envelope");return}
	if e.Event=="webhook.test"{reply(w,200,"verified");return}
	if !s.InboundEnabled{reply(w,503,"inbound_disabled");return}
    // GOWA allow_all accepts all individual direct senders; group/broadcast chats are excluded by NormalizeText.
    if !c.InboundSenderPolicyConfigured(){reply(w,503,"sandbox_allowlist_required");return}
    if e.Event=="comment"{state,err:=social.Ingest(r.Context(),r.PathValue("gateway"),c,e);if err!=nil{reply(w,503,"comment_unavailable");return};reply(w,200,state);return}
    if e.Event!="message"{state,err:=inbox.Observe(r.Context(),r.PathValue("gateway"),c,e);if err!=nil{reply(w,503,"observation_unavailable");return};reply(w,200,state);return}
    m,err:=gateways.NormalizeText(c,e);if err!=nil{reply(w,200,"ignored");return}
    if s.AutomaticRepliesEnabled(){
        duplicate,err:=inbox.Enqueue(r.Context(),r.PathValue("gateway"),c,m)
        if err!=nil{reply(w,503,"queue_unavailable");return}
        if duplicate{reply(w,200,"duplicate");return};reply(w,202,"queued");return
    }
    duplicate,err:=inbox.StoreInbound(r.Context(),r.PathValue("gateway"),c,m)
    if err!=nil{reply(w,503,"storage_unavailable");return}
    if duplicate{reply(w,200,"duplicate");return};reply(w,202,"stored")
}
