package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"app/services/gateways"
)
type Services struct {
	Gateways map[string]gateways.Connection
	GatewayConfigInvalid bool
}
func New(env *config.Env, app *laravel.App) Services {
	path:=env.String("CHICHI_GATEWAYS_FILE","")
	if path==""{return Services{Gateways:map[string]gateways.Connection{}}}
	abs,err:=filepath.Abs(path)
	if err!=nil{return Services{GatewayConfigInvalid:true}}
	file,err:=os.Open(abs)
	if err!=nil{return Services{GatewayConfigInvalid:true}}
	defer file.Close()
	raw,err:=io.ReadAll(io.LimitReader(file,1024*1024+1))
	if err!=nil{return Services{GatewayConfigInvalid:true}}
	c,err:=gateways.ParseConnections(raw)
	return Services{Gateways:c,GatewayConfigInvalid:err!=nil}
}
func From(ctx context.Context)*Services{return laravel.ServicesOf[*Services](ctx)}
