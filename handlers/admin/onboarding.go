package admin

import (
	"net/url"
	"sort"
	"strings"

	"app/services"
	"app/services/agent"
	"app/services/operators"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func onboardingRedirect(step int, result, errText string) *web.Response {
	target := "/admin/onboarding?step=" + itoa(step)
	if result != "" {
		target += "&result=" + url.QueryEscape(result)
	}
	if errText != "" {
		target += "&error=" + url.QueryEscape(errText)
	}
	return web.Redirect(target)
}

func itoa(n int) string {
	if n < 1 {
		n = 1
	}
	if n > 7 {
		n = 7
	}
	return string(rune('0' + n))
}

func addOnboardingStep(list []int, step int) []int {
	for _, value := range list {
		if value == step {
			return list
		}
	}
	return append(list, step)
}

func removeOnboardingStep(list []int, step int) []int {
	out := make([]int, 0, len(list))
	for _, value := range list {
		if value != step {
			out = append(out, value)
		}
	}
	return out
}

func onboardingGatewaySettings(r *web.Request) []map[string]any {
	out := []map[string]any{}
	for id, c := range services.From(r).Gateways {
		if c.Type == "gowa" || c.Type == "gramrift" || c.Type == "telegram" || c.Type == "email" {
			out = append(out, map[string]any{"id": id, "type": c.Type, "enabled": c.Enabled, "url": c.URL, "account": c.Account, "device": c.Device, "profile": c.Profile, "auth": c.Auth, "username": c.Username, "allowed": c.Allowed, "allow_all": c.AllowAll, "blocked": c.Blocked, "auto_read": c.AutoRead, "auto_typing": c.AutoTyping, "active_presence": c.ActivePresence, "inbound_media": c.InboundMedia, "inbound_audio": c.InboundAudio, "inbound_video": c.InboundVideo, "outbound_audio": c.OutboundAudio, "operator_actions": c.OperatorActions, "operator_media": c.OperatorMedia, "operator_preview": c.OperatorPreview, "observe_changes": c.ObserveChanges, "observe_receipts": c.ObserveReceipts, "allow_experimental_media": c.ExperimentalMedia, "has_secret": c.Secret != ""})
		}
	}
	return out
}

func OnboardingPage(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	status, err := services.LoadOnboardingStatus(r)
	if err != nil {
		return web.Abort(503)
	}
	if status.Revision == "env" && status.Needed {
		state := status.State
		if q := r.URL.Query().Get("step"); len(q) == 1 && q[0] >= '1' && q[0] <= '7' {
			state.Step = int(q[0] - '0')
		}
		if err := services.SaveOnboardingState(r, state, "env"); err != nil {
			return web.Abort(503)
		}
		status.State = state
		status.Revision = "saved"
		status.Needed = false
	}
	profile, profileRevision, err := services.LoadBusinessProfile(r)
	if err != nil {
		return web.Abort(503)
	}
	ai, aiRevision, err := services.AIConfig(r)
	if err != nil {
		return web.Abort(503)
	}
	studio, studioRevision, err := agent.LoadStudio(r)
	if err != nil {
		return web.Abort(503)
	}
	docs, err := agent.ListDocuments(r)
	if err != nil {
		return web.Abort(503)
	}
	v := services.From(r).Vector
	embedding := agent.DocumentEmbedding{Key: v.VoyageKey, Model: v.Model}
	progress, err := agent.DocumentProgress(r, embedding)
	if err != nil {
		return web.Abort(503)
	}
	_, gatewayRevision, _ := services.GatewaySnapshot(r)
	verifications, err := services.LoadChannelVerifications(r)
	if err != nil {
		return web.Abort(503)
	}
	flags := services.From(r).Features
	return inertia.Render("Onboarding", inertia.Props{
		"business": profile.Name, "role": "admin", "step": status.State.Step, "revision": status.Revision,
		"completed": status.State.Completed, "skipped": status.State.Skipped,
		"skipped_steps": status.State.SkippedSteps, "completed_steps": status.State.CompletedSteps,
		"profile": profile, "profile_revision": profileRevision,
		"ai":               map[string]any{"provider": ai.Provider, "model": ai.Model, "has_key": ai.Key != "", "revision": aiRevision},
		"gateway_settings": onboardingGatewaySettings(r), "gateway_revision": gatewayRevision,
		"channel_verifications": verifications,
		"live":                  services.From(r).LiveEnabled, "gateway_save": r.URL.Query().Get("gateway_save"), "gateway_error": r.URL.Query().Get("gateway_error"),
		"studio": studio.Public(), "studio_revision": studioRevision,
		"documents": docs, "index_progress": progress, "embedding_ready": embedding.Ready(),
		"checklist": status.Checklist, "channels": status.Channels,
		"flags":  map[string]bool{"telegram_enabled": flags.TelegramEnabled, "email_enabled": flags.EmailEnabled, "web_chat_enabled": flags.WebChatEnabled, "web_chat_origins": services.WebChatConfigured(r)},
		"result": r.URL.Query().Get("result"), "error": r.URL.Query().Get("error"), "probe": r.URL.Query().Get("probe"),
	})
}

func OnboardingAction(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Action            string   `json:"action"`
		Step              int      `json:"step"`
		CompletedStep     int      `json:"completed_step"`
		Name              string   `json:"name"`
		Category          string   `json:"category"`
		Description       string   `json:"description"`
		Language          string   `json:"language"`
		Timezone          string   `json:"timezone"`
		Provider          string   `json:"provider"`
		Model             string   `json:"model"`
		Key               string   `json:"key"`
		Revision          string   `json:"revision"`
		Personality       string   `json:"personality"`
		Capabilities      []string `json:"capabilities"`
		ExtraInstructions string   `json:"extra_instructions"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	state, stateRevision, err := services.LoadOnboardingState(r)
	if err != nil {
		return web.Abort(503)
	}
	advance := func(step int, result string, completed int) *web.Response {
		next := state
		next.Step = step
		if completed > 0 && completed <= 7 {
			next.CompletedSteps = addOnboardingStep(next.CompletedSteps, completed)
			next.SkippedSteps = removeOnboardingStep(next.SkippedSteps, completed)
		}
		if err := services.SaveOnboardingState(r, next, stateRevision); err != nil {
			return onboardingRedirect(step, "", "Setup progress could not be saved. Please try again.")
		}
		return onboardingRedirect(step, result, "")
	}
	switch f.Action {
	case "save_progress":
		next := state
		next.Step = f.Step
		if f.CompletedStep > 0 && f.CompletedStep <= 7 {
			next.CompletedSteps = addOnboardingStep(next.CompletedSteps, f.CompletedStep)
			next.SkippedSteps = removeOnboardingStep(next.SkippedSteps, f.CompletedStep)
		}
		if err := services.SaveOnboardingState(r, next, stateRevision); err != nil {
			return onboardingRedirect(f.Step, "", "Setup progress could not be saved. Please try again.")
		}
		return onboardingRedirect(f.Step, "", "")
	case "skip_step":
		if f.Step < 1 || f.Step > 7 {
			return web.Abort(422)
		}
		next := state
		next.SkippedSteps = addOnboardingStep(next.SkippedSteps, f.Step)
		next.CompletedSteps = removeOnboardingStep(next.CompletedSteps, f.Step)
		if f.Step < 7 {
			next.Step = f.Step + 1
		}
		if err := services.SaveOnboardingState(r, next, stateRevision); err != nil {
			return onboardingRedirect(f.Step, "", "Setup progress could not be saved. Please try again.")
		}
		return onboardingRedirect(next.Step, "skipped", "")
	case "skip":
		next := state
		next.Skipped = true
		if err := services.SaveOnboardingState(r, next, stateRevision); err != nil {
			return onboardingRedirect(state.Step, "", "Setup progress could not be saved. Please try again.")
		}
		return web.Redirect("/admin?section=overview")
	case "profile":
		if len(f.Name) > 255 || len(f.Category) > 120 || len(f.Description) > 2000 || len(f.Language) > 16 || len(f.Timezone) > 64 {
			return onboardingRedirect(1, "", "Please shorten the business profile fields.")
		}
		_, profileRevision, err := services.LoadBusinessProfile(r)
		if err != nil {
			return web.Abort(503)
		}
		if strings.TrimSpace(f.Name) == "" {
			return onboardingRedirect(1, "", "Enter your business name to continue.")
		}
		if err := services.SaveBusinessProfile(r, services.BusinessProfile{Name: f.Name, Category: f.Category, Description: f.Description, Language: f.Language, Timezone: f.Timezone}, profileRevision); err != nil {
			return onboardingRedirect(1, "", "Business profile could not be saved. Check the fields and try again.")
		}
		_ = recordAudit(r, "business_profile.update", "business_profile", "default", "success", map[string]any{"name": f.Name})
		return advance(2, "profile_saved", 1)
	case "ai":
		prev, currentRevision, err := services.AIConfig(r)
		if err != nil {
			return web.Abort(503)
		}
		if currentRevision != f.Revision {
			return onboardingRedirect(2, "", "Settings changed in another window. Reload and try again.")
		}
		if f.Key == "" && prev.Provider == f.Provider {
			f.Key = prev.Key
		}
		business := strings.TrimSpace(f.Name)
		if business == "" {
			if profile, _, err := services.LoadBusinessProfile(r); err == nil {
				business = profile.Name
			}
		}
		if business == "" {
			business = prev.Business
		}
		cfg := agent.Config{Provider: f.Provider, Model: strings.TrimSpace(f.Model), Key: f.Key, Business: business}
		if err := services.SaveAI(r, cfg, f.Revision); err != nil {
			return onboardingRedirect(2, "", "We couldn't connect to your AI service. Check the provider, model and access key, then try again.")
		}
		return advance(3, "ai_saved", 2)
	case "probe_ai":
		prev, currentRevision, err := services.AIConfig(r)
		if err != nil {
			return web.Abort(503)
		}
		if currentRevision != f.Revision {
			return web.Redirect("/admin/onboarding?step=2&probe=stale")
		}
		if f.Key == "" && prev.Provider == f.Provider {
			f.Key = prev.Key
		}
		business := prev.Business
		if profile, _, err := services.LoadBusinessProfile(r); err == nil && profile.Name != "" {
			business = profile.Name
		}
		if agent.Probe(r, agent.Config{Provider: f.Provider, Model: strings.TrimSpace(f.Model), Key: f.Key, Business: business}) != nil {
			return web.Redirect("/admin/onboarding?step=2&probe=failed")
		}
		return web.Redirect("/admin/onboarding?step=2&probe=ok")
	case "assistant":
		studio, revision, err := agent.LoadStudio(r)
		if err != nil {
			return web.Abort(503)
		}
		if revision != f.Revision {
			return onboardingRedirect(4, "", "Assistant configuration changed in another window. Reload and try again.")
		}
		profile, _, err := services.LoadBusinessProfile(r)
		if err != nil {
			return web.Abort(503)
		}
		businessName := strings.TrimSpace(profile.Name)
		if businessName == "" {
			businessName = "your business"
		}
		name := strings.TrimSpace(f.Name)
		if name == "" {
			name = "My Assistant"
		}
		targetID := studio.Default
		var target agent.Profile
		found := false
		if targetID != "" {
			target, found = studio.Find(targetID)
		}
		if !found {
			targetID = "primary-assistant"
			target, found = studio.Find(targetID)
		}
		if !found {
			target = agent.Profile{ID: targetID}
		}
		caps := map[string]bool{}
		for _, c := range f.Capabilities {
			caps[c] = true
		}
		tools := map[string]bool{}
		commerce := false
		addTools := func(keys ...string) {
			commerce = true
			for _, k := range keys {
				tools[k] = true
			}
		}
		if caps["recommend_products"] {
			addTools("catalog_overview", "search_offerings", "get_offering_details", "filter_offerings", "count_offerings", "get_knowledge")
		}
		if caps["explain_products"] {
			addTools("catalog_overview", "search_offerings", "get_offering_details", "filter_offerings", "count_offerings", "find_similar_offerings", "get_knowledge")
		}
		if caps["customer_info"] {
			addTools("lookup_customer_status", "get_knowledge")
		}
		if caps["bookings"] {
			addTools("prepare_business_request", "get_knowledge", "lookup_customer_status")
		}
		if caps["collect_info"] {
			addTools("prepare_business_request", "get_knowledge")
		}
		personality := map[string]string{
			"friendly":     "Be warm, friendly and helpful while staying clear and accurate.",
			"professional": "Be professional, concise and precise in every reply.",
			"casual":       "Be casual and conversational while remaining respectful and accurate.",
			"formal":       "Be formal, polite and structured in every reply.",
		}[f.Personality]
		if personality == "" {
			personality = "Be friendly, helpful and concise."
		}
		language := strings.TrimSpace(f.Language)
		if language == "" {
			language = profile.Language
		}
		if language == "" {
			language = "en"
		}
		lines := []string{
			"You are " + name + ", the AI assistant for " + businessName + ".",
			"Always reply in the same language as the customer's latest message. If the customer's message is short or ambiguous, keep using the language the customer has already used in the conversation; never switch to English or another language on your own. Only when the customer's language is not yet known, use language code " + language + ". " + personality,
		}
		if strings.TrimSpace(profile.Description) != "" {
			lines = append(lines, "Business context: "+strings.TrimSpace(profile.Description))
		}
		capabilityText := []string{}
		if caps["answer_questions"] {
			capabilityText = append(capabilityText, "answer customer questions from approved business knowledge")
		}
		if caps["recommend_products"] || caps["explain_products"] {
			capabilityText = append(capabilityText, "recommend products and explain verified product details")
		}
		if caps["customer_info"] {
			capabilityText = append(capabilityText, "help customers check their own order or request status")
		}
		if caps["bookings"] {
			capabilityText = append(capabilityText, "help customers prepare booking requests for human confirmation")
		}
		if caps["collect_info"] {
			capabilityText = append(capabilityText, "collect customer requirements and prepare business requests for human review")
		}
		if caps["escalate"] {
			capabilityText = append(capabilityText, "escalate to a human when the request is unclear, sensitive or outside approved knowledge")
		}
		if len(capabilityText) > 0 {
			lines = append(lines, "Your responsibilities: "+strings.Join(capabilityText, "; ")+".")
		}
		lines = append(lines, "Never invent prices, stock, policies or availability. Use approved tools and data. Never claim an external action was completed when it is only prepared for review.")
		if strings.TrimSpace(f.ExtraInstructions) != "" {
			lines = append(lines, "Additional owner instructions: "+strings.TrimSpace(f.ExtraInstructions))
		}
		instructions := strings.Join(lines, " ")
		runes := []rune(instructions)
		if len(runes) > 4000 {
			instructions = string(runes[:4000])
		}
		target.Name = name
		target.Description = "Business assistant configured during setup."
		target.Instructions = instructions
		target.Retrieval = "lexical"
		target.HumanHandoff = caps["escalate"]
		target.Commerce = commerce
		if commerce {
			keys := make([]string, 0, len(tools))
			for k := range tools {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			target.RestrictTools = true
			target.Tools = keys
		} else {
			target.RestrictTools = false
			target.Tools = nil
		}
		if target.Documents == nil {
			target.Documents = []string{}
		}
		if target.Delegates == nil {
			target.Delegates = []string{}
		}
		if found {
			for i := range studio.Agents {
				if studio.Agents[i].ID == target.ID {
					studio.Agents[i] = target
				}
			}
		} else {
			studio.Agents = append(studio.Agents, target)
		}
		studio.Default = target.ID
		if err := agent.SaveStudio(r, studio, f.Revision); err != nil {
			return onboardingRedirect(4, "", "Assistant configuration could not be saved. Check the details and try again.")
		}
		_ = recordAudit(r, "onboarding.assistant", "agent_studio", target.ID, "success", map[string]any{"capabilities": f.Capabilities})
		return advance(5, "assistant_saved", 4)
	case "complete":
		checklist, _, err := services.LoadSetupChecklist(r)
		if err != nil {
			return web.Abort(503)
		}
		if !checklist.BusinessProfile {
			return onboardingRedirect(7, "", "Add your business profile before finishing setup.")
		}
		if !checklist.AIService {
			return onboardingRedirect(7, "", "Connect and verify an AI service before finishing setup.")
		}
		if !checklist.Assistant {
			return onboardingRedirect(7, "", "Configure your AI assistant before finishing setup.")
		}
		next := state
		next.Step = 7
		next.Completed = true
		next.Skipped = false
		next.CompletedSteps = addOnboardingStep(next.CompletedSteps, 7)
		next.SkippedSteps = removeOnboardingStep(next.SkippedSteps, 7)
		if err := services.SaveOnboardingState(r, next, stateRevision); err != nil {
			return onboardingRedirect(7, "", "Setup could not be completed. Please try again.")
		}
		_ = recordAudit(r, "onboarding.complete", "onboarding", "default", "success", map[string]any{"channels": checklist.Channel, "knowledge": checklist.Knowledge})
		return web.Redirect("/admin?section=overview&operation=saved")
	default:
		return web.Abort(422)
	}
}
