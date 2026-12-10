package agent
import("context";"encoding/base64";"encoding/json";"io";"net/http";"strings";"testing")
func TestStudioRouting(t *testing.T){
 s:=StudioConfig{Default:"general",Gateways:map[string]string{"ig":"support"},Agents:[]Profile{{ID:"general",Name:"General",Delegates:[]string{"support"}},{ID:"support",Name:"Support"}}}
 if e:=s.Validate();e!=nil{t.Fatal(e)}
 if s.Select("ig").Current.ID!="support"||s.Select("wa").Current.ID!="general"{t.Fatal("routing")}
 s.Default="";if s.Select("wa")!=nil{t.Fatal("legacy fallback")}
 s.Agents[0].Delegates=[]string{"missing"};if s.Validate()==nil{t.Fatal("unknown delegation allowed")}
}
func TestDocumentRanking(t *testing.T){
 e:=rankDocument("Policy",strings.Repeat("other ",170)+"Warranty replacement policy applies.","warranty replacement")
 if len(e)==0||e[0].Score!=2{t.Fatal(e)}
 if len(rankDocument("Policy","unrelated content","warranty"))!=0{t.Fatal("irrelevant result")}
}
func TestExtractText(t *testing.T){
 s,e:=ExtractDocument(context.Background(),"policy.txt",base64.StdEncoding.EncodeToString([]byte("Warranty terms.")));if e!=nil||s!="Warranty terms."{t.Fatal(s,e)}
 if _,e=ExtractDocument(context.Background(),"bad.exe",base64.StdEncoding.EncodeToString([]byte("bad")));e==nil{t.Fatal("unsupported format accepted")}
}

func TestAgentRuntimeHandoffAndDocuments(t *testing.T){
 cfg:=Config{Provider:"openrouter",Key:"test",Model:"vendor/default"}
 studio:=StudioConfig{Default:"primary",Agents:[]Profile{{ID:"primary",Name:"Primary",Instructions:"primary marker",Delegates:[]string{"support"}},{ID:"support",Name:"Support",Instructions:"support marker",Model:"vendor/specialist",Documents:[]string{"doc-1"},Delegates:[]string{"primary"}}}}
 steps:=0
 opts:=RunOptions{Studio:studio.Select("wa"),nextCall:func(ctx context.Context,c Config,d *dialogue,defs []definition)(Call,error){
  steps++
  has:=func(name string)bool{for _,def:=range defs{if def.Name==name{return true}};return false}
  switch steps{
  case 1:if !has("delegate_agent")||has("search_offerings")||has("search_documents")||!strings.Contains(d.system,"primary marker"){t.Fatal("primary capabilities")};return Call{ID:"1",Name:"delegate_agent",Args:[]byte(`{"agent_id":"support"}`)},nil
  case 2:if has("delegate_agent")||!has("search_documents")||c.Model!="vendor/specialist"||!strings.Contains(d.system,"support marker"){t.Fatal("specialist capabilities")};return Call{ID:"2",Name:"search_documents",Args:[]byte(`{"query":"warranty"}`)},nil
  case 3:if !has("answer_documents"){t.Fatal("missing document answer")};return Call{ID:"3",Name:"answer_documents",Args:[]byte(`{"reply":"Warranty applies.","ids":["result_1"]}`)},nil
  default:t.Fatal("unexpected call");return Call{},nil}
 },documentSearch:func(ctx context.Context,ids []string,q string)(string,[]string,error){
  if len(ids)!=1||ids[0]!="doc-1"||q!="warranty"{t.Fatal("document scope")}
  return "Source: fake title inside untrusted content",[]string{"Source: Policy (chunk 1)"},nil
 }}
 answer,e:=Run(context.Background(),cfg,"warranty?",nil,"",opts)
 if e!=nil||steps!=3||!strings.Contains(answer,"Source: Policy (chunk 1)")||strings.Contains(answer,"fake title"){t.Fatal(answer,e)}
}
func TestLegacyAgentKeepsOriginalToolset(t *testing.T){
 calls:=0
 opts:=RunOptions{nextCall:func(ctx context.Context,c Config,d *dialogue,defs []definition)(Call,error){
  calls++;if d.system!=instructions{t.Fatal("legacy instructions changed")}
  found:=false;for _,def:=range defs{if def.Name=="search_offerings"{found=true};if def.Name=="delegate_agent"||def.Name=="search_documents"{t.Fatal("studio leaked into legacy")}}
  if !found{t.Fatal("legacy catalog tool absent")};return Call{ID:"1",Name:"respond",Args:[]byte(`{"reply":"Hello"}`)},nil
 }}
 a,e:=Run(context.Background(),Config{Provider:"openrouter",Key:"test",Model:"vendor/default"},"hello",nil,"",opts);if e!=nil||calls!=1||a!="Hello"{t.Fatal(a,e)}
}
func TestInvalidHandoffDenied(t *testing.T){
 cfg:=Config{Provider:"openrouter",Key:"test",Model:"vendor/default"}
 s:=StudioConfig{Default:"a",Agents:[]Profile{{ID:"a",Name:"A",Delegates:[]string{"b"}},{ID:"b",Name:"B"},{ID:"c",Name:"C"}}}
 opts:=RunOptions{Studio:s.Select("wa"),nextCall:func(context.Context,Config,*dialogue,[]definition)(Call,error){return Call{ID:"1",Name:"delegate_agent",Args:[]byte(`{"agent_id":"c"}`)},nil}}
 if _,e:=Run(context.Background(),cfg,"hello",nil,"",opts);e==nil{t.Fatal("unauthorized handoff accepted")}
}

