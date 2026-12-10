package main

import(
 "bytes"
 "app/services/queuerouting"
 "context"
 "embed"
 "errors"
 "fmt"
 "io/fs"
 "os"
 "os/exec"
 "os/signal"
 "path/filepath"
 "strings"
 "syscall"
 "time"
)
//go:embed public .env.example
var bundle embed.FS
func baseDir()string{if p:=os.Getenv("APP_BASE_PATH");p!=""{return p};return "."}
func prepareRuntime()error{
 base:=baseDir()
 for _,dir:=range []string{"storage","storage/app/private","storage/app/public","storage/framework","storage/logs","public"}{if e:=os.MkdirAll(filepath.Join(base,dir),0700);e!=nil{return e}}
 // Development builds may not contain a manifest yet. Never overwrite the
 // active Vite development marker. Release builds embed the production build.
 if _,e:=bundle.ReadFile("public/build/manifest.json");e!=nil{return nil}
 if _,e:=os.Stat(filepath.Join(base,"public","hot"));e==nil{return errors.New("remove stale public/hot before running packaged assets")}
 var manifest []byte
 e:=fs.WalkDir(bundle,"public",func(path string,d fs.DirEntry,e error)error{
  if e!=nil{return e};if d.IsDir(){return nil};if path=="public/hot"{return nil}
  b,e:=bundle.ReadFile(path);if e!=nil{return e}
  if path=="public/build/manifest.json"{manifest=b;return nil}
  return writeAsset(filepath.Join(base,filepath.FromSlash(path)),b)
 })
 if e!=nil{return e};return writeAsset(filepath.Join(base,"public","build","manifest.json"),manifest)
}
func writeAsset(path string,b []byte)error{
 if old,e:=os.ReadFile(path);e==nil&&bytes.Equal(old,b){return nil}
 if e:=os.MkdirAll(filepath.Dir(path),0755);e!=nil{return e}
 temp,e:=os.CreateTemp(filepath.Dir(path),".chichi-asset-*");if e!=nil{return e};defer os.Remove(temp.Name())
 if _,e=temp.Write(b);e!=nil{temp.Close();return e};if e=temp.Close();e!=nil{return e};return os.Rename(temp.Name(),path)
}
func initRuntime()error{
 path:=filepath.Join(baseDir(),".env")
 f,e:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
 if e==nil{b,e:=bundle.ReadFile(".env.example");if e!=nil{f.Close();return e};if _,e=f.Write(b);e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e}
 }else if !errors.Is(e,os.ErrExist){return e}
 fmt.Println("Configuration ready. Generate APP_KEY only for a fresh installation; then migrate and run chichi start.")
 return nil
}
func supervise()error{
 exe,e:=os.Executable();if e!=nil{return e}
 if len(os.Args)!=2{return errors.New("usage: chichi start")}
 // Use the same executable for all roles, never a shell or a PHP/Node runtime.
 roles:=[][]string{{},{"queue:work","--queue=catalog"},{"schedule:work"}}
 for _,name:=range queuerouting.Workers(queuerouting.Shards()){roles=append(roles,[]string{"queue:work","--queue="+name})}
 type result struct{name string;err error};done:=make(chan result,len(roles))
 children:=[]*exec.Cmd{}
 for _,args:=range roles{
  cmd:=exec.Command(exe,args...);cmd.Dir=baseDir();cmd.Env=os.Environ()
  // Absolute APP_BASE_PATH prevents a relative base from being applied twice.
  if abs,e:=filepath.Abs(baseDir());e==nil{env:=[]string{};for _,v:=range cmd.Env{if !strings.HasPrefix(v,"APP_BASE_PATH="){env=append(env,v)}};cmd.Env=append(env,"APP_BASE_PATH="+abs)}
  cmd.Stdout=os.Stdout;cmd.Stderr=os.Stderr;cmd.Stdin=os.Stdin
  if e=cmd.Start();e!=nil{for _,child:=range children{_ = child.Process.Kill()};return e}
  children=append(children,cmd);name:=strings.Join(args," ");if name==""{name="server"};go func(c *exec.Cmd,n string){done<-result{n,c.Wait()}}(cmd,name)
 }
 sig:=make(chan os.Signal,1);signal.Notify(sig,os.Interrupt,syscall.SIGTERM);defer signal.Stop(sig)
 remaining:=len(children);var cause error
 stopCtx,cancelStop:=context.WithCancel(context.Background());defer cancelStop();abs,_:=filepath.Abs(baseDir());stop:=supervisorStopChannel(stopCtx,abs)
 select{case <-stop:case <-sig:case r:=<-done:remaining--;cause=fmt.Errorf("%s exited: %v",r.name,r.err)}
 for _,c:=range children{if c.Process!=nil{if e:=c.Process.Signal(os.Interrupt);e!=nil{_ = c.Process.Kill()}}}
 timeout:=time.NewTimer(25*time.Second);defer timeout.Stop()
 for remaining>0{select{case <-done:remaining--;case <-timeout.C:for _,c:=range children{_ = c.Process.Kill()};return errors.New("process shutdown timed out")}}
 return cause
}
