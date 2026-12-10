package commands
import("context";"flag";"errors";"app/services/legacy";"go.laravel.com/console")
type ImportLegacy struct{file,key string;apply bool}
func(*ImportLegacy)Name()string{return "chichi:import-legacy"}
func(*ImportLegacy)Description()string{return "Validate or import authenticated PHP transfer archive into a fresh Go database"}
func(c *ImportLegacy)Flags(f *flag.FlagSet){f.StringVar(&c.file,"file","","Encrypted archive");f.StringVar(&c.key,"key-file","","Private transfer key");f.BoolVar(&c.apply,"apply",false,"Actually import")}
func(c *ImportLegacy)Run(ctx context.Context,out *console.Console)error{
 if c.file==""||c.key==""{return errors.New("--file and --key-file required")}
 a,e:=legacy.Open(c.file,c.key);if e!=nil{return e};out.Successf("Archive authenticated: %d messages, %d offerings, %d knowledge records; unresolved messages %d; unresolved requests %d.",len(a.Messages),len(a.Catalog.Offerings),len(a.Catalog.Knowledge),a.Unresolved,a.UnresolvedRequests)
 if !c.apply{return nil};n,e:=legacy.Import(ctx,a);if e!=nil{return e};out.Successf("Imported %d read-only history rows and legacy deduplication keys. Keep original PHP backup.",n);return nil
}