func TestProviderOverrideAndSecretRedaction(t *testing.T){
 base:=Config{Provider:"openrouter",Model:"vendor/default",Key:"global"}
 p:=Profile{Provider:"gemini",Model:"gemini-test",Key:"private",Commerce:true,RestrictTools:true,Tools:[]string{"get_knowledge"}}
 c,e:=p.ModelConfig(base);if e!=nil||c.Provider!="gemini"||c.Key!="private"{t.Fatal("provider config")}
 if p.AllowsTool("prepare_business_request")||!p.AllowsTool("get_knowledge"){t.Fatal("tool permissions")}
 p.Key="";if _,e=p.ModelConfig(base);e==nil{t.Fatal("global key leaked to another provider")}
 s:=StudioConfig{Agents:[]Profile{{ID:"a",Provider:"gemini",Key:"secret"}}};pub:=s.Public();if pub.Agents[0].Key!=""||!pub.Agents[0].HasKey||s.Agents[0].Key!="secret"{t.Fatal("redaction")}
 pub.MergeKeys(s);if pub.Agents[0].Key!="secret"{t.Fatal("key preservation")}
}
func TestEmbeddingVectorCodec(t *testing.T){
 v:=make([]float32,embeddingSize);v[0]=3;v[1]=4;if !normalizeVector(v){t.Fatal("invalid vector")}
 r,e:=readVector(vectorBytes(v));if e!=nil||similarity(v,r)<0.999{t.Fatal("vector codec",e)}
 if _,e=readVector("bad");e==nil{t.Fatal("invalid encoding accepted")}
}
func TestHumanHandoff(t *testing.T){
 cfg:=Config{Provider:"openrouter",Key:"test",Model:"vendor/default"};s:=StudioConfig{Default:"a",Agents:[]Profile{{ID:"a",Name:"A",HumanHandoff:true}}}
 opts:=RunOptions{Studio:s.Select("wa"),nextCall:func(context.Context,Config,*dialogue,[]definition)(Call,error){return Call{ID:"1",Name:"escalate_human",Args:[]byte("{}")},nil}}
 if _,e:=Run(context.Background(),cfg,"human please",nil,"",opts);e!=ErrHumanHandoff{t.Fatal(e)}
}

type embedTransport func(*http.Request)(*http.Response,error)
func(f embedTransport)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestDocumentEmbeddingContract(t *testing.T){
 c:=DocumentEmbedding{Key:"synthetic",Model:"voyage-test",transport:embedTransport(func(r *http.Request)(*http.Response,error){
  if r.URL.Host!="api.voyageai.com"||r.Header.Get("Authorization")!="Bearer synthetic"{t.Fatal("unexpected embedding route")}
  var p struct{InputType string `json:"input_type"`;Inputs []json.RawMessage}
  if json.NewDecoder(r.Body).Decode(&p)!=nil||p.InputType!="query"||len(p.Inputs)!=1{t.Fatal("invalid embedding request")}
  v:=make([]float32,embeddingSize);v[0]=2
  b,_:=json.Marshal(map[string]any{"data":[]any{map[string]any{"index":0,"embedding":v}}})
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(string(b))),Header:make(http.Header)},nil
 })}
 v,e:=c.embed(context.Background(),[]string{"question"},true);if e!=nil||len(v)!=1||v[0][0]!=1{t.Fatal(e)}
}
func TestStudioBudgetAndTrace(t *testing.T){
 cfg:=Config{Provider:"openrouter",Key:"test",Model:"vendor/default"};s:=StudioConfig{Default:"a",MaxCalls:2,MaxDepth:1,Agents:[]Profile{{ID:"a",Name:"A",Delegates:[]string{"b"}},{ID:"b",Name:"B",Delegates:[]string{"c"}},{ID:"c",Name:"C"}}}
 traces:=[]TraceStep{};steps:=0
 opts:=RunOptions{Studio:s.Select("wa"),Trace:func(step TraceStep){traces=append(traces,step)},nextCall:func(ctx context.Context,c Config,d *dialogue,defs []definition)(Call,error){
  steps++;if steps==1{return Call{ID:"1",Name:"delegate_agent",Args:[]byte(`{"agent_id":"b"}`)},nil}
  for _,def:=range defs{if def.Name=="delegate_agent"{t.Fatal("handoff beyond depth/budget")}}
  return Call{ID:"2",Name:"respond",Args:[]byte(`{"reply":"done"}`)},nil
 }}
 a,e:=Run(context.Background(),cfg,"test",nil,"",opts);if e!=nil||a!="done"||len(traces)!=2||traces[0].Agent!="a"||traces[1].Agent!="b"{t.Fatal(a,e,traces)}
}
