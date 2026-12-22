package feature_test

import (
	"encoding/json"
	"strings"
	"testing"

	"app/services/webchat"
	"app/tests"

	"go.laravel.com/laraveltest"
)

func TestWebChatSessionOriginIdentityMessagesAndHandoffState(t *testing.T) {
	const origin = "https://chat.example.com"
	const identitySecret = "0123456789abcdef0123456789abcdef"
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_GO_LIVE": "true", "CHICHI_WEB_CHAT_ENABLED": "true", "CHICHI_WEB_CHAT_ORIGINS": origin, "CHICHI_WEB_CHAT_IDENTITY_SECRET": identitySecret,
	}))
	// Feature page/API for widget is available.
	client.Get("/widget/chichi-webchat.js").AssertOK().AssertSee("chichi-webchat-widget")
	// Origin enforcement.
	client.WithHeader("Origin", "https://evil.example").PostJSON("/api/webchat/session", map[string]string{"visitor_id": "v1"}).AssertStatus(403)
	// Invalid identity signature is rejected.
	bad := client.WithHeader("Origin", origin).PostJSON("/api/webchat/session", map[string]string{"visitor_id": "v1", "subject": "user-1", "signature": "bad"})
	bad.AssertStatus(403)
	signature := webchat.SignIdentity(identitySecret, "user-1", "v1")
	res := client.WithHeader("Origin", origin).PostJSON("/api/webchat/session", map[string]string{"visitor_id": "v1", "subject": "user-1", "signature": signature})
	res.AssertOK()
	var sessionResponse struct {
		Token   string          `json:"token"`
		Session webchat.Session `json:"session"`
	}
	if err := json.Unmarshal([]byte(res.Body), &sessionResponse); err != nil || sessionResponse.Token == "" || sessionResponse.Session.ConversationID == "" || sessionResponse.Session.AuthenticatedAs != "user-1" {
		t.Fatalf("session response: %v %s", err, res.Body)
	}
	authClient := client.WithHeader("Origin", origin).WithHeader("Authorization", "Bearer "+sessionResponse.Token)
	// Sending a message stores the visitor message and creates an honest system
	// reply because no live AI provider is configured in this test.
	msgRes := authClient.PostJSON("/api/webchat/messages", map[string]any{"text": "Hello live chat"})
	msgRes.AssertOK()
	var messageResponse struct {
		Status   string            `json:"status"`
		Messages []webchat.Message `json:"messages"`
	}
	if err := json.Unmarshal([]byte(msgRes.Body), &messageResponse); err != nil || len(messageResponse.Messages) < 2 || messageResponse.Messages[0].Role != "visitor" {
		t.Fatalf("message response: %v %s", err, msgRes.Body)
	}
	if messageResponse.Messages[1].Role != "system" || !strings.Contains(messageResponse.Messages[1].Content, "unavailable") {
		t.Fatalf("unexpected fallback reply: %#v", messageResponse.Messages)
	}
	// Wrong origin cannot read the session.
	client.WithHeader("Origin", origin).WithHeader("Authorization", "Bearer "+sessionResponse.Token).Get("/api/webchat/messages?after_id=0").AssertOK()
	client.WithHeader("Origin", "https://evil.example").WithHeader("Authorization", "Bearer "+sessionResponse.Token).Get("/api/webchat/messages?after_id=0").AssertStatus(403)
	// Operator handoff state can be set and surfaces to the visitor.
	if err := webchat.SetStatus(client.Context(), "default", sessionResponse.Session.ConversationID, "human_pending"); err != nil {
		t.Fatal(err)
	}
	client.WithHeader("Origin", origin).WithHeader("Authorization", "Bearer "+sessionResponse.Token).Get("/api/webchat/messages?after_id=0").AssertSee("human_pending")
}
