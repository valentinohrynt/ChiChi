package gateways
import("context";"encoding/json";"net/http";"net/http/httptest";"testing")
func TestActivityContracts(t *testing.T){
 paths:=[]string{}
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){paths=append(paths,r.URL.Path);if r.Header.Get("X-Device-Id")!="device"{t.Error("wrong device")};var p map[string]string;if json.NewDecoder(r.Body).Decode(&p)!=nil{t.Error("bad payload")};if r.URL.Path=="/send/presence"&&p["type"]!="available"{t.Error("bad presence")};w.Header().Set("Content-Type","application/json");w.Write([]byte("{\"code\":\"SUCCESS\"}"))}));defer server.Close()
 c:=Connection{Type:"gowa",Enabled:true,Account:"device",Device:"device",URL:server.URL,Allowed:[]string{"628123"},AutoRead:true,AutoTyping:true,ActivePresence:true}
 m:=Message{Account:"device",Device:"device",Chat:"628123@s.whatsapp.net",Sender:"628123@s.whatsapp.net",Target:"628123@s.whatsapp.net",ID:"abc"}
 for _,a:=range []string{"read","typing_start","typing_stop","available"}{if !c.Activity(context.Background(),m,a){t.Fatal(a)}}
 if len(paths)!=4||paths[0]!="/message/abc/read"||paths[1]!="/send/chat-presence"||paths[3]!="/send/presence"{t.Fatal(paths)}
 c.Type="gramrift";if c.Activity(context.Background(),m,"read")||c.CanAutoTyping()||c.CanActivePresence(){t.Fatal("unsupported capability")}
}
