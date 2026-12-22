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
// workerRestartAllowed limits crash loops to three restarts per worker in a
// rolling five-minute window. Server and scheduler failures remain fail-fast.
func workerRestartAllowed(enabled bool,args []string,history []time.Time,now time.Time)([]time.Time,bool){
 if !enabled||len(args)==0||args[0]!="queue:work"{return history,false}
 kept:=make([]time.Time,0,len(history)+1)
 for _,at:=range history{if now.Sub(at)<5*time.Minute{kept=append(kept,at)}}
 if len(kept)>=3{return kept,false}
 return append(kept,now),true
}

func supervise()error{
 exe,e:=os.Executable();if e!=nil{return e}
 if len(os.Args)!=2{return errors.New("usage: chichi start")}
 roles:=[][]string{{},{"queue:work","--queue=catalog"},{"schedule:work"}}
 if webhookGateEnabled(){roles=append(roles,[]string{"webhook:gate"})}
 for _,name:=range queuerouting.Workers(queuerouting.Shards()){roles=append(roles,[]string{"queue:work","--queue="+name})}
 restartEnabled:=os.Getenv("CHICHI_RESTART_WORKERS")=="true"
 type result struct{slot int;err error}
 done:=make(chan result,len(roles))
 children:=make([]*exec.Cmd,len(roles))
 restarts:=make([][]time.Time,len(roles))
 name:=func(slot int)string{if len(roles[slot])==0{return "server"};return strings.Join(roles[slot]," ")}
 start:=func(slot int)error{
  cmd:=exec.Command(exe,roles[slot]...);cmd.Dir=baseDir();cmd.Env=os.Environ()
  if abs,e:=filepath.Abs(baseDir());e==nil{env:=[]string{};for _,v:=range cmd.Env{if !strings.HasPrefix(v,"APP_BASE_PATH="){env=append(env,v)}};cmd.Env=append(env,"APP_BASE_PATH="+abs)}
  cmd.Stdout=os.Stdout;cmd.Stderr=os.Stderr;cmd.Stdin=os.Stdin
  if e:=cmd.Start();e!=nil{return e}
  children[slot]=cmd
  go func(c *exec.Cmd,k int){done<-result{k,c.Wait()}}(cmd,slot)
  return nil
 }
 active:=0
 for slot:=range roles{
  if e=start(slot);e!=nil{for _,child:=range children{if child!=nil{_ = child.Process.Kill()}};for j:=0;j<active;j++{<-done};return e}
  active++
 }
 sig:=make(chan os.Signal,1);signal.Notify(sig,os.Interrupt,syscall.SIGTERM);defer signal.Stop(sig)
 stopCtx,cancelStop:=context.WithCancel(context.Background());defer cancelStop();abs,_:=filepath.Abs(baseDir());stop:=supervisorStopChannel(stopCtx,abs)
 var cause error
 loop: for {
  select{
  case <-stop:break loop
  case <-sig:break loop
  case r:=<-done:
   active--;children[r.slot]=nil
   var allowed bool
   restarts[r.slot],allowed=workerRestartAllowed(restartEnabled,roles[r.slot],restarts[r.slot],time.Now())
   if !allowed{cause=fmt.Errorf("%s exited: %v",name(r.slot),r.err);break loop}
   fmt.Fprintf(os.Stderr,"worker %s exited; restarting after 2 seconds\n",name(r.slot))
   timer:=time.NewTimer(2*time.Second)
   select{
   case <-stop:timer.Stop();break loop
   case <-sig:timer.Stop();break loop
   case <-timer.C:
   }
   if e=start(r.slot);e!=nil{cause=fmt.Errorf("%s restart failed: %w",name(r.slot),e);break loop}
   active++
  }
 }
 for _,c:=range children{if c!=nil&&c.Process!=nil{if e:=c.Process.Signal(os.Interrupt);e!=nil{_ = c.Process.Kill()}}}
 timeout:=time.NewTimer(25*time.Second);defer timeout.Stop()
 for active>0{select{case r:=<-done:active--;children[r.slot]=nil;case <-timeout.C:for _,c:=range children{if c!=nil{_ = c.Process.Kill()}};return errors.New("process shutdown timed out")}}
 return cause
}
