package analytics
import("context";"time";"go.laravel.com/db")
type Count struct{Label string `json:"label"`;Total int64 `json:"total"`}
type Usage struct{Provider string `json:"provider"`;Model string `json:"model"`;Calls int64 `json:"calls"`;Errors int64 `json:"errors"`;InputTokens int64 `json:"input_tokens"`;OutputTokens int64 `json:"output_tokens"`;AverageMS float64 `json:"average_ms"`}
type Daily struct{Day string `json:"day"`;Total int64 `json:"total"`;Sent int64 `json:"sent"`}
type CSAT struct{Responses int64 `json:"responses"`;Satisfied int64 `json:"satisfied"`;Average float64 `json:"average"`}
type Report struct{CSAT CSAT `json:"csat"`;Transitions []Count `json:"transitions"`;Converted []Count `json:"converted"`;Days int `json:"days"`;Messages []Count `json:"messages"`;Agents []Count `json:"agents"`;Channels []Count `json:"channels"`;Stages []Count `json:"stages"`;Requests []Count `json:"requests"`;Tools []Count `json:"tools"`;Automations []Count `json:"automations"`;Usage []Usage `json:"usage"`;Daily []Daily `json:"daily"`;Conversations int64 `json:"conversations"`}
func Build(ctx context.Context,days int)(Report,error){
 if days!=7&&days!=30&&days!=90{days=30};now:=time.Now().UTC();start:=time.Date(now.Year(),now.Month(),now.Day(),0,0,0,0,time.UTC).AddDate(0,0,1-days);r:=Report{Days:days}
 var e error
 queries:=[]struct{dst *[]Count;q string;args []any}{
 {&r.Messages,"select status as label,count(*) as total from chichi_messages where status!='erased' and created_at>=? group by status order by total desc",[]any{start}},
 {&r.Agents,"select agent_id as label,count(*) as total from chichi_messages where status='sent' and agent_id is not null and created_at>=? group by agent_id order by total desc",[]any{start}},
 {&r.Channels,"select gateway_id as label,count(*) as total from chichi_messages where status!='erased' and created_at>=? group by gateway_id order by total desc",[]any{start}},
 {&r.Stages,"select stage as label,count(*) as total from chichi_contacts group by stage order by total desc",nil},
 {&r.Requests,"select status as label,count(*) as total from chichi_requests where created_at>=? group by status order by total desc",[]any{start}},
 {&r.Tools,"select state as label,count(*) as total from chichi_tool_usage where created_at>=? group by state order by total desc",[]any{start}},
 {&r.Automations,"select state as label,count(*) as total from chichi_automation_runs where created_at>=? group by state order by total desc",[]any{start}},
 };for _,v:=range queries{*v.dst,e=db.Select[Count](ctx,v.q,v.args...);if e!=nil{return r,e}}
 r.Conversations,e=db.SelectOne[int64](ctx,"select count(distinct scope) from chichi_messages where status!='erased' and created_at>=?",start);if e!=nil{return r,e}
 r.Usage,e=db.Select[Usage](ctx,"select provider,model,count(*) as calls,sum(case when http_status<>200 then 1 else 0 end) as errors,coalesce(sum(input_tokens),0) as input_tokens,coalesce(sum(output_tokens),0) as output_tokens,avg(duration_ms) as average_ms from chichi_ai_usage where created_at>=? group by provider,model order by calls desc limit 100",start);if e!=nil{return r,e}
 r.CSAT,e=db.SelectOne[CSAT](ctx,"select count(*) as responses,coalesce(sum(case when rating>=4 then 1 else 0 end),0) as satisfied,coalesce(avg(rating),0) as average from chichi_feedback where submitted_at>=? and rating is not null",start);if e!=nil{return r,e}
 r.Transitions,e=db.Select[Count](ctx,"select to_stage as label,count(*) as total from chichi_pipeline_events where created_at>=? group by to_stage order by total desc",start);if e!=nil{return r,e}
 r.Converted,e=db.Select[Count](ctx,"select gateway_id as label,count(distinct scope) as total from chichi_pipeline_events where created_at>=? and to_stage=? group by gateway_id order by total desc",start,"customer");if e!=nil{return r,e}
 // Portable date grouping without pulling message contents into memory.
 // Use driver-independent date ranges, at most 90 bounded indexed count queries.
 r.Daily=[]Daily{};for i:=0;i<days;i++{d:=start.AddDate(0,0,i);v,e:=db.SelectOne[struct{Total,Sent int64}](ctx,"select count(*) as total,coalesce(sum(case when status='sent' then 1 else 0 end),0) as sent from chichi_messages where status!='erased' and created_at>=? and created_at<?",d,d.AddDate(0,0,1));if e!=nil{return r,e};r.Daily=append(r.Daily,Daily{d.Format("2006-01-02"),v.Total,v.Sent})}
 return r,nil
}
