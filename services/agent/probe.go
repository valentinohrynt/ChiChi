package agent
import("context";"errors";"time")
func Probe(ctx context.Context,c Config)error{
 if e:=c.Validate();e!=nil{return e}
 ctx,cancel:=context.WithTimeout(ctx,35*time.Second);defer cancel()
 const message="Synthetic connectivity check. Call probe once with value chichi-check. No customer data."
 d:=dialogue{input:[]any{map[string]any{"role":"user","content":[]any{map[string]any{"type":"input_text","text":message}}}},messages:[]any{map[string]any{"role":"user","content":message}},contents:[]any{map[string]any{"role":"user","parts":[]any{map[string]any{"text":message}}}}}
 call,e:=next(ctx,c,&d,[]definition{{Name:"probe",Description:"Return the exact string chichi-check.",Parameters:map[string]any{"type":"object","properties":map[string]any{"value":map[string]any{"type":"string"}},"required":[]string{"value"},"additionalProperties":false}}});if e!=nil{return e}
 var a struct{Value string};if call.Name!="probe"||call.ID==""||decodeArgs(call.Args,&a)!=nil||a.Value!="chichi-check"{return errors.New("tool calling not confirmed")};return nil
}
