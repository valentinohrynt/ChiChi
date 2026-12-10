package commands
import("context";"flag";"errors";"fmt";"os";"app/services";"app/services/operators";"golang.org/x/term";"go.laravel.com/console")
type Operator struct{user,role string;disable bool}
func(*Operator)Name()string{return "chichi:operator"}
func(*Operator)Description()string{return "Create or disable an operator with a scoped role"}
func(c *Operator)Flags(f *flag.FlagSet){f.StringVar(&c.user,"username","","Operator username");f.StringVar(&c.role,"role","viewer","viewer, support, catalog or publisher");f.BoolVar(&c.disable,"disable",false,"Disable existing operator")}
func(c *Operator)Run(ctx context.Context,out *console.Console)error{
 if c.user==services.From(ctx).AdminUsername{return errors.New("root username reserved")}
 password:="";if !c.disable{fmt.Fprint(os.Stderr,"Operator password (16–72 bytes): ");b,e:=term.ReadPassword(int(os.Stdin.Fd()));fmt.Fprintln(os.Stderr);if e!=nil{return errors.New("interactive terminal required")};password=string(b)}
 if e:=operators.Set(ctx,c.user,c.role,password,c.disable);e!=nil{return e};out.Successf("Operator updated.");return nil
}
