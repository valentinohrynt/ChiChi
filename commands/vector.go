package commands
import("context";"flag";"errors";"app/services";"app/services/vector";"go.laravel.com/console")
type VectorIndex struct{limit int;force bool}
func(*VectorIndex)Name()string{return "chichi:vector-index"}
func(*VectorIndex)Description()string{return "Index published catalog in Voyage/Qdrant"}
func(c *VectorIndex)Flags(f *flag.FlagSet){f.IntVar(&c.limit,"limit",100,"Maximum indexed entries");f.BoolVar(&c.force,"force",false,"Reindex unchanged entries")}
func(c *VectorIndex)Run(ctx context.Context,out *console.Console)error{n,e:=services.From(ctx).Vector.Index(ctx,c.limit,c.force);if e!=nil{return e};out.Successf("Indexed %d offerings.",n);return nil}
type CatalogImage struct{sku,file string}
func(*CatalogImage)Name()string{return "chichi:catalog-image"}
func(*CatalogImage)Description()string{return "Attach a validated private catalog image"}
func(c *CatalogImage)Flags(f *flag.FlagSet){f.StringVar(&c.sku,"sku","","Exact SKU");f.StringVar(&c.file,"file","","Local image")}
func(c *CatalogImage)Run(ctx context.Context,out *console.Console)error{if c.sku==""||c.file==""{return errors.New("--sku and --file required")};if e:=vector.AttachImage(ctx,c.sku,c.file);e!=nil{return e};out.Successf("Image attached.");return nil}
