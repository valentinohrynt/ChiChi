package inbox
import("context";"regexp";"strings";"time";"unicode/utf8";"app/services";"app/services/requests";"go.laravel.com/crypt";"go.laravel.com/db")
var redact=regexp.MustCompile("(?i)[a-z0-9._%+-]+@[a-z0-9.-]+[.][a-z]{2,}|[+]?[0-9][0-9 .-]{7,}[0-9]")
func clip(s string,n int)string{if utf8.RuneCountInString(s)<=n{return s};return string([]rune(s)[:n])}
func OlderContext(ctx context.Context,r Row)(string,error){
 if !services.From(ctx).MemoryEnabled{return "",nil}
 boundary,e:=transactionBoundary(ctx,r);if e!=nil{return "",e}
 rows,e:=db.Select[Row](ctx,"select * from chichi_messages where scope=? and id<? and id>=? and status='sent' and private_source is null and remote_change is null and outgoing_change is null and created_at>=? and created_at<? order by id desc limit 12",r.Scope,r.ID,boundary,r.CreatedAt.Add(-30*24*time.Hour),r.CreatedAt.Add(-30*time.Minute));if e!=nil{return "",e}
 parts:=[]string{};for i:=len(rows)-1;i>=0;i--{x:=rows[i];m,e:=x.Message(ctx);if e!=nil{return "",e};if _,_,ok:=requests.Command(m.Text);ok{continue};if x.Answer!=nil{a,e:=crypt.DecryptString(ctx,*x.Answer);if e!=nil{return "",e};if strings.Contains(a,"CONFIRM "){continue}}
 text:=m.Text;if x.Transcript!=nil{t,e:=crypt.DecryptString(ctx,*x.Transcript);if e!=nil{return "",e};text+=" "+t};parts=append(parts,"Customer: "+clip(redact.ReplaceAllString(text,"[redacted]"),200))
 };return clip(strings.Join(parts,"\n"),2000),nil
}
func Prune(ctx context.Context)error{
 days:=services.From(ctx).RetentionDays;if days<1||days>3650{return nil}
 type candidate struct{ID int64;Scope string}
 cutoff:=time.Now().UTC().Add(-time.Duration(days)*24*time.Hour)
 rows,e:=db.Select[candidate](ctx,"select max(id) as id,scope from chichi_messages where status!='erased' group by scope having max(created_at)<? order by max(created_at) limit 30",cutoff);if e!=nil{return e}
 for _,r:=range rows{_ = eraseBefore(ctx,r.ID,cutoff)};return nil
}

// Keep the transaction receipt and subsequent turns, but stop injecting the
// previous shopping context after submission (including uncertain outcomes).
// Explicit quoted references are resolved separately.
func transactionBoundary(ctx context.Context,r Row)(int64,error){
 if !services.From(ctx).ContextBoundaries{return 0,nil}
 return db.SelectOne[int64](ctx,"select coalesce(max(confirmation_message_id),0) from chichi_requests where scope=? and confirmation_message_id<? and status in ('received','processing','confirmed','unknown','rejected')",r.Scope,r.ID)
}
