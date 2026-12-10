package gateways
import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)
func TestExactSignature(t *testing.T){
	secret:=strings.Repeat("a",32);body:=[]byte(`{"event":"webhook.test"}`)
	mac:=hmac.New(sha256.New,[]byte(secret));mac.Write(body)
	sig:="sha256="+hex.EncodeToString(mac.Sum(nil))
	if !Verify(secret,sig,body)||Verify(secret,sig,append(body,' '))||Verify("short",sig,body){t.Fatal("signature check failed")}
}
func TestAccountScopedNormalization(t *testing.T){
	e,err:=Decode([]byte(`{"event":"message","device_id":"123","session_id":"default","profile_id":"store","payload":{"id":"mid.1","chat_id":"456","thread_id":"789","from":"222","is_from_me":false,"body":"Hello"}}`))
	if err!=nil{t.Fatal(err)}
	c:=Connection{Type:"gramrift",Enabled:true,Account:"123",Profile:"store",Allowed:[]string{"222"}}
	m,err:=NormalizeText(c,e);if err!=nil||m.Device!="store"||m.Chat!="456"||m.Target!="789"{t.Fatalf("normalize failed: %v",err)}
	a,b:=m.Keys("ig-shop");x,y:=m.Keys("another")
	if a==x||b==y{t.Fatal("connection isolation failed")}
	c.Profile="other";if _,err:=NormalizeText(c,e);err==nil{t.Fatal("profile mismatch accepted")}
	c.Profile="store";c.Blocked=[]string{"222"};if _,err:=NormalizeText(c,e);err==nil{t.Fatal("blocklist ignored")}
}
