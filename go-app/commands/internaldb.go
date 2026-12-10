package commands
import("context";"flag";"errors";"os";"app/services";"app/services/internaldb";"go.laravel.com/console")
type RelocateDatabase struct{name string;offline bool}
func(*RelocateDatabase)Name()string{return "chichi:database-relocate"}
func(*RelocateDatabase)Description()string{return "Prepare a verified SQLite copy and .env.next without activating it"}
func(c *RelocateDatabase)Flags(f *flag.FlagSet){f.StringVar(&c.name,"file","","New SQLite basename");f.BoolVar(&c.offline,"offline-confirmed",false,"Confirm all server, queue, scheduler and webhook traffic are stopped")}
func(c *RelocateDatabase)Run(ctx context.Context,out *console.Console)error{
 if !c.offline||services.From(ctx).LiveEnabled||services.From(ctx).InternalDriver!="sqlite"{return errors.New("offline SQLite relocation only; stop all processes and disable live messaging")}
 base:=os.Getenv("APP_BASE_PATH");if base==""{base="."}
 if e:=internaldb.PrepareRelocation(ctx,base,c.name);e!=nil{return e};out.Successf("Verified SQLite copy and .env.next prepared. Keep old .env and database. Activate only after confirming the source remains stopped.");return nil
}
