package agent
import("context";"encoding/base64";"strings";"testing")
func TestStudioRouting(t *testing.T){
 s:=StudioConfig{Default:"general",Gateways:map[string]string{"ig":"support"},Agents:[]Profile{{ID:"general",Name:"General",Delegates:[]string{"support"}},{ID:"support",Name:"Support"}}}
 if e:=s.Validate();e!=nil{t.Fatal(e)}
 if s.Select("ig").Current.ID!="support"||s.Select("wa").Current.ID!="general"{t.Fatal("routing")}
 s.Default="";if s.Select("wa")!=nil{t.Fatal("legacy fallback")}
 s.Agents[0].Delegates=[]string{"missing"};if s.Validate()==nil{t.Fatal("unknown delegation allowed")}
}
func TestDocumentRanking(t *testing.T){
 e:=rankDocument("Policy",strings.Repeat("other ",170)+"Warranty replacement policy applies.","warranty replacement")
 if len(e)==0||e[0].Score!=2{t.Fatal(e)}
 if len(rankDocument("Policy","unrelated content","warranty"))!=0{t.Fatal("irrelevant result")}
}
func TestExtractText(t *testing.T){
 s,e:=ExtractDocument(context.Background(),"policy.txt",base64.StdEncoding.EncodeToString([]byte("Warranty terms.")));if e!=nil||s!="Warranty terms."{t.Fatal(s,e)}
 if _,e=ExtractDocument(context.Background(),"bad.exe",base64.StdEncoding.EncodeToString([]byte("bad")));e==nil{t.Fatal("unsupported format accepted")}
}
