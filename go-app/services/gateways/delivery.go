package gateways

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strings"
 "time"
 "unicode/utf8"
)
func (c Connection) RouteHash() string {
 b,_:=json.Marshal([]string{c.Type,c.URL,c.Account,c.Device,c.Profile})
 sum:=sha256.Sum256(b);return hex.EncodeToString(sum[:])
}
func(c Connection) AllowsMessage(m Message)bool{
 if !c.Enabled||c.Account!=m.Account||!c.allows(m.Sender){return false}
 if c.Type=="gowa"{return jid.MatchString(m.Chat)&&m.Chat==m.Sender&&m.Target==m.Chat&& (c.Device==""||c.Device==m.Device)}
 if c.Type=="gramrift"{return numeric.MatchString(m.Chat)&&numeric.MatchString(m.Target)&&numeric.MatchString(m.Sender)&&m.Device==fallback(c.Profile,"default")}
 return false
}
type Delivery struct { State string; RemoteID string }
func (c Connection) SendText(ctx context.Context,m Message,answer string) Delivery{
 rejected:=Delivery{State:"delivery_rejected"};unknown:=Delivery{State:"delivery_unknown"}
 if !c.AllowsMessage(m)||strings.TrimSpace(answer)==""||!utf8.ValidString(answer){return rejected}
 if len(answer)>10000{answer=answer[:10000];for !utf8.ValidString(answer){answer=answer[:len(answer)-1]}}
 var payload map[string]string
 switch c.Type{
 case "gowa":payload=map[string]string{"phone":m.Target,"message":answer,"reply_message_id":m.ID}
 case "gramrift":
  quote:="";if strings.HasPrefix(m.ID,"mid."){quote=m.ID}
  payload=map[string]string{"chat_id":m.Target,"message":answer,"reply_to_message_id":quote}
 default:return rejected
 }
 b,_:=json.Marshal(payload)
 req,err:=http.NewRequestWithContext(ctx,"POST",strings.TrimRight(c.URL,"/")+"/send/message",bytes.NewReader(b));if err!=nil{return rejected}
 req.Header.Set("Content-Type","application/json");req.Header.Set("Accept","application/json")
 if c.Auth=="basic"{req.SetBasicAuth(c.Username,c.Password)}else if c.Auth=="bearer"{req.Header.Set("Authorization","Bearer "+c.Token)}
 if c.Type=="gowa"{req.Header.Set("X-Device-Id",m.Device)}else if m.Device!="default"{req.Header.Set("X-GramRift-Profile",m.Device)}
 client:=&http.Client{Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return errors.New("redirect denied")}}
 res,err:=client.Do(req);if err!=nil{return unknown};defer res.Body.Close()
 raw,err:=io.ReadAll(io.LimitReader(res.Body,65537));if err!=nil||len(raw)>65536{return unknown}
 var result struct{Code string `json:"code"`; MessageID string `json:"message_id"`; Results struct{MessageID string `json:"message_id"`} `json:"results"`}
 if json.Unmarshal(raw,&result)!=nil{return unknown}
 id:=result.MessageID;if c.Type=="gowa"{id=result.Results.MessageID}
 if res.StatusCode==200&&idPattern.MatchString(id)&&(c.Type!="gowa"||result.Code=="SUCCESS"){return Delivery{State:"sent",RemoteID:id}}
 if id!=""{return unknown}
 if res.StatusCode==429{return Delivery{State:"delivery_deferred"}}
 switch res.StatusCode{case 400,401,403,404,405,409,413,415,422:return rejected}
 return unknown
}
