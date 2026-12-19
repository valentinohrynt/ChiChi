package datasource
import("context";"errors";"io";"net";"net/http";"net/url";"os";"path/filepath";"regexp";"strings";"time";"app/services/vector";"app/services/gateways";"app/services/runtimeoptions";"go.laravel.com/db";"go.laravel.com/cache";"go.laravel.com/queue")
var imageName=regexp.MustCompile("^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,150}[.](jpg|jpeg|png|webp)$")
func validOrigin(s string)bool{u,e:=url.Parse(s);return e==nil&&u.Scheme=="https"&&u.Hostname()!=""&&u.User==nil&&u.RawQuery==""&&u.Fragment==""&&(u.Path==""||u.Path=="/")&&(u.Port()==""||u.Port()=="443")}
func(c Config) validImage(s string)bool{
 if len(s)>2048{return false};if c.ImageOrigin==""{return imageName.MatchString(s)}
 if !validOrigin(c.ImageOrigin){return false};o,_:=url.Parse(c.ImageOrigin);u,e:=url.Parse(s);return e==nil&&u.Scheme=="https"&&strings.EqualFold(u.Hostname(),o.Hostname())&&(u.Port()==""||u.Port()=="443")&&u.User==nil&&u.Fragment==""&&u.RawQuery==""&&u.Path!=""
}
func(c Config) loadImage(ctx context.Context,id,ref string)([]byte,error){
 if !sourceID.MatchString(id)||!c.validImage(ref){return nil,errors.New("unapproved image reference")}
 var r io.ReadCloser
 if c.ImageOrigin==""{
  root,e:=filepath.Abs(filepath.Join("storage","imports","images",id));if e!=nil{return nil,e};resolved,e:=filepath.EvalSymlinks(root);if e!=nil||resolved!=root{return nil,errors.New("image directory missing or symlinked")}
  path,e:=filepath.EvalSymlinks(filepath.Join(root,ref));if e!=nil||path!=filepath.Join(root,ref){return nil,errors.New("image unavailable")}
  info,e:=os.Stat(path);if e!=nil||!info.Mode().IsRegular(){return nil,errors.New("invalid image file")};file,e:=os.Open(path);if e!=nil{return nil,e};r=file
 }else{
  tr:=&http.Transport{Proxy:nil,DialContext:func(ctx context.Context,network,addr string)(net.Conn,error){
   host,port,e:=net.SplitHostPort(addr);if e!=nil{return nil,e};ips,e:=net.DefaultResolver.LookupIPAddr(ctx,host);if e!=nil||len(ips)==0{return nil,errors.New("image host unavailable")}
   for _,v:=range ips{ip:=v.IP;if !ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast()||ip.IsUnspecified()||ip.IsMulticast()||ip.To4()!=nil&&ip.To4()[0]==100&&ip.To4()[1]>=64&&ip.To4()[1]<=127{return nil,errors.New("non-public image host")}}
   d:=net.Dialer{Timeout:5*time.Second};return d.DialContext(ctx,network,net.JoinHostPort(ips[0].IP.String(),port))
  },TLSHandshakeTimeout:5*time.Second,ResponseHeaderTimeout:5*time.Second,MaxResponseHeaderBytes:32768};defer tr.CloseIdleConnections()
  client:=&http.Client{Transport:tr,Timeout:8*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return errors.New("redirect denied")}}
  req,e:=http.NewRequestWithContext(ctx,"GET",ref,nil);if e!=nil{return nil,e};res,e:=client.Do(req);if e!=nil{return nil,errors.New("image request failed")};if res.StatusCode!=200{res.Body.Close();return nil,errors.New("image unavailable")};r=res.Body
 }
 defer r.Close();raw,e:=io.ReadAll(io.LimitReader(r,gateways.MaxAttachment+1));if e!=nil{return nil,e};if _,e=gateways.ValidateAttachment(raw,"image");e!=nil{return nil,e};return raw,nil
}
type ImageJob struct{ID,Revision string}
func(ImageJob)JobOptions()queue.Options{return queue.Options{Queue:"catalog",Tries:1,Timeout:120*time.Second}}
func EnqueueImages(ctx context.Context,id string)error{
 r,c,e:=Get(ctx,id);if e!=nil{return e};if c.Private!=nil||!c.Enabled||!c.Approved||c.Mapping.Image==""||r.Status!="synced"{return errors.New("source image mapping unavailable")}
 _,e=queue.OnQueue("catalog").Dispatch(ctx,ImageJob{ID:id,Revision:r.Revision});return e
}
func(j ImageJob)Handle(ctx context.Context)error{
 acquired,e:=cache.Lock("chichi:source:"+j.ID,150*time.Second).Run(ctx,func(ctx context.Context)error{
  r,c,e:=Get(ctx,j.ID);if e!=nil{return e};if r.Revision!=j.Revision||r.Status!="synced"||!c.Enabled||!c.Approved{return nil}
  type row struct{SKU,ImageRef string}
  rows,e:=db.Select[row](ctx,"select sku,image_ref from chichi_offerings where source_id=? and published=? and image_ref is not null and image_hash is null order by sku limit 10",j.ID,true);if e!=nil{return e}
  failed:=false
  for _,x:=range rows{raw,e:=c.loadImage(ctx,j.ID,x.ImageRef);if e!=nil{failed=true;continue};if runtimeoptions.Get("CHICHI_VISUAL_HASH_SEARCH_ENABLED")=="true"{if _,e:=vector.AttachVisualImage(ctx,x.SKU,raw,vector.ImageLimits{});e!=nil{failed=true;continue};continue};hash,e:=vector.StoreImage(raw);if e!=nil{failed=true;continue};_,e=db.Exec(ctx,"update chichi_offerings set image_hash=?,updated_at=? where source_id=? and sku=? and image_ref=? and published=? and image_hash is null",hash,time.Now().UTC(),j.ID,x.SKU,x.ImageRef,true);if e!=nil{return e}}
  if failed{return errors.New("one or more source images unavailable")};return nil
 });if e!=nil{return e};if !acquired{return errors.New("source busy")};return nil
}
