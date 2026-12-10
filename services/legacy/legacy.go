package legacy
import("bytes";"context";"crypto/aes";"crypto/cipher";"crypto/sha256";"encoding/hex";"encoding/json";"errors";"io";"os";"regexp";"strings";"time";"app/services";"app/services/catalog";"app/services/gateways";"go.laravel.com/crypt";"go.laravel.com/db")
type Record struct{
 EventKey string `json:"event_key"`;Status string `json:"status"`;Gateway string `json:"gateway"`;CreatedAt time.Time `json:"created_at"`
 Account,Device,Chat,Target,Sender string;RemoteID string `json:"remote_id"`;Text string;Answer *string;OutgoingID *string `json:"outgoing_id"`;QuoteID string `json:"quote_id"`;Transcript *string;Receipt *string;RemoteChange *string `json:"remote_change"`;OutgoingChange *string `json:"outgoing_change"`;MediaKind string `json:"media_kind"`;AttachmentID string `json:"attachment_id"`
}
type Archive struct{Version int;Catalog catalog.Snapshot;Messages []Record;Unresolved int;UnresolvedRequests int `json:"unresolved_requests"`}
var hashPattern=regexp.MustCompile("^[a-f0-9]{64}$")
func bounded(path string,limit int64)([]byte,error){f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close();b,e:=io.ReadAll(io.LimitReader(f,limit+1));if e!=nil||int64(len(b))>limit{return nil,errors.New("file too large")};return b,nil}
func Open(path,keypath string)(Archive,error){
 var a Archive
 key,e:=bounded(keypath,128);if e!=nil{return a,e};secret,e:=hex.DecodeString(strings.TrimSpace(string(key)));if e!=nil||len(secret)!=32{return a,errors.New("invalid transfer key")}
 b,e:=bounded(path,32*1024*1024+64);if e!=nil||len(b)<36||!bytes.HasPrefix(b,[]byte("CHICHI1\n")){return a,errors.New("invalid archive")}
 block,e:=aes.NewCipher(secret);if e!=nil{return a,e};g,e:=cipher.NewGCM(block);if e!=nil{return a,e}
 raw,e:=g.Open(nil,b[8:20],b[20:],[]byte("chichi-legacy-v1"));if e!=nil{return a,errors.New("archive authentication failed")}
 d:=json.NewDecoder(bytes.NewReader(raw));d.UseNumber();d.DisallowUnknownFields();if e=d.Decode(&a);e!=nil{return a,errors.New("invalid legacy schema")};if d.Decode(new(any))!=io.EOF||a.Version!=1||len(a.Messages)>20000||a.Unresolved<0||a.UnresolvedRequests<0{return a,errors.New("invalid archive limits")}
 return a,nil
}
// PHP json_encode escapes forward slashes and uses escaped Unicode. Source IDs
// are ASCII, so reproduce slash escaping and disable Go's HTML escaping.
func PHPKey(values []string)string{
 var b bytes.Buffer;e:=json.NewEncoder(&b);e.SetEscapeHTML(false);_ = e.Encode(values)
 data:=strings.ReplaceAll(strings.TrimSuffix(b.String(),"\n"),"/","\\/")
 h:=sha256.Sum256([]byte(data));return hex.EncodeToString(h[:])
}
func Import(ctx context.Context,a Archive)(int,error){
 s:=services.From(ctx);if s.LiveEnabled{return 0,errors.New("disable Go live messaging before import")}
 if a.Unresolved>0||a.UnresolvedRequests>0{return 0,errors.New("source has unresolved work; reconcile in PHP before export")}
 count:=0
 e:=db.Transaction(ctx,func(ctx context.Context)error{
  n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_messages");if e!=nil||n!=0{return errors.New("use a fresh Go database")}
  n,e=db.SelectOne[int64](ctx,"select count(*) from chichi_legacy_keys");if e!=nil||n!=0{return errors.New("legacy archive already imported")}
  raw,e:=json.Marshal(a.Catalog);if e!=nil{return e};if _,_,e=catalog.Import(ctx,raw);e!=nil{return e}
  for _,r:=range a.Messages{
   if !hashPattern.MatchString(r.EventKey)||r.CreatedAt.IsZero(){return errors.New("invalid legacy record")}
   if _,e=db.Exec(ctx,"insert into chichi_legacy_keys (event_key,created_at) values (?,?)",r.EventKey,r.CreatedAt);e!=nil{return e}
   if r.Status=="erased"{continue}
   // Preserve historical content in a read-only state. Never import old queued
   // jobs or attach a legacy fingerprint to a potentially different account.
   m:=gateways.Message{Account:r.Account,Device:r.Device,Chat:r.Chat,Target:r.Target,Sender:r.Sender,ID:r.RemoteID,Text:r.Text,QuoteID:r.QuoteID,MediaKind:r.MediaKind,AttachmentID:r.AttachmentID}
   if m.Account==""||m.Sender==""||m.Target==""||!gateways.ValidRemoteID(m.ID){continue}
   scope,key:=m.Keys(r.Gateway);raw,e:=json.Marshal(m);if e!=nil{return e};sealed,e:=crypt.EncryptString(ctx,string(raw));if e!=nil{return e}
   var answer,transcript *string
   if r.Answer!=nil{v,e:=crypt.EncryptString(ctx,*r.Answer);if e!=nil{return e};answer=&v}
   if r.Transcript!=nil{v,e:=crypt.EncryptString(ctx,*r.Transcript);if e!=nil{return e};transcript=&v}
   state:="legacy_"+r.Status;if len(state)>32{state="legacy_archived"}
   if _,e=db.Exec(ctx,"insert into chichi_messages (event_key,scope,gateway_id,route_hash,payload,answer,transcript,status,outgoing_id,chat_key,receipt,remote_change,outgoing_change,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",key,scope,r.Gateway,"legacy_readonly",sealed,answer,transcript,state,r.OutgoingID,gateways.ChatKey(r.Gateway,m.Account,m.Chat),r.Receipt,r.RemoteChange,r.OutgoingChange,r.CreatedAt,r.CreatedAt);e!=nil{return e};count++
  }
  return nil
 });return count,e
}
