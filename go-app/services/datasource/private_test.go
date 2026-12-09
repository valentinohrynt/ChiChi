package datasource
import("testing";"app/services/gateways")
func TestPrivateScope(t *testing.T){
 c:=Config{Enabled:true,Approved:true,Private:&PrivatePolicy{Gateway:"wa",Account:"device1",Channel:"gowa",IdentityFormat:"digits"}}
 g:=gateways.Connection{Type:"gowa",Account:"device1",Enabled:true,Allowed:[]string{"628123456789@s.whatsapp.net"}}
 m:=gateways.Message{Account:"device1",Chat:"628123456789@s.whatsapp.net",Sender:"628123456789@s.whatsapp.net",Target:"628123456789@s.whatsapp.net"}
 if id,ok:=c.identity("wa",g,m);!ok||id!="628123456789"{t.Fatal("verified sender rejected")}
 if _,ok:=c.identity("other",g,m);ok{t.Fatal("cross gateway allowed")}
 m.Account="other";if _,ok:=c.identity("wa",g,m);ok{t.Fatal("cross account allowed")}
 m.Account="device1";m.Sender="123456789@lid";m.Chat=m.Sender;m.Target=m.Sender;if _,ok:=c.identity("wa",g,m);ok{t.Fatal("unverified LID mapped")}
}
