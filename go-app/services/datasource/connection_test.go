package datasource
import("context";"database/sql";"encoding/json";"os";"path/filepath";"testing";"app/services/catalog")
func TestReadonlySQLiteSnapshot(t *testing.T){
 dir:=t.TempDir();previous,e:=os.Getwd();if e!=nil{t.Fatal(e)};if e=os.Chdir(dir);e!=nil{t.Fatal(e)};defer os.Chdir(previous)
 if e=os.MkdirAll(filepath.Join("storage","imports"),0700);e!=nil{t.Fatal(e)}
 source,e:=sql.Open("sqlite",filepath.Join("storage","imports","catalog.db"));if e!=nil{t.Fatal(e)}
 _,e=source.Exec("create table products (sku text, name text, price text, stock integer, photo text); insert into products values ('A001','Item','12500.00',4,'a.jpg'); create view public_catalog as select * from products");source.Close();if e!=nil{t.Fatal(e)}
 c:=Config{Driver:"sqlite",Database:"catalog.db",View:"public_catalog",Mapping:Mapping{SKU:"sku",Name:"name",Price:"price",Stock:"stock",Image:"photo",DefaultCurrency:"IDR",DefaultCategory:"General"},Approved:true,Enabled:true}
 if e=c.Test(context.Background());e!=nil{t.Fatal(e)}
 views,e:=c.Discover(context.Background());if e!=nil||len(views)!=1||views[0].Name!="public_catalog"{t.Fatal(views,e)}
 raw,e:=c.Snapshot(context.Background());if e!=nil{t.Fatal(e)}
 var s catalog.Snapshot;if e=json.Unmarshal(raw,&s);e!=nil||len(s.Offerings)!=1||s.Offerings[0].SKU!="A001"||s.Offerings[0].Price==nil||s.Offerings[0].Price.String()!="12500.00"||s.Offerings[0].ImageRef==nil||*s.Offerings[0].ImageRef!="a.jpg"{t.Fatal(string(raw),e)}
 c.View="products";if _,e=c.Snapshot(context.Background());e==nil{t.Fatal("table accepted")}
 c.View="public_catalog";c.Mapping.SKU="sku;drop table products";if c.Validate()==nil{t.Fatal("identifier injection accepted")}
 c.Database="../catalog.db";if c.Validate()==nil{t.Fatal("path traversal accepted")}
}
func TestRemoteRequiresTLS(t *testing.T){c:=Config{Driver:"mysql",Host:"db.example.com",Port:3306,Database:"catalog",Username:"reader"};if c.Validate()==nil{t.Fatal("remote plaintext accepted")};c.TLS=true;if c.Validate()!=nil{t.Fatal("valid TLS config rejected")}}
