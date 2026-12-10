package automation
import("testing";"time")
func TestCron(t *testing.T){c,e:=parseCron("*/15 9-17 * * 1-5");if e!=nil{t.Fatal(e)};now:=time.Date(2026,12,10,9,17,0,0,time.UTC);if got:=c.latest(now,now.Add(-time.Hour));got.Minute()!=15{t.Fatal(got)};if _,e=parseCron("*/0 * * * *");e==nil{t.Fatal("invalid interval")}}
