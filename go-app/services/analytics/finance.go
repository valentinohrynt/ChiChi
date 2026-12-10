package analytics
import("context";"encoding/csv";"errors";"io";"regexp";"strconv";"strings";"time";"app/services/integrations";"go.laravel.com/cache";"go.laravel.com/db")
var currencyPattern=regexp.MustCompile("^[A-Z]{3}$")
type Invoice struct{Provider string `json:"provider"`;Reference string `json:"reference"`;PeriodStart string `json:"period_start"`;PeriodEnd string `json:"period_end"`;AmountMicroUSD int64 `db:"amount_microusd" json:"amount_microusd"`;ReportedMicroUSD int64 `json:"reported_microusd"`;ReportedCalls int64 `json:"reported_calls"`;TotalCalls int64 `json:"total_calls"`}
type Revenue struct{RequestID string `json:"request_id"`;Reference string `json:"reference"`;Currency string `json:"currency"`;BookedDate string `json:"booked_date"`;AmountMinor int64 `json:"amount_minor"`;GatewayID string `json:"gateway_id"`}
type RevenueTotal struct{GatewayID string `json:"gateway_id"`;Currency string `json:"currency"`;AmountMinor int64 `json:"amount_minor"`;Entries int64 `json:"entries"`}
func validReference(s string)bool{return strings.TrimSpace(s)==s&&len(s)>0&&len(s)<=191&&!strings.ContainsAny(s,"\r\n\x00")}
func(v Invoice)validate()error{
 if v.Provider!="openai"&&v.Provider!="openrouter"&&v.Provider!="gemini"&&v.Provider!="voyage"{return errors.New("unsupported billing provider")}
 a,e:=time.Parse("2006-01-02",v.PeriodStart);if e!=nil{return e};b,e:=time.Parse("2006-01-02",v.PeriodEnd);if e!=nil||!b.After(a)||b.Sub(a)>366*24*time.Hour||!validReference(v.Reference)||v.AmountMicroUSD<0||v.AmountMicroUSD>1000000000000{return errors.New("invalid invoice period or amount")};return nil
}
func SaveInvoices(ctx context.Context,rows []Invoice)error{
 if len(rows)==0||len(rows)>100{return errors.New("invoice batch limit 100")};for _,v:=range rows{if e:=v.validate();e!=nil{return e}}
 acquired,e:=cache.Lock("chichi:billing",30*time.Second).Run(ctx,func(ctx context.Context)error{return db.Transaction(ctx,func(ctx context.Context)error{
  for _,v:=range rows{id:=integrations.Digest(v.Provider+"|"+v.Reference);n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_billing_entries where id=? and period_start=? and period_end=? and amount_microusd=?",id,v.PeriodStart,v.PeriodEnd,v.AmountMicroUSD);if e!=nil{return e};if n==1{continue}
   // Nonoverlapping invoice periods prevent double-counted metered usage.
   n,e=db.SelectOne[int64](ctx,"select count(*) from chichi_billing_entries where provider=? and (id=? or (period_start<? and period_end>?))",v.Provider,id,v.PeriodEnd,v.PeriodStart);if e!=nil{return e};if n>0{return errors.New("duplicate reference or overlapping provider invoice period")}
   if _,e=db.Exec(ctx,"insert into chichi_billing_entries (id,provider,reference,period_start,period_end,amount_microusd,created_at) values (?,?,?,?,?,?,?)",id,v.Provider,v.Reference,v.PeriodStart,v.PeriodEnd,v.AmountMicroUSD,time.Now().UTC());e!=nil{return e}
  };return nil
 })});if e!=nil{return e};if !acquired{return errors.New("billing store busy")};return nil
}
func ParseInvoiceCSV(raw string)([]Invoice,error){
 if len(raw)>64000{return nil,errors.New("CSV too large")};r:=csv.NewReader(strings.NewReader(raw));r.FieldsPerRecord=5;header,e:=r.Read();if e!=nil||strings.Join(header,",")!="provider,reference,period_start,period_end,amount_microusd"{return nil,errors.New("invalid CSV header")}
 out:=[]Invoice{};for{v,e:=r.Read();if e==io.EOF{break};if e!=nil||len(out)>=100{return nil,errors.New("invalid CSV or row limit")};amount,e:=strconv.ParseInt(v[4],10,64);if e!=nil{return nil,e};row:=Invoice{Provider:v[0],Reference:v[1],PeriodStart:v[2],PeriodEnd:v[3],AmountMicroUSD:amount};if e=row.validate();e!=nil{return nil,e};out=append(out,row)};return out,nil
}
func Invoices(ctx context.Context)([]Invoice,error){
 rows,e:=db.Select[Invoice](ctx,"select provider,reference,period_start,period_end,amount_microusd from chichi_billing_entries order by period_start desc limit 100");if e!=nil{return nil,e}
 for i:=range rows{v:=&rows[i];a,_:=time.Parse("2006-01-02",v.PeriodStart);b,_:=time.Parse("2006-01-02",v.PeriodEnd);m,e:=db.SelectOne[struct{Reported,ReportedCalls,TotalCalls int64}](ctx,"select coalesce(sum(reported_cost_microusd),0) as reported,count(reported_cost_microusd) as reported_calls,count(*) as total_calls from chichi_ai_usage where provider=? and created_at>=? and created_at<?",v.Provider,a,b);if e!=nil{return nil,e};v.ReportedMicroUSD=m.Reported;v.ReportedCalls=m.ReportedCalls;v.TotalCalls=m.TotalCalls}
 return rows,nil
}
func RecordRevenue(ctx context.Context,v Revenue,confirmation string)error{
 if confirmation!="VERIFIED"||len(v.RequestID)>64||!validReference(v.Reference)||!currencyPattern.MatchString(v.Currency)||v.AmountMinor==0||v.AmountMinor>1000000000000||v.AmountMinor< -1000000000000{return errors.New("verified reference, currency and amount required")}
 d,e:=time.Parse("2006-01-02",v.BookedDate);if e!=nil||d.After(time.Now().UTC()){return errors.New("invalid booked date")}
 type request struct{Scope,GatewayID,Status string};r,e:=db.SelectOne[request](ctx,"select scope,gateway_id,status from chichi_requests where id=?",v.RequestID);if e!=nil||r.Status!="confirmed"{return errors.New("confirmed business request required")}
 acquired,e:=cache.Lock("chichi:conversation:"+r.Scope,30*time.Second).Run(ctx,func(ctx context.Context)error{
  n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_messages where scope=? and status!='erased'",r.Scope);if e!=nil||n==0{return errors.New("conversation unavailable")}
  id:=integrations.Digest(v.Currency+"|"+v.Reference);same,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_revenue_entries where id=? and request_id=? and amount_minor=? and booked_date=?",id,v.RequestID,v.AmountMinor,v.BookedDate);if e!=nil{return e};if same==1{return nil}
  _,e=db.Exec(ctx,"insert into chichi_revenue_entries (id,request_id,scope,gateway_id,reference,currency,amount_minor,booked_date,created_at) values (?,?,?,?,?,?,?,?,?)",id,v.RequestID,r.Scope,r.GatewayID,v.Reference,v.Currency,v.AmountMinor,v.BookedDate,time.Now().UTC());return e
 });if e!=nil{return e};if !acquired{return errors.New("conversation busy")};return nil
}
func RevenueReport(ctx context.Context)([]Revenue,[]RevenueTotal,error){
 rows,e:=db.Select[Revenue](ctx,"select request_id,reference,currency,booked_date,amount_minor,gateway_id from chichi_revenue_entries order by booked_date desc,created_at desc limit 100");if e!=nil{return nil,nil,e};start:=time.Now().UTC().AddDate(0,0,-29).Format("2006-01-02");totals,e:=db.Select[RevenueTotal](ctx,"select gateway_id,currency,coalesce(sum(amount_minor),0) as amount_minor,count(*) as entries from chichi_revenue_entries where booked_date>=? group by gateway_id,currency order by gateway_id,currency",start);return rows,totals,e
}
