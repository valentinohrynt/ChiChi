package agent
import("context";"encoding/json";"math";"time";"go.laravel.com/db")
func recordUsage(ctx context.Context,c Config,status int,elapsed time.Duration,raw []byte){
 var u struct{Usage struct{Input *int64 `json:"input_tokens"`;Output *int64 `json:"output_tokens"`;Prompt *int64 `json:"prompt_tokens"`;Completion *int64 `json:"completion_tokens"`;Cost *float64 `json:"cost"`};UsageMetadata struct{Prompt *int64 `json:"promptTokenCount"`;Candidates *int64 `json:"candidatesTokenCount"`} `json:"usageMetadata"`}
 _=json.Unmarshal(raw,&u)
 in,out:=u.Usage.Input,u.Usage.Output;if c.Provider=="openrouter"{in,out=u.Usage.Prompt,u.Usage.Completion};if c.Provider=="gemini"{in,out=u.UsageMetadata.Prompt,u.UsageMetadata.Candidates}
 var cost *int64;if c.Provider=="openrouter"&&u.Usage.Cost!=nil&&*u.Usage.Cost>=0&&*u.Usage.Cost<=1000000&&!math.IsNaN(*u.Usage.Cost)&&!math.IsInf(*u.Usage.Cost,0){n:=int64(math.Round(*u.Usage.Cost*1000000));cost=&n}
 _,_=db.Exec(ctx,"insert into chichi_ai_usage (provider,model,http_status,duration_ms,input_tokens,output_tokens,reported_cost_microusd,created_at) values (?,?,?,?,?,?,?,?)",c.Provider,c.Model,status,elapsed.Milliseconds(),in,out,cost,time.Now().UTC())
}
