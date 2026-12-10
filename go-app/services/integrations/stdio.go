package integrations

import (
 "bufio"
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
)
type StdioConfig struct{Executable string `json:"executable"`;Args []string `json:"args"`;Directory string `json:"directory"`;Env map[string]string `json:"env"`}
func stdioConfig(endpoint string)(StdioConfig,error){
 var c StdioConfig;id:=strings.TrimPrefix(endpoint,"stdio:");if endpoint==id||!IDPattern.MatchString(id){return c,errors.New("invalid stdio alias")}
 path:=os.Getenv("CHICHI_MCP_STDIO_FILE");if path==""||!filepath.IsAbs(path){return c,errors.New("stdio registry is not configured")}
 f,e:=os.Open(path);if e!=nil{return c,errors.New("stdio registry unavailable")};defer f.Close();raw,e:=io.ReadAll(io.LimitReader(f,65537));if e!=nil||len(raw)>65536{return c,errors.New("stdio registry too large")};var configs map[string]StdioConfig;if json.Unmarshal(raw,&configs)!=nil||len(configs)>16{return c,errors.New("invalid stdio registry")};c,ok:=configs[id];if !ok||!filepath.IsAbs(c.Executable)||len(c.Args)>24||len(c.Env)>24||c.Directory!=""&&!filepath.IsAbs(c.Directory){return c,errors.New("invalid stdio configuration")}
 for _,a:=range c.Args{if len(a)>2000||strings.ContainsRune(a,0){return c,errors.New("invalid stdio argument")}}
 for k,v:=range c.Env{if !fieldPattern.MatchString(k)||len(v)>4096||strings.ContainsRune(v,0){return c,errors.New("invalid stdio environment")}}
 return c,nil
}
type stdioProcess struct{cmd *exec.Cmd;in io.WriteCloser;scanner *bufio.Scanner}
func openStdio(ctx context.Context,endpoint string)(*stdioProcess,error){
 c,e:=stdioConfig(endpoint);if e!=nil{return nil,e};cmd:=exec.CommandContext(ctx,c.Executable,c.Args...);cmd.Dir=c.Directory
 // Host operator explicitly supplies environment; never inherit ChiChi secrets.
 allowed:=map[string]bool{"PATH":true,"HOME":true,"USERPROFILE":true,"SYSTEMROOT":true,"WINDIR":true,"TEMP":true,"TMP":true,"TMPDIR":true,"LANG":true,"LC_ALL":true,"SSL_CERT_FILE":true,"SSL_CERT_DIR":true}
 env:=map[string]string{};for _,v:=range os.Environ(){k,val,ok:=strings.Cut(v,"=");if ok&&allowed[strings.ToUpper(k)]{env[k]=val}};for k,v:=range c.Env{env[k]=v};cmd.Env=[]string{};for k,v:=range env{cmd.Env=append(cmd.Env,k+"="+v)}
 in,e:=cmd.StdinPipe();if e!=nil{return nil,e};out,e:=cmd.StdoutPipe();if e!=nil{in.Close();return nil,e};cmd.Stderr=io.Discard
 if e=cmd.Start();e!=nil{in.Close();return nil,errors.New("stdio plugin could not start")};scan:=bufio.NewScanner(out);scan.Buffer(make([]byte,4096),65536);return &stdioProcess{cmd:cmd,in:in,scanner:scan},nil
}
func(p *stdioProcess) close(){_ =p.in.Close();if p.cmd.Process!=nil{_ =p.cmd.Process.Kill()};_ =p.cmd.Wait()}
func(p *stdioProcess) send(raw []byte,notification bool)([]byte,error){
 if len(raw)>65536{return nil,errors.New("stdio request too large")};if _,e:=p.in.Write(append(raw,'\n'));e!=nil{return nil,errors.New("stdio write failed")};if notification{return nil,nil}
 for n:=0;n<64&&p.scanner.Scan();n++{line:=p.scanner.Bytes();var m struct{JSONRPC string;ID json.RawMessage};if json.Unmarshal(line,&m)==nil&&m.JSONRPC=="2.0"&&string(m.ID)=="1"{return append([]byte{},line...),nil}}
 return nil,errors.New("stdio response unavailable")
}
