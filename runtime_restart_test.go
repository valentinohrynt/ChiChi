package main

import (
 "testing"
 "time"
)

func TestWorkerRestartPolicy(t *testing.T){
 now:=time.Now()
 worker:=[]string{"queue:work","--queue=chatbot"}
 if _,ok:=workerRestartAllowed(false,worker,nil,now);ok{t.Fatal("enabled by default")}
 for _,args:=range [][]string{nil,{"schedule:work"}}{if _,ok:=workerRestartAllowed(true,args,nil,now);ok{t.Fatal("non-worker restart")}}
 var history []time.Time
 for i:=0;i<3;i++{var ok bool;history,ok=workerRestartAllowed(true,worker,history,now.Add(time.Duration(i)*time.Second));if !ok{t.Fatal("early limit")}}
 if _,ok:=workerRestartAllowed(true,worker,history,now.Add(time.Minute));ok{t.Fatal("crash loop allowed")}
 if _,ok:=workerRestartAllowed(true,worker,history,now.Add(6*time.Minute));!ok{t.Fatal("restart window did not reset")}
}
