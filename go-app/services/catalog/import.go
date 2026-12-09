package catalog
import(
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "math/big"
 "regexp"
 "strings"
 "time"
 "unicode/utf8"
 "go.laravel.com/db"
)
type Item struct{
 ImageRef *string `json:"image_ref,omitempty"`
 SKU string `json:"sku"`; Kind string `json:"kind"`; Name string `json:"name"`; Category string `json:"category"`; Description *string `json:"description"`
 Price *json.Number `json:"price"`; Currency string `json:"currency"`; Stock *int64 `json:"stock"`; Published bool `json:"published"`
}
type Knowledge struct{Slug string `json:"slug"`;Title string `json:"title"`;Body string `json:"body"`;Published bool `json:"published"`}
type Snapshot struct{Offerings []Item `json:"offerings"`;Knowledge []Knowledge `json:"knowledge"`}
var currency=regexp.MustCompile("^[A-Z]{3}$")
var decimal=regexp.MustCompile("^[0-9]{1,16}([.][0-9]{1,2})?$")
func minor(n *json.Number)(*int64,error){
 if n==nil{return nil,nil};if !decimal.MatchString(n.String()){return nil,errors.New("invalid exact price")}
 r,ok:=new(big.Rat).SetString(n.String());if !ok{return nil,errors.New("invalid price")};r.Mul(r,big.NewRat(100,1));if !r.IsInt()||!r.Num().IsInt64(){return nil,errors.New("price out of range")};v:=r.Num().Int64();return &v,nil
}
func valid(s string,max int)bool{return strings.TrimSpace(s)!=""&&utf8.ValidString(s)&&utf8.RuneCountInString(s)<=max}
func Import(ctx context.Context,raw []byte)(int,int,error){return importSnapshot(ctx,raw,"",false)}
func ImportSource(ctx context.Context,raw []byte,source string)(int,int,error){if source==""{return 0,0,errors.New("source required")};return importSnapshot(ctx,raw,source,true)}
func importSnapshot(ctx context.Context,raw []byte,source string,complete bool)(int,int,error){
 var data Snapshot
 if len(raw)>16*1024*1024{return 0,0,errors.New("snapshot too large")}
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields();if err:=d.Decode(&data);err!=nil{return 0,0,errors.New("invalid catalog JSON")}
 if d.Decode(new(any))!=io.EOF||len(data.Offerings)+len(data.Knowledge)>20000{return 0,0,errors.New("invalid snapshot")}
 if source!=""&&(len(data.Knowledge)>0||len(data.Offerings)==0){return 0,0,errors.New("empty or invalid source snapshot")}
 now:=time.Now().UTC();items:=[]db.Values{};knowledge:=[]db.Values{};seen:=map[string]bool{}
 for _,o:=range data.Offerings{
  if o.ImageRef!=nil&&(source==""||!valid(*o.ImageRef,2048)){return 0,0,errors.New("invalid source image reference")}
  desc:="";if o.Description!=nil{desc=*o.Description}
  price,err:=minor(o.Price)
  if err!=nil||!valid(o.SKU,100)||seen["o:"+o.SKU]||!valid(o.Name,255)||!valid(o.Category,255)||!currency.MatchString(o.Currency)||(o.Kind!="product"&&o.Kind!="service")||len(desc)>4000||(o.Stock!=nil&&(*o.Stock<0||*o.Stock>2147483647)){return 0,0,errors.New("invalid offering")}
  seen["o:"+o.SKU]=true;items=append(items,db.Values{"image_ref":o.ImageRef,"sku":o.SKU,"kind":o.Kind,"name":o.Name,"category":o.Category,"description":desc,"price_minor":price,"currency":o.Currency,"stock":o.Stock,"published":o.Published,"created_at":now,"updated_at":now})
 }
 for _,k:=range data.Knowledge{
  if !valid(k.Slug,100)||seen["k:"+k.Slug]||!valid(k.Title,255)||!valid(k.Body,4000){return 0,0,errors.New("invalid knowledge entry")}
  seen["k:"+k.Slug]=true;knowledge=append(knowledge,db.Values{"slug":k.Slug,"title":k.Title,"body":k.Body,"published":k.Published,"created_at":now,"updated_at":now})
 }
 err:=db.Transaction(ctx,func(ctx context.Context)error{
  if complete{if _,e:=db.Exec(ctx,"update chichi_offerings set published=?,updated_at=? where source_id=?",false,now,source);e!=nil{return e}}
  for _,r:=range items{
   type owner struct{SourceID *string;ImageRef *string}
   rows,e:=db.Select[owner](ctx,"select source_id,image_ref from chichi_offerings where sku=?",r["sku"]);if e!=nil{return e}
   if len(rows)==0{var sourceValue any;if source!=""{sourceValue=source};if _,e=db.Exec(ctx,"insert into chichi_offerings (sku,kind,name,category,description,price_minor,currency,stock,published,source_id,image_ref,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?,?)",r["sku"],r["kind"],r["name"],r["category"],r["description"],r["price_minor"],r["currency"],r["stock"],r["published"],sourceValue,r["image_ref"],now,now);e!=nil{return e};continue}
   ownerID:="";if rows[0].SourceID!=nil{ownerID=*rows[0].SourceID};if ownerID!=source{return errors.New("SKU belongs to another source")}
   args:=[]any{r["kind"],r["name"],r["category"],r["description"],r["price_minor"],r["currency"],r["stock"],r["published"],now,r["sku"]}
   q:="update chichi_offerings set kind=?,name=?,category=?,description=?,price_minor=?,currency=?,stock=?,published=?,updated_at=? where sku=?"
   if source==""{q+=" and source_id is null"}else{ref,_:=r["image_ref"].(*string);old:=rows[0].ImageRef;changed:=old==nil&&ref!=nil||old!=nil&&ref==nil||old!=nil&&ref!=nil&&*old!=*ref;if changed{q=strings.Replace(q,"updated_at=?","image_hash=null,image_ref=?,updated_at=?",1);args=append(append(append([]any{},args[:7]...),ref),args[7:]...)};q+=" and source_id=?";args=append(args,source)}
   result,e:=db.Exec(ctx,q,args...);if e!=nil{return e};n,e:=result.RowsAffected();if e!=nil||n!=1{return errors.New("catalog owner changed")}
  }
  for _,r:=range knowledge{if _,e:=db.Table("chichi_knowledge").Upsert(ctx,[]db.Values{r},[]string{"slug"},[]string{"title","body","published","updated_at"});e!=nil{return e}}
  return nil
 })
 return len(items),len(knowledge),err
}
