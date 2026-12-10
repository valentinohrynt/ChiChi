package inbox
import("context";"crypto/sha256";"encoding/hex";"time";"app/services/gateways";"go.laravel.com/cache")
// Presence is optional and device-global. Hold a shared device lock for the
// actual response lifecycle, not a fake online schedule. A busy lock only
// suppresses global presence; it must never block message delivery.
func withActivity(ctx context.Context,c gateways.Connection,m gateways.Message,work func(context.Context)error)error{
 run:=func(ctx context.Context,global bool)error{
  if global{_ = c.Activity(ctx,m,"available");defer func(){end,cancel:=context.WithTimeout(context.WithoutCancel(ctx),2*time.Second);defer cancel();_ = c.Activity(end,m,"unavailable")}()}
  if c.CanAutoRead(){_ = c.Activity(ctx,m,"read")}
  return work(ctx)
 }
 if !c.CanActivePresence(){return run(ctx,false)}
 sum:=sha256.Sum256([]byte(c.URL+"\x00"+m.Device))
 acquired,e:=cache.Lock("chichi:activity:"+hex.EncodeToString(sum[:]),200*time.Second).Run(ctx,func(ctx context.Context)error{return run(ctx,true)})
 if e!=nil{return e};if acquired{return nil};return run(ctx,false)
}
// Typing indicates real response generation. No randomized waiting, faux
// typing cadence, background online pulses, or fabricated read receipts.
func beginTyping(ctx context.Context,c gateways.Connection,m gateways.Message)func(){
 if !c.CanAutoTyping(){return func(){}}
 _ = c.Activity(ctx,m,"typing_start")
 return func(){end,cancel:=context.WithTimeout(context.WithoutCancel(ctx),2*time.Second);defer cancel();_ = c.Activity(end,m,"typing_stop")}
}
