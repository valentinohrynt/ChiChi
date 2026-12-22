package gateways
import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
func TestInboundAllowAllDirectSenders(t *testing.T) {
	c := Connection{Type: "gowa", Enabled: true, Account: "device", Device: "device", AllowAll: true}
	if !c.InboundSenderPolicyConfigured() {
		t.Fatal("gowa allow_all policy not accepted")
	}
	if !(Connection{Type: "gramrift", Enabled: true, Account: "123", Profile: "default", AllowAll: true}).InboundSenderPolicyConfigured() {
		t.Fatal("gramrift allow_all policy not accepted")
	}
	for name, conn := range map[string]Connection{
		"gowa empty allowlist":     {Type: "gowa", Enabled: true, Account: "device"},
		"gramrift empty allowlist": {Type: "gramrift", Enabled: true, Account: "123", Profile: "default"},
		"telegram allow_all":       {Type: "telegram", Enabled: true, Account: "device", AllowAll: true},
		"email allow_all":          {Type: "email", Enabled: true, Account: "device", AllowAll: true},
		"generic allow_all":        {Type: "generic", Enabled: true, Account: "device", AllowAll: true},
	} {
		if conn.InboundSenderPolicyConfigured() {
			t.Fatalf("%s accepted without supported sender policy", name)
		}
	}
	cases := []struct {
		name, chat, from string
		isGroup, fromMe  bool
		wantOK           bool
	}{
		{"direct phone", "628111111111@s.whatsapp.net", "628111111111@s.whatsapp.net", false, false, true},
		{"direct lid", "123456789012345@lid", "123456789012345@lid", false, false, true},
		{"group chat", "120363000000000001@g.us", "628111111111@s.whatsapp.net", false, false, false},
		{"group metadata", "628111111111@s.whatsapp.net", "628111111111@s.whatsapp.net", true, false, false},
		{"status broadcast", "status@broadcast", "status@broadcast", false, false, false},
		{"newsletter", "120363000000000002@newsletter", "120363000000000002@newsletter", false, false, false},
		{"from me", "628111111111@s.whatsapp.net", "628111111111@s.whatsapp.net", false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{
				"event": "message", "device_id": "device",
				"payload": map[string]any{
					"id": "m1", "chat_id": tc.chat, "from": tc.from, "body": "synthetic",
					"is_from_me": tc.fromMe, "is_group": tc.isGroup,
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			e, err := Decode(raw)
			if err != nil {
				t.Fatal(err)
			}
			_, err = NormalizeText(c, e)
			if (err == nil) != tc.wantOK {
				t.Fatalf("NormalizeText error=%v wantOK=%v", err, tc.wantOK)
			}
		})
	}
	blocked := c
	blocked.Blocked = []string{"628222222222"}
	raw, _ := json.Marshal(map[string]any{
		"event": "message", "device_id": "device",
		"payload": map[string]any{
			"id": "m2", "chat_id": "628222222222@s.whatsapp.net", "from": "628222222222@s.whatsapp.net",
			"body": "synthetic", "is_from_me": false, "is_group": false,
		},
	})
	e, _ := Decode(raw)
	if _, err := NormalizeText(blocked, e); err == nil {
		t.Fatal("blocked sender accepted under allow_all")
	}
}

func TestAllowAllToggleAcceptsSendersOutsideAllowlist(t *testing.T) {
	gowa := Connection{Type: "gowa", Enabled: true, Account: "device", Device: "device", Allowed: []string{"628111"}}
	gramrift := Connection{Type: "gramrift", Enabled: true, Account: "123", Profile: "default", Allowed: []string{"111"}}
	for name, tc := range map[string]struct {
		conn Connection
		body string
	}{
		"gowa": {gowa, `{"event":"message","device_id":"device","payload":{"id":"m1","chat_id":"628999@s.whatsapp.net","from":"628999@s.whatsapp.net","body":"hello","is_from_me":false}}`},
		"gramrift": {gramrift, `{"event":"message","device_id":"123","profile_id":"default","payload":{"id":"mid.1","chat_id":"456","from":"999","body":"hello","is_from_me":false}}`},
	} {
		e, err := Decode([]byte(tc.body))
		if err != nil {
			t.Fatal(name, err)
		}
		if _, err := NormalizeText(tc.conn, e); err == nil {
			t.Fatalf("%s allowlist off accepted non-allowlisted sender", name)
		}
		tc.conn.AllowAll = true
		if _, err := NormalizeText(tc.conn, e); err != nil {
			t.Fatalf("%s allow-all toggle rejected non-allowlisted sender: %v", name, err)
		}
	}
}
