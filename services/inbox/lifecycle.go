package inbox
import(
 "context"
 "encoding/json"
 "errors"
 "time"
 "app/services/gateways"
 "go.laravel.com/cache"
 "go.laravel.com/db"
)
type lifecycleEvent struct{
 ChatID string `json:"chat_id"`
 From string `json:"from"`
 ThreadFBID string `json:"thread_fbid"`
 SenderID string `json:"sender_id"`
 MessageID string `json:"message_id"`
 OriginalID string `json:"original_message_id"`
 DeletedID string `json:"deleted_message_id"`
 RevokedID string `json:"revoked_message_id"`
 RevokedChat string `json:"revoked_chat"`
 IsFromMe *bool `json:"is_from_me"`
 WasFromMe *bool `json:"was_from_me"`
 RevokedFromMe *bool `json:"revoked_from_me"`
 IDs []string `json:"ids"`
 ReceiptType string `json:"receipt_type"`
}
func Observe(ctx context.Context,gateway string,c gateways.Connection,e gateways.Envelope)(string,error){
 if e.DeviceID!=c.Account||!c.Enabled||(c.Type!="gowa"&&c.Type!="gramrift"){return "ignored",nil}
 profile:=c.Profile;if profile==""{profile="default"};if c.Type=="gramrift"&&e.ProfileID!=""&&e.ProfileID!=profile{return "ignored",nil}
 var p lifecycleEvent;if json.Unmarshal(e.Payload,&p)!=nil{return "ignored",nil}
 switch e.Event{
 case "message.ack","message.read":
  if !c.ObserveReceipts{return "ignored",nil}
  chat,sender,state,ids:=p.From,p.From,p.ReceiptType,p.IDs
  if c.Type=="gramrift"&&e.Event=="message.read"{chat=p.ThreadFBID;sender=p.SenderID;state="read";ids=[]string{p.MessageID}}else if c.Type!="gowa"||e.Event!="message.ack"{return "ignored",nil}
  if !gateways.ValidChat(c.Type,chat)||sender==""||sender==c.Account||len(ids)>100||len(ids)==0||(state!="delivered"&&state!="read"&&state!="played"){return "ignored",nil}
  for _,id:=range ids{
   if !gateways.ValidRemoteID(id){continue}
   rows,err:=db.Select[Row](ctx,"select * from chichi_messages where gateway_id=? and chat_key=? and route_hash=? and outgoing_id=? and status='sent' limit 2",gateway,gateways.ChatKey(gateway,c.Account,chat),c.RouteHash(),id);if err!=nil{return "",err};if len(rows)!=1{continue}
   row:=rows[0];m,err:=row.Message(ctx);if err!=nil{return "",err};if m.Sender!=sender{continue}
   q:="update chichi_messages set receipt=?,updated_at=? where id=? and status='sent'"
   if state=="delivered"{q+=" and receipt is null"}else if state=="read"{q+=" and (receipt is null or receipt='delivered')"}
   if _,err=db.Exec(ctx,q,state,time.Now().UTC(),row.ID);err!=nil{return "",err}
  };return "observed",nil
 case "message.edited","message.deleted","message.revoked":
  if !c.ObserveChanges{return "ignored",nil}
  chat,id,direction:=p.ChatID,"",(*bool)(nil)
  if c.Type=="gowa"{switch e.Event{case "message.edited":id=p.OriginalID;direction=p.IsFromMe;case "message.deleted":id=p.DeletedID;direction=p.WasFromMe;case "message.revoked":id=p.RevokedID;direction=p.RevokedFromMe;if p.RevokedChat!=""&&p.RevokedChat!=chat{return "ignored",nil}};if direction==nil{return "ignored",nil}
  }else{chat=p.ThreadFBID;id=p.MessageID}
  if !gateways.ValidChat(c.Type,chat)||!gateways.ValidRemoteID(id){return "ignored",nil}
  _,incomingKey:=(gateways.Message{Account:c.Account,Chat:chat,ID:id}).Keys(gateway)
  rows,err:=db.Select[Row](ctx,"select * from chichi_messages where gateway_id=? and chat_key=? and route_hash=? and status!='erased' and (event_key=? or outgoing_id=?) limit 3",gateway,gateways.ChatKey(gateway,c.Account,chat),c.RouteHash(),incomingKey,id);if err!=nil{return "",err}
  if len(rows)!=1{return "ignored",nil};row:=rows[0]
  incoming:=row.EventKey==incomingKey&&(direction==nil||!*direction)
  outgoing:=row.OutgoingID!=nil&&*row.OutgoingID==id&&(direction==nil||*direction)
  if incoming==outgoing{return "ignored",nil}
  state:="deleted";if e.Event=="message.edited"{state="edited"}
  acquired,err:=cache.Lock("chichi:conversation:"+row.Scope,200*time.Second).Run(ctx,func(ctx context.Context)error{
   if incoming{
    _,e:=db.Exec(ctx,"update chichi_messages set remote_change=?,updated_at=?,status=case when status in ('pending','ready','manual_ready','human_pending') then 'remote_changed' else status end where id=? and status!='erased' and (remote_change is null or remote_change!='deleted')",state,time.Now().UTC(),row.ID);return e
   }
   _,e:=db.Exec(ctx,"update chichi_messages set outgoing_change=?,updated_at=? where id=? and status!='erased' and (outgoing_change is null or outgoing_change!='deleted')",state,time.Now().UTC(),row.ID);return e
  });if err!=nil{return "",err};if !acquired{return "",errors.New("conversation busy")};return "observed",nil
 }
 return "ignored",nil
}
