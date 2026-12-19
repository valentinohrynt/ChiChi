package feature_test

import (
	"errors"
	"testing"
	"time"

	"app/services/agent/adk"
	"app/services/agent/providers"
	"app/tests"

	adksession "google.golang.org/adk/session"
)

func TestADKSessionPersistsEventsAndStripsTemporaryState(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := adk.NewDBSessionService()
	created, err := service.Create(ctx, &adksession.CreateRequest{AppName: "chichi", UserID: "ws", SessionID: "s1", State: map[string]any{"session:topic": "billing", "temp:scratch": "local"}})
	if err != nil {
		t.Fatal(err)
	}
	if created.Session.ID() != "s1" {
		t.Fatalf("session ID %q", created.Session.ID())
	}
	if _, err := service.Create(ctx, &adksession.CreateRequest{AppName: "chichi", UserID: "ws", SessionID: "s1"}); err == nil {
		t.Fatal("duplicate session accepted")
	}
	got, err := service.Get(ctx, &adksession.GetRequest{AppName: "chichi", UserID: "ws", SessionID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if v, err := got.Session.State().Get("session:topic"); err != nil || v != "billing" {
		t.Fatalf("state: %v %v", v, err)
	}
	if _, err := got.Session.State().Get("temp:scratch"); !errors.Is(err, adksession.ErrStateKeyNotExist) {
		t.Fatalf("temporary state persisted: %v", err)
	}
	event := adksession.NewEvent("inv-1")
	event.Author = "agent"
	event.Timestamp = time.Now().UTC()
	event.Actions.StateDelta = map[string]any{"session:last": "hello", "temp:ephemeral": "x"}
	if err := service.AppendEvent(ctx, got.Session, event); err != nil {
		t.Fatal(err)
	}
	partial := adksession.NewEvent("inv-1")
	partial.Partial = true
	if err := service.AppendEvent(ctx, got.Session, partial); err != nil {
		t.Fatal(err)
	}
	fresh, err := service.Get(ctx, &adksession.GetRequest{AppName: "chichi", UserID: "ws", SessionID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := fresh.Session.State().Get("session:last"); v != "hello" {
		t.Fatalf("appended state missing: %v", v)
	}
	if _, err := fresh.Session.State().Get("temp:ephemeral"); !errors.Is(err, adksession.ErrStateKeyNotExist) {
		t.Fatalf("temporary delta persisted: %v", err)
	}
	if fresh.Session.Events().Len() != 1 {
		t.Fatalf("expected one persisted event, got %d", fresh.Session.Events().Len())
	}
	last := fresh.Session.Events().At(0)
	if _, exists := last.Actions.StateDelta["temp:ephemeral"]; exists {
		t.Fatalf("temporary state left in event: %#v", last.Actions.StateDelta)
	}
	limited, err := service.Get(ctx, &adksession.GetRequest{AppName: "chichi", UserID: "ws", SessionID: "s1", NumRecentEvents: 1})
	if err != nil || limited.Session.Events().Len() != 1 {
		t.Fatalf("recent filter failed: %v %d", err, limited.Session.Events().Len())
	}
	listed, err := service.List(ctx, &adksession.ListRequest{AppName: "chichi", UserID: "ws"})
	if err != nil || len(listed.Sessions) != 1 {
		t.Fatalf("list failed: %v %v", err, listed)
	}
	if err := service.Delete(ctx, &adksession.DeleteRequest{AppName: "chichi", UserID: "ws", SessionID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, &adksession.GetRequest{AppName: "chichi", UserID: "ws", SessionID: "s1"}); !errors.Is(err, adksession.ErrNotFound) {
		t.Fatalf("deleted session still available: %v", err)
	}
}

func TestProviderStoreRedactionRotationAndRouteChecks(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	cfg := providers.Config{ID: "openai-main", Workspace: "default", Type: providers.TypeOpenAI, DisplayName: "OpenAI", Model: "gpt-5", APIKey: "secret-1", Enabled: true}
	if err := providers.SaveStored(ctx, cfg, ""); err != nil {
		t.Fatal(err)
	}
	list, err := providers.ListStored(ctx)
	if err != nil || len(list) != 1 || list[0].APIKey != "" || !list[0].HasKey {
		t.Fatalf("redacted list: %#v %v", list, err)
	}
	oldRevision := list[0].Revision
	update := cfg
	update.APIKey = ""
	update.Model = "gpt-5.1"
	if err := providers.SaveStored(ctx, update, oldRevision); err != nil {
		t.Fatal(err)
	}
	registry, err := providers.LoadRegistry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := registry.Resolve("openai-main")
	if err != nil || resolved.Config().APIKey != "secret-1" {
		t.Fatalf("key rotation lost secret: %#v %v", resolved, err)
	}
	if err := providers.SaveStored(ctx, update, oldRevision); err == nil {
		t.Fatal("stale revision accepted")
	}
	if err := providers.SaveRoute(ctx, providers.Route{ID: "default", Primary: "missing"}, ""); err == nil {
		t.Fatal("route with unknown provider accepted")
	}
	if err := providers.SaveRoute(ctx, providers.Route{ID: "default", Primary: "openai-main"}, ""); err != nil {
		t.Fatal(err)
	}
	current, _ := providers.ListStored(ctx)
	if err := providers.DeleteStored(ctx, "openai-main", current[0].Revision); err == nil {
		t.Fatal("provider in use was deleted")
	}
}
