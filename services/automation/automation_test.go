package automation
import("testing";"app/services/crm")
func TestRule(t *testing.T){r:=Rule{ID:"lead",Name:"Lead",Enabled:true,Trigger:"incoming",Gateway:"wa",Steps:[]Step{{Action:"add_label",Value:"VIP"},{Action:"set_stage",Value:"lead"},{Action:"hold"}}};if e:=r.Validate();e!=nil{t.Fatal(e)};c:=crm.Contact{Stage:"new"};if !matches(r,Event{Gateway:"wa",Trigger:"incoming"},c)||matches(r,Event{Gateway:"ig",Trigger:"incoming"},c){t.Fatal("matching")};p,s,_,h:=apply(r,c);if len(p.Labels)!=1||s!="lead"||!h{t.Fatal("actions")};r.Trigger="daily";if r.Validate()==nil{t.Fatal("daily hold allowed")}}
