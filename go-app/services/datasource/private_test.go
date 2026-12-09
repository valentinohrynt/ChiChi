package datasource
import("testing";"context";"database/sql";"os";"path/filepath";"strings";"app/services/gateways")
func TestPrivateScope(t *testing.T){
 c:=Config{Enabled:true,Approved:true,Private:&PrivatePolicy{Gateway:"wa",Account:"device1",Channel:"gowa",IdentityFormat:"digits"}}
 g:=gateways.Connection{Type:"gowa",Account:"device1",Enabled:true,Allowed:[]string{"628123456789@s.whatsapp.net"}}
 m:=gateways.Message{Account:"device1",Chat:"628123456789@s.whatsapp.net",Sender:"628123456789@s.whatsapp.net",Target:"628123456789@s.whatsapp.net"}
 if id,ok:=c.identity("wa",g,m);!ok||id!="628123456789"{t.Fatal("verified sender rejected")}
 if _,ok:=c.identity("other",g,m);ok{t.Fatal("cross gateway allowed")}
 m.Account="other";if _,ok:=c.identity("wa",g,m);ok{t.Fatal("cross account allowed")}
 m.Account="device1";m.Sender="123456789@lid";m.Chat=m.Sender;m.Target=m.Sender;if _,ok:=c.identity("wa",g,m);ok{t.Fatal("unverified LID mapped")}
}

func TestPrivateReadBoundToOwner(t *testing.T){
 dir:=t.TempDir();old,e:=os.Getwd();if e!=nil{t.Fatal(e)};if e=os.Chdir(dir);e!=nil{t.Fatal(e)};defer os.Chdir(old)
 if e=os.MkdirAll(filepath.Join("storage","imports"),0700);e!=nil{t.Fatal(e)}
 pool,e:=sql.Open("sqlite",filepath.Join("storage","imports","orders.db"));if e!=nil{t.Fatal(e)}
 _,e=pool.Exec("create table orders (owner text, ref text, state text); insert into orders values ('111','A1','Ready'),('222','A1','Other customer'),('111','DUP','First'),('111','DUP','Second'); create view approved_status as select * from orders");pool.Close();if e!=nil{t.Fatal(e)}
 c:=Config{Driver:"sqlite",Database:"orders.db",View:"approved_status",Approved:true,Enabled:true,Private:&PrivatePolicy{Gateway:"wa",Account:"device",Channel:"gowa",IdentityFormat:"digits",IdentityColumn:"owner",ReferenceColumn:"ref",StatusColumn:"state"}}
 got,e:=c.lookup(context.Background(),"111","A1");if e!=nil||!strings.Contains(got,"Ready")||strings.Contains(got,"Other customer"){t.Fatal("private row isolation failed",e)}
 for _,ref:=range []string{"DUP","missing"}{got,e=c.lookup(context.Background(),"111",ref);if e!=nil||got!=""{t.Fatal("ambiguous or missing status exposed",e)}}
 if got,e=c.lookup(context.Background(),"999","A1");e!=nil||got!=""{t.Fatal("cross-owner status exposed",e)}
 if containsReference("Please check XA1","A1")||!containsReference("Please check A1.","A1"){t.Fatal("reference extraction failed")}
}
