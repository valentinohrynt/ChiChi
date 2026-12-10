package queuerouting

import "testing"

func TestStableScopeRouting(t *testing.T) {
 if ForScope("scope",0)!=Base || ForScope("",4)!=Base || ForScope("scope",9)!=Base { t.Fatal("invalid default route") }
 seen:=map[string]bool{}
 for i:=0;i<100;i++ {
  scope:=string(rune('a'+i))
  q:=ForScope(scope,4)
  if q!=ForScope(scope,4)||q==Base {t.Fatal("unstable route")}
  seen[q]=true
 }
 if len(seen)!=4 {t.Fatal("shards not used",seen)}
 if got:=Workers(4);len(got)!=6||got[0]!=Base||got[5]!=Social {t.Fatal(got)}
}
func TestEnvironmentOptIn(t *testing.T) {
 t.Setenv("CHICHI_CHATBOT_QUEUE_SHARDS","")
 if Shards()!=0||SocialQueue()!=Base {t.Fatal("default routing changed")}
 t.Setenv("CHICHI_CHATBOT_QUEUE_SHARDS","3")
 if Shards()!=3||SocialQueue()!=Social {t.Fatal("opt-in not applied")}
}
