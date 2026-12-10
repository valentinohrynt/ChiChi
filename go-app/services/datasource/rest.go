package datasource
import("context";"encoding/json";"errors";"io";"net/http";"net/url";"bytes";"sort";"strconv";"strings";"time";"app/services/catalog")
type restEnvelope struct{Complete bool `json:"complete"`;Items []map[string]json.RawMessage `json:"items"`}
func(c Config) validateREST()error{
 u,e:=url.Parse(c.Host);if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.Fragment!=""||u.RawQuery!=""||len(c.Host)>2048||len(c.Password)>4096||c.Username!=""||c.Database!=""{return errors.New("REST requires fixed HTTPS endpoint without embedded credentials or query")}
 if (c.Approved||c.Enabled)&&c.View!="items"{return errors.New("REST view must be items")};return nil
}
func(c Config) fetchREST(ctx context.Context)(restEnvelope,error){
 var out restEnvelope;if e:=c.Validate();e!=nil{return out,e}
 ctx,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel()
 req,e:=http.NewRequestWithContext(ctx,"GET",c.Host,nil);if e!=nil{return out,errors.New("invalid endpoint")}
 req.Header.Set("Accept","application/json");if c.Password!=""{req.Header.Set("Authorization","Bearer "+c.Password)}
 client:=&http.Client{Timeout:20*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return errors.New("redirect denied")}}
 res,e:=client.Do(req);if e!=nil{return out,errors.New("REST connection failed")};defer res.Body.Close()
 if res.StatusCode!=200{return out,errors.New("REST request rejected")}
 return parseREST(res.Body)
}
func parseREST(r io.Reader)(restEnvelope,error){
 var out restEnvelope
 raw,e:=io.ReadAll(io.LimitReader(r,16*1024*1024+1));if e!=nil||len(raw)>16*1024*1024{return out,errors.New("REST response too large")}
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields();if d.Decode(&out)!=nil||d.Decode(new(any))!=io.EOF||!out.Complete||len(out.Items)==0||len(out.Items)>20000{return out,errors.New("incomplete REST snapshot")};return out,nil
}
func scalar(raw json.RawMessage)(string,bool,error){
 if len(raw)==0||string(raw)=="null"{return "",false,nil}
 var s string;if json.Unmarshal(raw,&s)==nil{return s,true,nil}
 var n json.Number;if json.Unmarshal(raw,&n)==nil&&n.String()!=""{return n.String(),true,nil};return "",false,errors.New("mapped value must be scalar text or number")
}
func(c Config) discoverREST(ctx context.Context)([]View,error){
 a,e:=c.fetchREST(ctx);if e!=nil{return nil,e};keys:=map[string]bool{}
 for _,r:=range a.Items{for k,v:=range r{if !ident.MatchString(k){continue};if _,_,e:=scalar(v);e==nil{keys[k]=true};if len(keys)>200{return nil,errors.New("too many fields")}}}
 names:=[]string{};for k:=range keys{names=append(names,k)};sort.Strings(names);v:=View{Name:"items",Columns:[]Column{}};for _,k:=range names{v.Columns=append(v.Columns,Column{Name:k,Type:"scalar"})};return []View{v},nil
}
func(c Config) snapshotREST(ctx context.Context)([]byte,error){
 a,e:=c.fetchREST(ctx);if e!=nil{return nil,e};raw,e:=mapREST(a,c.Mapping);if e!=nil{return nil,e};var s catalog.Snapshot;if json.Unmarshal(raw,&s)!=nil{return nil,errors.New("invalid snapshot")};for _,x:=range s.Offerings{if x.ImageRef!=nil&&!c.validImage(*x.ImageRef){return nil,errors.New("invalid mapped image reference")}};return raw,nil
}
func mapREST(a restEnvelope,m Mapping)([]byte,error){
 s:=catalog.Snapshot{Offerings:[]catalog.Item{}}
 for _,r:=range a.Items{
  values:=[]string{};valid:=[]bool{}
  for _,k:=range []string{m.SKU,m.Name,m.Category,m.Description,m.Price,m.Stock,m.Currency,m.Kind,m.Image}{if k==""{values=append(values,"");valid=append(valid,false);continue};raw,ok:=r[k];if !ok{return nil,errors.New("mapped REST field missing")};v,p,e:=scalar(raw);if e!=nil{return nil,e};values=append(values,v);valid=append(valid,p)}
  x:=catalog.Item{SKU:values[0],Name:values[1],Category:m.DefaultCategory,Currency:m.DefaultCurrency,Kind:"product",Published:true}
  if strings.TrimSpace(x.SKU)==""||strings.TrimSpace(x.Name)==""{return nil,errors.New("missing SKU or name")}
  if valid[2]{x.Category=values[2]};if valid[3]{v:=values[3];x.Description=&v};if valid[4]{n:=json.Number(values[4]);x.Price=&n};if valid[5]{n,e:=strconv.ParseInt(values[5],10,64);if e!=nil{return nil,errors.New("invalid stock")};x.Stock=&n};if valid[6]{x.Currency=values[6]};if valid[7]{x.Kind=values[7]}
  if valid[8]&&values[8]!=""{v:=values[8];x.ImageRef=&v};s.Offerings=append(s.Offerings,x)
 };return json.Marshal(s)
}
