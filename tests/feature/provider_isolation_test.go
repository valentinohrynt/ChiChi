package feature_test

import (
	"testing"

	"app/services/agent"
	"app/services/agent/providers"
	"app/tests"

	"go.laravel.com/laraveltest"
)

func TestProviderAndRouteWorkspaceIsolation(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_UNIFIED_PROVIDER_ENABLED": "true"}))
	ctx := client.Context()
	other := providers.Config{
		ID: "tenant-b", Workspace: "other", Type: providers.TypeOpenAICompatible, DisplayName: "Tenant B",
		BaseURL: "https://example.invalid/v1", Model: "tenant-model", APIKey: "tenant-secret",
		TimeoutMS: 2000, MaxRetries: 0, Enabled: true,
	}
	if err := providers.SaveStored(ctx, other, ""); err != nil {
		t.Fatalf("save other workspace provider: %v", err)
	}
	defaultList, err := providers.ListStoredForWorkspace(ctx, "default")
	if err != nil || len(defaultList) != 0 {
		t.Fatalf("default workspace listed another workspace provider: %v %#v", err, defaultList)
	}
	otherList, err := providers.ListStoredForWorkspace(ctx, "other")
	if err != nil || len(otherList) != 1 || otherList[0].APIKey != "" || !otherList[0].HasKey {
		t.Fatalf("other workspace provider listing: %v %#v", err, otherList)
	}
	registry, err := providers.LoadRegistryForWorkspace(ctx, "default")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Resolve("tenant-b"); err == nil {
		t.Fatal("default workspace registry resolved another workspace provider")
	}
	hijack := other
	hijack.Workspace = "default"
	hijack.DisplayName = "Hijacked"
	if err := providers.SaveStored(ctx, hijack, ""); err == nil {
		t.Fatal("cross-workspace provider overwrite accepted")
	}
	if err := providers.SaveRoute(ctx, providers.Route{ID: "cross", Workspace: "default", Primary: "tenant-b", MaxAttempts: 1}, ""); err == nil {
		t.Fatal("route referenced another workspace's provider")
	}
	if err := providers.SaveRoute(ctx, providers.Route{ID: "other-route", Workspace: "other", Primary: "tenant-b", MaxAttempts: 1}, ""); err != nil {
		t.Fatalf("workspace-owned route rejected: %v", err)
	}
	if routes, err := providers.ListRoutesForWorkspace(ctx, "default"); err != nil || len(routes) != 0 {
		t.Fatalf("default workspace listed another workspace route: %v %#v", err, routes)
	}
	if err := providers.DeleteStoredForWorkspace(ctx, "default", "tenant-b", otherList[0].Revision); err == nil {
		t.Fatal("cross-workspace provider deletion accepted")
	}
	// Execution-time validation rejects selecting another workspace's route.
	studio := agent.StudioConfig{Default: "support", Agents: []agent.Profile{{ID: "support", Name: "Support", RouteID: "other-route"}}}
	if err := agent.ValidateStudioIntegrations(ctx, studio, "default"); err == nil {
		t.Fatal("studio accepted a route outside its workspace")
	}
	if _, err := agent.RunDetailed(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{
		Studio: &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]}, Workspace: "default",
	}); err == nil {
		t.Fatal("runtime executed a route outside its workspace")
	}
	studio.Agents[0].RouteID = ""
	studio.Agents[0].ProviderID = "tenant-b"
	if err := agent.ValidateStudioIntegrations(ctx, studio, "default"); err == nil {
		t.Fatal("studio accepted a provider outside its workspace")
	}
	if err := providers.DeleteStoredForWorkspace(ctx, "other", "tenant-b", otherList[0].Revision); err == nil {
		t.Fatal("provider deletion succeeded while still referenced by a route")
	}
	routes, _ := providers.ListRoutesForWorkspace(ctx, "other")
	if len(routes) != 1 {
		t.Fatalf("other workspace routes: %#v", routes)
	}
	if err := providers.DeleteRouteForWorkspace(ctx, "other", "other-route", routes[0].Revision); err != nil {
		t.Fatal(err)
	}
	if err := providers.DeleteStoredForWorkspace(ctx, "other", "tenant-b", otherList[0].Revision); err != nil {
		t.Fatal(err)
	}
}
