package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
 "strings"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"app/services/gateways"
    "app/services/agent"
 "app/services/requests"
 "app/services/vector"
 "app/services/runtimeoptions"
)
type Services struct {
 InternalDriver string
 Vector vector.Config
	Gateways map[string]gateways.Connection
	GatewayConfigInvalid bool
    LiveEnabled bool
    MemoryEnabled bool
    IntentReview bool
    ResponseReview bool
    ResponseRepair bool
    ContextBoundaries bool
    RetentionDays int
    AI agent.Config
 Requests requests.Config
    TranscriptionKey string
 TranscriptionModel string
 AdminUsername string
    AdminPassword string
}
func New(env *config.Env, app *laravel.App) Services {
 options:=map[string]string{};for _,key:=range []string{"CHICHI_DOCUMENT_OCR","CHICHI_OCR_LANGUAGE","CHICHI_MCP_STDIO_FILE","CHICHI_CONTACT_ACL","CHICHI_CAMPAIGNS_ENABLED","CHICHI_SSO_PROXY_SECRET","CHICHI_SSO_ADMIN_SUBJECT","CHICHI_PLUGIN_CATALOG_FILE","CHICHI_WORKSPACE_DIRECTORY"}{options[key]=env.String(key,"")};runtimeoptions.Configure(options)
	s:=Services{InternalDriver:strings.SplitN(env.String("DATABASE_URL","sqlite:storage/chichi-go.sqlite"),":",2)[0],Vector:vector.Config{Enabled:env.String("CHICHI_VECTOR_ENABLED","false")=="true",VoyageKey:env.String("VOYAGE_API_KEY",""),Model:env.String("VOYAGE_MULTIMODAL_MODEL","voyage-multimodal-3"),QdrantURL:env.String("QDRANT_URL","http://127.0.0.1:6333"),QdrantKey:env.String("QDRANT_API_KEY",""),Collection:env.String("QDRANT_COLLECTION","chichi_go"),Revision:env.String("CHICHI_VECTOR_REVISION","1")},MemoryEnabled:env.String("CHICHI_MEMORY_ENABLED","false")=="true",IntentReview:env.String("CHICHI_INTENT_REVIEW","false")=="true",ResponseReview:env.String("CHICHI_RESPONSE_REVIEW","false")=="true",ResponseRepair:env.String("CHICHI_RESPONSE_REPAIR","false")=="true",ContextBoundaries:env.String("CHICHI_CONTEXT_BOUNDARIES","false")=="true",RetentionDays:env.Int("CHICHI_RETENTION_DAYS",0),Gateways:map[string]gateways.Connection{}, TranscriptionKey:env.String("CHICHI_TRANSCRIPTION_API_KEY",""),TranscriptionModel:env.String("CHICHI_TRANSCRIPTION_MODEL","gpt-4o-mini-transcribe"),AdminUsername:env.String("CHICHI_ADMIN_USERNAME",""),AdminPassword:env.String("CHICHI_ADMIN_PASSWORD",""),Requests:requests.Config{Enabled:env.String("CHICHI_REQUESTS_ENABLED","false")=="true",Mode:env.String("CHICHI_REQUESTS_MODE","local"),URL:env.String("CHICHI_REQUESTS_URL",""),Token:env.String("CHICHI_REQUESTS_TOKEN","")},LiveEnabled:env.String("CHICHI_GO_LIVE","false")=="true",AI:agent.Config{Provider:env.String("AI_PROVIDER","openrouter"),Key:env.String("AI_API_KEY",""),Model:env.String("AI_MODEL",""),Business:env.String("CHICHI_BUSINESS_NAME","My Business")}}
    path:=env.String("CHICHI_GATEWAYS_FILE","")
	if path==""{return s}
	abs,err:=filepath.Abs(path)
	if err!=nil{s.GatewayConfigInvalid=true;return s}
	file,err:=os.Open(abs)
	if err!=nil{s.GatewayConfigInvalid=true;return s}
	defer file.Close()
	raw,err:=io.ReadAll(io.LimitReader(file,1024*1024+1))
	if err!=nil{s.GatewayConfigInvalid=true;return s}
	c,err:=gateways.ParseConnections(raw)
	s.Gateways=c;s.GatewayConfigInvalid=err!=nil;return s
}
func baseServices(ctx context.Context)*Services{return laravel.ServicesOf[*Services](ctx)}
func From(ctx context.Context)*Services{
 base:=baseServices(ctx);s:=*base
 g,rev,err:=GatewaySnapshot(ctx)
 if err!=nil{s.GatewayConfigInvalid=true;s.Gateways=nil;return &s}
 s.Gateways=g;if rev!="env"{s.GatewayConfigInvalid=false}
 // A valid encrypted override supersedes the file. An invalid file with no
 // override remains invalid rather than silently enabling an empty config.
 return &s
}
