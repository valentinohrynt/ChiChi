package datasource
import("strings";"testing")
func TestRESTCompleteSnapshot(t *testing.T){
 a,e:=parseREST(strings.NewReader(`{"complete":true,"items":[{"sku":"A1","name":"Item","price":"1000.00"}]}`));if e!=nil{t.Fatal(e)}
 if _,e=mapREST(a,Mapping{SKU:"sku",Name:"name",Price:"price",DefaultCurrency:"IDR",DefaultCategory:"General"});e!=nil{t.Fatal(e)}
 if _,e=parseREST(strings.NewReader(`{"complete":false,"items":[{"sku":"A1"}]}`));e==nil{t.Fatal("partial snapshot accepted")}
 if _,e=mapREST(a,Mapping{SKU:"sku",Name:"missing"});e==nil{t.Fatal("missing field accepted")}
}
