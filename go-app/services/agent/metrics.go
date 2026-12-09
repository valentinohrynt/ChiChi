package agent
import("context";"encoding/json";"time";"go.laravel.com/db")
func recordUsage(ctx context.Context,c Config,status int,elapsed time.Duration,raw []byte){
 var u struct{Usage struct{Input *int64 `json:"input_tokens"`;Output *int64 `json:"output_tokens"`;Prompt *int64 `json:"prompt_tokens"`;Completion *int64 `json:"completion_tokens"`};UsageMetadata struct{Prompt *int64 `json:"promptTokenCount"`;Candidates *int64 `json:"candidatesTokenCount"`} `json:"usageMetadata"`}
 _=json.Unmarshal(raw,&u)
 in,out:=u.Usage.Input,u.Usage.Output;if c.Provider=="openrouter"{in,out=u.Usage.Prompt,u.Usage.Completion};if c.Provider=="gemini"{in,out=u.UsageMetadata.Prompt,u.UsageMetadata.Candidates}
 _,_=db.Exec(ctx,"insert into chichi_ai_usage (provider,model,http_status,duration_ms,input_tokens,output_tokens,created_at) values (?,?,?,?,?,?,?)",c.Provider,c.Model,status,elapsed.Milliseconds(),in,out,time.Now().UTC())
}
