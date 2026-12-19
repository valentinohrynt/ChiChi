package vector

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "math"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "regexp"
 "strings"
 "time"
 "app/services/gateways"
 "app/services/runtimeoptions"
 "go.laravel.com/cache"
 "go.laravel.com/db"
)
const dimension=1024
type Config struct{Enabled bool; VoyageKey,Model,QdrantURL,QdrantKey,Collection,Revision string; Transport http.RoundTripper}
type Offering struct{
 ID int64
 SKU,Kind,Name,Category,Description,Currency string
 PriceMinor,Stock *int64
 ImageHash *string
 ImageSHA256 *string `db:"image_sha256" json:"image_sha256,omitempty"`
 NormalizedSHA256 *string `db:"normalized_sha256" json:"normalized_sha256,omitempty"`
 PHash *string `db:"phash" json:"phash,omitempty"`
 DHash *string `db:"dhash" json:"dhash,omitempty"`
}
type ledger struct{Fingerprint,Version string}
var namePattern=regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")
var hashPattern=regexp.MustCompile("^[a-f0-9]{64}$")
func digest(v string)string{h:=sha256.Sum256([]byte(v));return hex.EncodeToString(h[:])}
func(c Config) version()string{return digest(c.Model+"|"+c.Revision+"|1024|"+c.Collection)}
func(c Config) path()string{return "/collections/"+c.Collection+"_"+c.version()[:20]}
func(c Config) valid()bool{
 u,e:=url.Parse(c.QdrantURL)
 return c.Enabled&&c.VoyageKey!=""&&c.Model!=""&&namePattern.MatchString(c.Collection)&&e==nil&&u.Hostname()!=""&&(u.Scheme=="https"||u.Scheme=="http")&&u.User==nil&&u.RawQuery==""&&u.Fragment==""
}
func request(ctx context.Context,method,endpoint,key,header string,data any,out any,timeout time.Duration)(int,error){
 var body io.Reader
 if data!=nil{raw,e:=json.Marshal(data);if e!=nil{return 0,e};body=bytes.NewReader(raw)}
 req,e:=http.NewRequestWithContext(ctx,method,endpoint,body);if e!=nil{return 0,e}
 if data!=nil{req.Header.Set("Content-Type","application/json")};req.Header.Set("Accept","application/json")
 if key!=""{req.Header.Set(header,key)}
 client:=&http.Client{Timeout:timeout,CheckRedirect:func(*http.Request,[]*http.Request)error{return errors.New("redirect denied")}}
 res,e:=client.Do(req);if e!=nil{return 0,errors.New("vector service unavailable")};defer res.Body.Close()
 raw,e:=io.ReadAll(io.LimitReader(res.Body,2*1024*1024+1));if e!=nil||len(raw)>2*1024*1024{return res.StatusCode,errors.New("invalid vector response")}
 if res.StatusCode<200||res.StatusCode>=300{return res.StatusCode,fmt.Errorf("vector HTTP %d",res.StatusCode)}
 if json.Unmarshal(raw,out)!=nil{return res.StatusCode,errors.New("invalid vector response")}
 return res.StatusCode,nil
}
func(c Config) embed(ctx context.Context,text string,a *gateways.Attachment,query bool)([]float64,error){
 if !c.valid(){return nil,errors.New("vector service disabled or invalid")}
 var content map[string]any
 if a!=nil{
  checked,e:=gateways.ValidateAttachment(a.Bytes,"image");if e!=nil{return nil,e}
  content=map[string]any{"type":"image_base64","image_base64":"data:"+checked.MIME+";base64,"+base64.StdEncoding.EncodeToString(checked.Bytes)}
 }else{
  text=strings.TrimSpace(text);if text==""||len([]rune(text))>1000{return nil,errors.New("invalid semantic query")}
  content=map[string]any{"type":"text","text":text}
 }
 mode:="document";timeout:=30*time.Second;if query{mode="query";timeout=8*time.Second}
 payload:=map[string]any{"model":c.Model,"input_type":mode,"truncation":false,"inputs":[]any{map[string]any{"content":[]any{content}}}}
 var out struct{Data []struct{Embedding []float64}}
 _,e:=request(ctx,"POST","https://api.voyageai.com/v1/multimodalembeddings","Bearer "+c.VoyageKey,"Authorization",payload,&out,timeout)
 if e!=nil||len(out.Data)!=1||len(out.Data[0].Embedding)!=dimension{return nil,errors.New("embedding unavailable or dimension mismatch")}
 norm:=0.0;for _,x:=range out.Data[0].Embedding{if math.IsNaN(x)||math.IsInf(x,0){return nil,errors.New("invalid embedding")};norm+=x*x}
 if norm<=0||math.IsInf(norm,0){return nil,errors.New("invalid embedding norm")}
 return out.Data[0].Embedding,nil
}
type qresponse struct{Status string;Result json.RawMessage}
func(c Config) q(ctx context.Context,method,path string,body any)(qresponse,int,error){
 var out qresponse
 if !c.valid(){return out,0,errors.New("vector service disabled or invalid")}
 status,e:=request(ctx,method,strings.TrimRight(c.QdrantURL,"/")+path,c.QdrantKey,"api-key",body,&out,5*time.Second)
 if e==nil&&out.Status!="ok"{e=errors.New("Qdrant unconfirmed")}
 return out,status,e
}
func(c Config) Setup(ctx context.Context)error{
 r,status,e:=c.q(ctx,"GET",c.path(),nil)
 if status==404{_,_,e=c.q(ctx,"PUT",c.path(),map[string]any{"vectors":map[string]any{"size":dimension,"distance":"Cosine"}});return e}
 if e!=nil{return e}
 var v struct{Config struct{Params struct{Vectors struct{Size int;Distance string}}}}
 if json.Unmarshal(r.Result,&v)!=nil||v.Config.Params.Vectors.Size!=dimension||v.Config.Params.Vectors.Distance!="Cosine"{return errors.New("incompatible Qdrant collection")}
 return nil
}
func text(r Offering)string{s:=[]rune(strings.Join([]string{r.SKU,r.Name,r.Category,r.Kind,r.Description}," | "));if len(s)>1000{s=s[:1000]};return string(s)}
func(c Config) fingerprint(r Offering)string{h:="";if r.ImageHash!=nil{h=*r.ImageHash};return digest(text(r)+"|"+h+"|"+c.version())}
func pointID(id int64)string{h:=digest(fmt.Sprintf("chichi-go-offering:%d",id));return h[:8]+"-"+h[8:12]+"-4"+h[13:16]+"-8"+h[17:20]+"-"+h[20:32]}
func imageFile(hash string)(gateways.Attachment,error){
 if !hashPattern.MatchString(hash){return gateways.Attachment{},errors.New("invalid image hash")}
 f,e:=os.Open(filepath.Join("storage","app","private","catalog",hash));if e!=nil{return gateways.Attachment{},e};defer f.Close()
 raw,e:=io.ReadAll(io.LimitReader(f,gateways.MaxAttachment+1));if e!=nil||digest(string(raw))!=hash{return gateways.Attachment{},errors.New("image checksum mismatch")}
 return gateways.ValidateAttachment(raw,"image")
}
func AttachImage(ctx context.Context,sku,path string)error{
 file,e:=os.Open(path);if e!=nil{return e};defer file.Close()
 raw,e:=io.ReadAll(io.LimitReader(file,gateways.MaxAttachment+1));if e!=nil{return e}
 return AttachBytes(ctx,sku,raw)
}
func StoreImage(raw []byte)(string,error){
 if _,e:=gateways.ValidateAttachment(raw,"image");e!=nil{return "",e}
 var e error
 hash:=digest(string(raw));dir:=filepath.Join("storage","app","private","catalog");if e=os.MkdirAll(dir,0700);e!=nil{return "",e}
 target:=filepath.Join(dir,hash);if e=os.WriteFile(target,raw,0600);e!=nil{return "",e};return hash,nil
}
func AttachBytes(ctx context.Context,sku string,raw []byte)error{
 if runtimeoptions.Get("CHICHI_VISUAL_HASH_SEARCH_ENABLED")=="true"{_,e:=AttachVisualImage(ctx,sku,raw,ImageLimits{});return e}
 hash,e:=StoreImage(raw);if e!=nil{return e}
 r,e:=db.Exec(ctx,"update chichi_offerings set image_hash=?,updated_at=? where sku=?",hash,time.Now().UTC(),sku);if e!=nil{return e};n,e:=r.RowsAffected();if e!=nil||n!=1{return errors.New("SKU not found")};return nil
}
const columns="id,sku,kind,name,category,description,price_minor,currency,stock,image_hash"
func(c Config) Index(ctx context.Context,limit int,force bool)(int,error){
 if limit<1||limit>100{return 0,errors.New("index limit 1–100")}
 done:=0
 acquired,e:=cache.Lock("chichi:vector-index",2*time.Hour).Run(ctx,func(ctx context.Context)error{
  if e:=c.Setup(ctx);e!=nil{return e}
  last:=int64(0)
  for done<limit{
   rows,e:=db.Select[Offering](ctx,"select "+columns+" from chichi_offerings where published=? and id>? order by id limit 100",true,last);if e!=nil{return e};if len(rows)==0{break}
   for _,r:=range rows{last=r.ID;fp:=c.fingerprint(r)
    old,e:=db.Select[ledger](ctx,"select fingerprint,version from chichi_vectors where offering_id=?",r.ID);if e!=nil{return e}
    if !force&&len(old)==1&&old[0].Fingerprint==fp&&old[0].Version==c.version(){continue}
    var a *gateways.Attachment
    if r.ImageHash!=nil{x,e:=imageFile(*r.ImageHash);if e!=nil{return e};a=&x}
    v,e:=c.embed(ctx,text(r),a,false);if e!=nil{return e}
    point:=map[string]any{"id":pointID(r.ID),"vector":v,"payload":map[string]any{"offering_id":r.ID,"fingerprint":fp,"version":c.version()}}
    if _,_,e=c.q(ctx,"PUT",c.path()+"/points?wait=true",map[string]any{"points":[]any{point}});e!=nil{return e}
    if _,e=db.Table("chichi_vectors").Upsert(ctx,[]db.Values{{"offering_id":r.ID,"fingerprint":fp,"version":c.version(),"updated_at":time.Now().UTC()}},[]string{"offering_id"},[]string{"fingerprint","version","updated_at"});e!=nil{return e}
    done++;if done>=limit{break}
   }
  }
  return nil
 })
 if e!=nil{return done,e};if !acquired{return done,errors.New("index already running")};return done,nil
}
func(c Config) Search(ctx context.Context,query string,a *gateways.Attachment)([]Offering,error){
 v,e:=c.embed(ctx,query,a,true);if e!=nil{return nil,e}
 res,_,e:=c.q(ctx,"POST",c.path()+"/points/query",map[string]any{"query":v,"limit":30,"score_threshold":0.35,"with_payload":true});if e!=nil{return nil,e}
 var result struct{Points []struct{Score float64;Payload struct{OfferingID int64 `json:"offering_id"`;Fingerprint,Version string}}}
 if json.Unmarshal(res.Result,&result)!=nil{return nil,errors.New("invalid search response")}
 out:=[]Offering{};seen:=map[int64]bool{}
 for _,p:=range result.Points{if p.Score<0.35||p.Payload.Version!=c.version()||seen[p.Payload.OfferingID]{continue}
  rows,e:=db.Select[Offering](ctx,"select "+columns+" from chichi_offerings where id=? and published=?",p.Payload.OfferingID,true);if e!=nil{return nil,e}
  if len(rows)!=1||c.fingerprint(rows[0])!=p.Payload.Fingerprint{continue}
  out=append(out,rows[0]);seen[p.Payload.OfferingID]=true;if len(out)==5{break}
 }
 return out,nil
}
