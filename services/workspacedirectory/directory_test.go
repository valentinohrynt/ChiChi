package workspacedirectory
import"testing"
func TestDirectory(t *testing.T){v,e:=Parse(`[{"name":"shop","url":"https://shop.example.com"}]`);if e!=nil||len(v)!=1||v[0].URL!="https://shop.example.com/admin"{t.Fatal(v,e)};for _,s:=range []string{`[{"name":"x","url":"javascript:alert(1)"}]`,`[{"name":"x","url":"https://user:pass@example.com"}]`}{if _,e:=Parse(s);e==nil{t.Fatal("unsafe URL accepted")}}}
