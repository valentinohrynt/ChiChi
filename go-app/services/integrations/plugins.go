package integrations

import("app/services/runtimeoptions";
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
)
type PluginManifest struct{ID string `json:"id"`;Name string `json:"name"`;Version string `json:"version"`;Description string `json:"description"`;License string `json:"license"`;Tools []Tool `json:"tools"`}
func(m PluginManifest)Validate()error{
 if !IDPattern.MatchString(m.ID)||strings.TrimSpace(m.Name)==""||len(m.Name)>100||m.Version==""||len(m.Version)>50||len(m.Description)>1000||len(m.License)>100||len(m.Tools)==0||len(m.Tools)>8{return errors.New("invalid plugin manifest")}
 seen:=map[string]bool{};for _,t:=range m.Tools{
  if seen[t.ID]||t.Token!=""||t.HasToken||t.ClearToken||t.OAuth!=nil||t.Enabled||t.Kind=="catalog_query"||strings.HasPrefix(t.Endpoint,"stdio:"){return errors.New("plugin manifests must contain disabled public HTTPS tools without credentials")}
  if e:=t.Validate();e!=nil{return e};seen[t.ID]=true
 };return nil
}
func ParsePlugin(raw string)(PluginManifest,error){
 var m PluginManifest;if len(raw)>64000{return m,errors.New("manifest too large")};d:=json.NewDecoder(strings.NewReader(raw));d.DisallowUnknownFields();if e:=d.Decode(&m);e!=nil{return m,errors.New("invalid manifest JSON")};if d.Decode(new(any))!=io.EOF{return m,errors.New("unexpected manifest content")};return m,m.Validate()
}
func PluginCatalog()([]PluginManifest,error){
 out:=[]PluginManifest{{ID:"stock_example",Name:"Stock lookup example",Version:"1.0.0",Description:"Synthetic example only. Replace example.com with your authorized public HTTPS endpoint before enabling.",License:"Example configuration",Tools:[]Tool{{ID:"example_stock",Kind:"get",Description:"Read public stock by SKU",Endpoint:"https://example.com/stock",Parameters:[]Parameter{{Name:"sku",Type:"string",Description:"Exact SKU"}},Output:[]string{"stock"}}}}}
 path:=runtimeoptions.Get("CHICHI_PLUGIN_CATALOG_FILE");if path==""{return out,nil};if !filepath.IsAbs(path){return nil,errors.New("plugin catalog path must be absolute")}
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close();b,e:=io.ReadAll(io.LimitReader(f,262145));if e!=nil||len(b)>262144{return nil,errors.New("catalog exceeds limit")}
 var entries []PluginManifest;if json.Unmarshal(b,&entries)!=nil||len(entries)>32{return nil,errors.New("invalid plugin catalog")};seen:=map[string]bool{"stock_example":true}
 for _,m:=range entries{if seen[m.ID]{return nil,errors.New("duplicate plugin ID")};if e=m.Validate();e!=nil{return nil,e};seen[m.ID]=true;out=append(out,m)};return out,nil
}
func ImportPluginTool(ctx context.Context,manifest PluginManifest,toolID,newID string)error{
 if e:=manifest.Validate();e!=nil{return e};if !IDPattern.MatchString(newID){return errors.New("invalid local tool ID")}
 for _,t:=range manifest.Tools{if t.ID==toolID{t.ID=newID;t.Enabled=false;return Save(ctx,t,"")}}
 return errors.New("tool not found in manifest")
}
