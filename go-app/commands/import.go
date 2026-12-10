package commands
import(
 "context"
 "flag"
 "errors"
 "io"
 "os"
 "app/services/catalog"
 "go.laravel.com/console"
)
type ImportCatalog struct{file string}
func(*ImportCatalog)Name()string{return "chichi:import"}
func(*ImportCatalog)Description()string{return "Import approved catalog and knowledge JSON into the isolated Go database"}
func(c *ImportCatalog)Flags(f *flag.FlagSet){f.StringVar(&c.file,"file","","Catalog JSON file")}
func(c *ImportCatalog)Run(ctx context.Context,out *console.Console)error{
 if c.file==""{return errors.New("--file is required")}
 file,err:=os.Open(c.file);if err!=nil{return err};defer file.Close()
 raw,err:=io.ReadAll(io.LimitReader(file,16*1024*1024+1));if err!=nil{return err}
 a,b,err:=catalog.Import(ctx,raw);if err!=nil{return err};out.Successf("Imported %d offerings and %d knowledge entries.",a,b);return nil
}
