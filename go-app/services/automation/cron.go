package automation
import("errors";"strconv";"strings";"time")
type cronField struct{values map[int]bool;any bool}
type cronSpec struct{minute,hour,day,month,weekday cronField}
func parseField(raw string,min,max int)(cronField,error){
 f:=cronField{values:map[int]bool{},any:raw=="*"};for _,part:=range strings.Split(raw,","){if part==""{return f,errors.New("empty cron field")};span,stepRaw,hasStep:=strings.Cut(part,"/");step:=1;if hasStep{v,e:=strconv.Atoi(stepRaw);if e!=nil||v<1||v>max-min+1{return f,errors.New("invalid cron step")};step=v}
 lo,hi:=min,max;if span!="*"{a,b,ranged:=strings.Cut(span,"-");v,e:=strconv.Atoi(a);if e!=nil{return f,errors.New("invalid cron value")};lo=v;hi=v;if ranged{hi,e=strconv.Atoi(b);if e!=nil{return f,errors.New("invalid cron range")}}else if hasStep{hi=max}}
 if lo<min||hi>max||lo>hi{return f,errors.New("cron value out of range")};for v:=lo;v<=hi;v+=step{f.values[v]=true}}
 return f,nil
}
func parseCron(raw string)(cronSpec,error){var c cronSpec;if len(raw)>100{return c,errors.New("cron expression too long")};p:=strings.Fields(raw);if len(p)!=5{return c,errors.New("cron requires minute hour day month weekday (UTC)")};var e error
 for i,v:=range []struct{f *cronField;lo,hi int}{{&c.minute,0,59},{&c.hour,0,23},{&c.day,1,31},{&c.month,1,12},{&c.weekday,0,6}}{*v.f,e=parseField(p[i],v.lo,v.hi);if e!=nil{return c,e}};return c,nil
}
func(c cronSpec)match(t time.Time)bool{
 day,dow:=c.day.values[t.Day()],c.weekday.values[int(t.Weekday())];dayMatch:=day&&dow;if !c.day.any&&!c.weekday.any{dayMatch=day||dow}
 return c.minute.values[t.Minute()]&&c.hour.values[t.Hour()]&&c.month.values[int(t.Month())]&&dayMatch
}
// Resume the most recent slot (up to 24h), not an unbounded catch-up backlog.
func(c cronSpec)latest(now,enabledAt time.Time)time.Time{t:=now.UTC().Truncate(time.Minute);for i:=0;i<1440&&!t.Before(enabledAt);i++{if c.match(t){return t};t=t.Add(-time.Minute)};return time.Time{}}
