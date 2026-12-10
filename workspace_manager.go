package main

import (
 "context"
 "crypto/rand"
 "crypto/subtle"
 "encoding/hex"
 "errors"
 "flag"
 "fmt"
 "html/template"
 "net"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "strings"
 "sync"
 "time"
)
type managerProcess struct{cmd *exec.Cmd;stopFile string;stopping bool}
type managerRow struct{Name string;Port int;Running,Stopping bool}
type localManager struct{root,password,csrf,host string;mu sync.Mutex;children map[string]*managerProcess}
var managerHTML=template.Must(template.New("manager").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>ChiChi Workspace Manager</title><style>body{font:15px system-ui;color:#18212e;background:#f5f6f8;max-width:900px;margin:40px auto;padding:20px}h1{font-size:26px}section{border:1px solid #dce0e6;border-radius:14px;background:white;padding:22px;margin:18px 0}table{width:100%;border-collapse:collapse}td,th{text-align:left;padding:12px;border-bottom:1px solid #e9edf1}input,button{font:inherit;padding:10px;border:1px solid #cbd2dc;border-radius:7px}button{background:#24344c;color:white;cursor:pointer}form{display:inline-block;margin:4px}small{color:#5c6574}a{color:#244e91}</style><h1>ChiChi Workspace Manager</h1><p>Local host administration. Each workspace retains its own database, credentials and process group.</p><section><h2>Create workspace</h2><form method="post"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="action" value="create"><input name="name" required placeholder="shop-a" pattern="[a-z][a-z0-9-]{0,47}"><input name="port" type="number" min="1024" max="65535" required placeholder="8101"><button>Create &amp; migrate</button></form><p><small>The generated admin password stays in its private .env. Live messaging remains disabled.</small></p></section><section><h2>Workspaces</h2><table><thead><tr><th>Name</th><th>Local dashboard</th><th>Managed status</th><th>Actions</th></tr></thead><tbody>{{range .Rows}}<tr><td>{{.Name}}</td><td><a href="http://127.0.0.1:{{.Port}}/admin">Open :{{.Port}}</a></td><td>{{if .Stopping}}Stopping{{else if .Running}}Started by manager{{else}}Not managed{{end}}</td><td><form method="post"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="name" value="{{.Name}}">{{if .Running}}<input type="hidden" name="action" value="stop"><button {{if .Stopping}}disabled{{end}}>Stop</button>{{else}}<input type="hidden" name="action" value="start"><button>Start</button>{{end}}</form></td></tr>{{end}}</tbody></table><p><small>Only processes launched by this manager can be stopped here. A workspace started elsewhere is not managed. Refresh to update status.</small></p></section></html>`))
func randomManagerSecret()(string,error){b:=make([]byte,32);if _,e:=rand.Read(b);e!=nil{return "",e};return hex.EncodeToString(b),nil}
func(m *localManager) rows()[]managerRow{
 out:=[]managerRow{};entries,e:=os.ReadDir(m.root);if e!=nil{return out};for _,entry:=range entries{dir,e:=workspaceDir(m.root,entry.Name());if e!=nil{continue};raw,e:=os.ReadFile(filepath.Join(dir,".env"));if e!=nil{continue};port:=workspacePort(string(raw));if port<1024||port>65535{continue};p:=m.children[entry.Name()];out=append(out,managerRow{Name:entry.Name(),Port:port,Running:p!=nil,Stopping:p!=nil&&p.stopping})};return out
}
func(m *localManager) ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Frame-Options","DENY");w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'");w.Header().Set("Referrer-Policy","no-referrer")
 if r.Host!=m.host||r.URL.Path!="/"{http.NotFound(w,r);return}
 user,pass,ok:=r.BasicAuth();if !ok||user!="manager"||subtle.ConstantTimeCompare([]byte(pass),[]byte(m.password))!=1{w.Header().Set("WWW-Authenticate","Basic realm=ChiChi-local-manager");http.Error(w,"Authentication required",401);return}
 if r.Method!="GET"&&r.Method!="POST"{http.Error(w,"Method not allowed",405);return}
 m.mu.Lock();defer m.mu.Unlock()
 if r.Method=="POST"{
  if origin:=r.Header.Get("Origin");origin!=""&&origin!="http://"+m.host{http.Error(w,"Invalid origin",403);return};r.Body=http.MaxBytesReader(w,r.Body,4096);if r.ParseForm()!=nil||subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")),[]byte(m.csrf))!=1{http.Error(w,"Invalid request",403);return}
  name:=r.PostForm.Get("name");if !workspaceName.MatchString(name){http.Error(w,"Invalid name",400);return}
  var e error;switch r.PostForm.Get("action"){case "create":port,err:=strconv.Atoi(r.PostForm.Get("port"));if err!=nil||port<1024||port>65535{e=errors.New("invalid port")}else if port==managerPort(m.host){e=errors.New("manager port reserved")}else{e=workspaceCommand([]string{"create",name,"--port",strconv.Itoa(port)})}
  case "start":e=m.start(name);case "stop":e=m.stop(name);default:e=errors.New("invalid action")}
  if e!=nil{http.Error(w,"Workspace operation failed; inspect local terminal and workspace configuration.",409);return};http.Redirect(w,r,"/",303);return
 }
 w.Header().Set("Content-Type","text/html; charset=utf-8");_ =managerHTML.Execute(w,map[string]any{"Rows":m.rows(),"CSRF":m.csrf})
}
func managerPort(host string)int{_,port,_:=net.SplitHostPort(host);n,_:=strconv.Atoi(port);return n}
func(m *localManager) start(name string)error{
 if m.children[name]!=nil{return errors.New("workspace already managed")};dir,e:=workspaceDir(m.root,name);if e!=nil{return e};raw,e:=os.ReadFile(filepath.Join(dir,".env"));if e!=nil{return e};port:=workspacePort(string(raw));if port<1024||port>65535{return errors.New("invalid port")}
 l,e:=net.Listen("tcp",net.JoinHostPort("127.0.0.1",strconv.Itoa(port)));if e!=nil{return errors.New("workspace port is in use")};l.Close()
 id,e:=randomManagerSecret();if e!=nil{return e};stop:=filepath.Join(dir,"storage",".manager-stop-"+id)
 exe,e:=os.Executable();if e!=nil{return e};cmd:=exec.Command(exe,"start");cmd.Dir=dir;cmd.Env=append(workspaceEnv(dir),"CHICHI_SUPERVISOR_STOP_FILE="+stop);cmd.Stdout=os.Stdout;cmd.Stderr=os.Stderr
 if e=cmd.Start();e!=nil{return e};p:=&managerProcess{cmd:cmd,stopFile:stop};m.children[name]=p
 go func(){_ =cmd.Wait();m.mu.Lock();if m.children[name]==p{delete(m.children,name)};m.mu.Unlock();_ =os.Remove(stop)}();return nil
}
func(m *localManager) stop(name string)error{p:=m.children[name];if p==nil{return errors.New("not managed")};if p.stopping{return nil};if e:=os.MkdirAll(filepath.Dir(p.stopFile),0700);e!=nil{return e};if e:=os.WriteFile(p.stopFile,[]byte("stop"),0600);e!=nil{return e};p.stopping=true;return nil}
func runWorkspaceManager(root string,args []string)error{
 fs:=flag.NewFlagSet("workspace manager",flag.ContinueOnError);port:=fs.Int("port",8090,"loopback manager port");if e:=fs.Parse(args);e!=nil{return e};if fs.NArg()!=0||*port<1024||*port>65535{return errors.New("invalid manager port")}
 if e:=os.MkdirAll(root,0700);e!=nil{return e};password,e:=randomManagerSecret();if e!=nil{return e};csrf,e:=randomManagerSecret();if e!=nil{return e};host:=net.JoinHostPort("127.0.0.1",strconv.Itoa(*port));l,e:=net.Listen("tcp",host);if e!=nil{return e}
 m:=&localManager{root:root,password:password,csrf:csrf,host:host,children:map[string]*managerProcess{}};fmt.Printf("Local workspace manager: http://%s/\nUsername: manager\nOne-process password: %s\nKeep terminal open. Do not expose this port.\n",host,password)
 server:=&http.Server{Handler:m,ReadHeaderTimeout:5*time.Second,ReadTimeout:10*time.Second,WriteTimeout:180*time.Second,IdleTimeout:30*time.Second,MaxHeaderBytes:16384}
 // Manager is loopback-only; stopping it does not silently kill independent workspaces.
 return server.Serve(l)
}
func supervisorStopChannel(ctx context.Context,base string)<-chan struct{}{
 out:=make(chan struct{});path:=os.Getenv("CHICHI_SUPERVISOR_STOP_FILE");if path==""{return out};expected:=filepath.Join(base,"storage");if filepath.Clean(filepath.Dir(path))!=filepath.Clean(expected)||!strings.HasPrefix(filepath.Base(path),".manager-stop-"){return out}
 go func(){ticker:=time.NewTicker(time.Second);defer ticker.Stop();for{select{case <-ctx.Done():return;case <-ticker.C:if b,e:=os.ReadFile(path);e==nil&&string(b)=="stop"{close(out);return}}}}();return out
}
