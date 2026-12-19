package crm

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"app/services/integrations"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

var (
	sentencePattern      = regexp.MustCompile(`[^.!?\n]+[.!?]?`)
	preferenceIDPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	needKeywords         = []string{"need", "want", "looking for", "budget", "price", "book", "order", "refund", "butuh", "ingin", "mau", "harga", "pesan", "booking", "reservasi"}
	commitmentKeywords   = []string{"will ", "follow up", "confirm", "akan ", "tindak lanjut", "konfirmasi"}
)

type conversationMessage struct {
	ID         int64
	GatewayID  string
	Status     string
	MediaKind  string
	Customer   string
	Assistant  string
	CreatedAt  time.Time
}

type storedMessageRow struct {
	ID        int64     `db:"id"`
	GatewayID string    `db:"gateway_id"`
	Payload   string    `db:"payload"`
	Answer    *string   `db:"answer"`
	Status    string    `db:"status"`
	CreatedAt time.Time `db:"created_at"`
}

type storedMessagePayload struct {
	Text      string `json:"Text"`
	MediaKind string `json:"MediaKind"`
}

func loadConversationMessages(ctx context.Context, scope string, limit int) ([]conversationMessage, error) {
	if !ValidScope(scope) {
		return nil, errors.New("invalid conversation")
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := db.Select[storedMessageRow](ctx, "select id,gateway_id,payload,answer,status,created_at from chichi_messages where scope=? and status!='erased' order by id desc limit ?", scope, limit)
	if err != nil {
		return nil, err
	}
	out := make([]conversationMessage, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		rawPayload, err := crypt.DecryptString(ctx, row.Payload)
		if err != nil {
			return nil, errors.New("conversation message corrupted")
		}
		var payload storedMessagePayload
		if strings.HasPrefix(strings.TrimSpace(rawPayload), "{") {
			_ = json.Unmarshal([]byte(rawPayload), &payload)
		}
		answer := ""
		if row.Answer != nil {
			answer, err = crypt.DecryptString(ctx, *row.Answer)
			if err != nil {
				return nil, errors.New("conversation reply corrupted")
			}
		}
		out = append(out, conversationMessage{
			ID: row.ID, GatewayID: row.GatewayID, Status: row.Status, MediaKind: payload.MediaKind,
			Customer: strings.TrimSpace(payload.Text), Assistant: strings.TrimSpace(answer), CreatedAt: row.CreatedAt,
		})
	}
	return out, nil
}

func appendUniqueBounded(target *[]string, seen map[string]bool, value string, max int) {
	value = strings.TrimSpace(value)
	if value == "" || seen[value] || len(*target) >= max {
		return
	}
	if len([]rune(value)) > 180 {
		value = string([]rune(value)[:180])
	}
	seen[value] = true
	*target = append(*target, value)
}

func splitSentences(text string) []string {
	matches := sentencePattern.FindAllString(text, 100)
	out := make([]string, 0, len(matches))
	for _, item := range matches {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func containsKeyword(text string, keywords []string) bool {
	lower := strings.ToLower(text)
	for _, keyword := range keywords {
		if strings.Contains(lower, keyword) {
			return true
		}
	}
	return false
}

type ConversationSummary struct {
	Workspace         string    `json:"workspace"`
	Scope             string    `json:"scope"`
	Needs             []string  `json:"needs"`
	Unresolved        []string  `json:"unresolved"`
	Commitments       []string  `json:"commitments"`
	NextActions       []string  `json:"next_actions"`
	ProductReferences []string  `json:"product_references"`
	SourceMessageIDs  []int64   `json:"source_message_ids"`
	MessageCount      int       `json:"message_count"`
	GeneratedBy       string    `json:"generated_by"`
	UpdatedAt         time.Time `json:"updated_at"`
	Stale             bool      `json:"stale,omitempty"`
}

type summaryRow struct {
	Workspace       string    `db:"workspace"`
	Scope           string    `db:"scope"`
	Ciphertext      string    `db:"ciphertext"`
	GeneratedBy     string    `db:"generated_by"`
	SourceMessageID int64     `db:"source_message_id"`
	MessageCount    int       `db:"message_count"`
	UpdatedAt       time.Time `db:"updated_at"`
}

// RefreshConversationSummary derives a bounded, source-linked operator summary
// from existing conversation/CRM/request state. It never modifies customer data.
func RefreshConversationSummary(ctx context.Context, workspace, scope, generatedBy string) (ConversationSummary, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return ConversationSummary{}, err
	}
	if !ValidScope(scope) {
		return ConversationSummary{}, errors.New("invalid conversation")
	}
	messages, err := loadConversationMessages(ctx, scope, 20)
	if err != nil {
		return ConversationSummary{}, err
	}
	if len(messages) == 0 {
		return ConversationSummary{}, errors.New("conversation unavailable")
	}
	summary := ConversationSummary{
		Workspace: workspace, Scope: scope, Needs: []string{}, Unresolved: []string{},
		Commitments: []string{}, NextActions: []string{}, ProductReferences: []string{},
		SourceMessageIDs: []int64{}, GeneratedBy: generatedBy, UpdatedAt: time.Now().UTC(),
	}
	if summary.GeneratedBy == "" {
		summary.GeneratedBy = "rules"
	}
	needsSeen, unresolvedSeen, commitSeen := map[string]bool{}, map[string]bool{}, map[string]bool{}
	var allCustomer, allText strings.Builder
	for _, message := range messages {
		summary.SourceMessageIDs = append(summary.SourceMessageIDs, message.ID)
		summary.MessageCount++
		if message.Customer != "" {
			allCustomer.WriteString(message.Customer)
			allCustomer.WriteByte('\n')
			allText.WriteString(message.Customer)
			allText.WriteByte('\n')
			for _, sentence := range splitSentences(message.Customer) {
				if strings.Contains(sentence, "?") {
					appendUniqueBounded(&summary.Unresolved, unresolvedSeen, sentence, 5)
				}
				if containsKeyword(sentence, needKeywords) {
					appendUniqueBounded(&summary.Needs, needsSeen, sentence, 5)
				}
			}
		}
		if message.Assistant != "" {
			allText.WriteString(message.Assistant)
			allText.WriteByte('\n')
			for _, sentence := range splitSentences(message.Assistant) {
				if containsKeyword(sentence, commitmentKeywords) {
					appendUniqueBounded(&summary.Commitments, commitSeen, sentence, 5)
				}
			}
		}
	}
	type offeringHint struct {
		SKU  string `db:"sku"`
		Name string `db:"name"`
	}
	offerings, _ := db.Select[offeringHint](ctx, "select sku,name from chichi_offerings where published=? order by id limit 500", true)
	lowerText := strings.ToLower(allText.String())
	for _, offering := range offerings {
		if len(offering.SKU) >= 3 && strings.Contains(lowerText, strings.ToLower(offering.SKU)) {
			summary.ProductReferences = append(summary.ProductReferences, offering.SKU+" - "+offering.Name)
		} else if len([]rune(offering.Name)) >= 4 && strings.Contains(lowerText, strings.ToLower(offering.Name)) {
			summary.ProductReferences = append(summary.ProductReferences, offering.SKU+" - "+offering.Name)
		}
		if len(summary.ProductReferences) >= 5 {
			break
		}
	}
	contact, err := Get(ctx, scope)
	if err != nil {
		return ConversationSummary{}, err
	}
	actionSeen := map[string]bool{}
	if len(summary.Unresolved) > 0 {
		appendUniqueBounded(&summary.NextActions, actionSeen, "Answer unresolved customer questions", 5)
	}
	if len(summary.Needs) > 0 {
		appendUniqueBounded(&summary.NextActions, actionSeen, "Confirm customer needs and constraints", 5)
	}
	if contact.Stage == "new" || contact.Stage == "lead" {
		appendUniqueBounded(&summary.NextActions, actionSeen, "Qualify customer and update pipeline stage", 5)
	}
	if contact.Scope != "" && Assigned(contact) == "" {
		appendUniqueBounded(&summary.NextActions, actionSeen, "Assign an operator", 5)
	}
	pendingRequests, _ := db.SelectOne[int64](ctx, "select count(*) from chichi_requests where scope=? and status in ('draft','processing','unknown','received')", scope)
	if pendingRequests > 0 {
		appendUniqueBounded(&summary.NextActions, actionSeen, "Review unresolved business request", 5)
	}
	if len(summary.NextActions) == 0 {
		appendUniqueBounded(&summary.NextActions, actionSeen, "Review conversation before next reply", 5)
	}
	raw, err := json.Marshal(summary)
	if err != nil {
		return summary, err
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return summary, err
	}
	var lastID int64
	if len(summary.SourceMessageIDs) > 0 {
		lastID = summary.SourceMessageIDs[len(summary.SourceMessageIDs)-1]
	}
	now := time.Now().UTC()
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "delete from chichi_crm_summaries where workspace=? and scope=?", workspace, scope); err != nil {
			return err
		}
		_, err := db.Exec(ctx, "insert into chichi_crm_summaries (workspace,scope,ciphertext,generated_by,source_message_id,message_count,created_at,updated_at) values (?,?,?,?,?,?,?,?)",
			workspace, scope, sealed, summary.GeneratedBy, lastID, summary.MessageCount, now, now)
		return err
	})
	return summary, err
}

func GetConversationSummary(ctx context.Context, workspace, scope string) (ConversationSummary, bool, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return ConversationSummary{}, false, err
	}
	if !ValidScope(scope) {
		return ConversationSummary{}, false, errors.New("invalid conversation")
	}
	rows, err := db.Select[summaryRow](ctx, "select workspace,scope,ciphertext,generated_by,source_message_id,message_count,updated_at from chichi_crm_summaries where workspace=? and scope=?", workspace, scope)
	if err != nil {
		return ConversationSummary{}, false, err
	}
	if len(rows) == 0 {
		return ConversationSummary{Workspace: workspace, Scope: scope}, false, nil
	}
	raw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if err != nil {
		return ConversationSummary{}, false, errors.New("conversation summary corrupted")
	}
	var summary ConversationSummary
	if err := json.Unmarshal([]byte(raw), &summary); err != nil {
		return ConversationSummary{}, false, errors.New("conversation summary corrupted")
	}
	summary.Workspace, summary.Scope, summary.GeneratedBy, summary.UpdatedAt = workspace, scope, rows[0].GeneratedBy, rows[0].UpdatedAt
	latest, err := db.SelectOne[int64](ctx, "select coalesce(max(id),0) from chichi_messages where scope=? and status!='erased'", scope)
	if err != nil {
		return ConversationSummary{}, false, err
	}
	summary.Stale = latest > rows[0].SourceMessageID || latest == 0
	return summary, summary.Stale, nil
}

type CustomerPreference struct {
	ID              string    `json:"id"`
	Workspace       string    `json:"workspace"`
	Scope           string    `json:"scope"`
	Name            string    `json:"name"`
	Value           string    `json:"value"`
	Consent         bool      `json:"consent"`
	SourceMessageID *int64    `json:"source_message_id,omitempty"`
	UpdatedBy       string    `json:"updated_by,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type preferenceRow struct {
	ID              string    `db:"id"`
	Workspace       string    `db:"workspace"`
	Scope           string    `db:"scope"`
	Ciphertext      string    `db:"ciphertext"`
	Consent         bool      `db:"consent"`
	SourceMessageID *int64    `db:"source_message_id"`
	UpdatedAt       time.Time `db:"updated_at"`
}

type preferencePayload struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	UpdatedBy string `json:"updated_by,omitempty"`
}

func decodePreference(ctx context.Context, row preferenceRow) (CustomerPreference, error) {
	raw, err := crypt.DecryptString(ctx, row.Ciphertext)
	if err != nil {
		return CustomerPreference{}, errors.New("customer preference corrupted")
	}
	var payload preferencePayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return CustomerPreference{}, errors.New("customer preference corrupted")
	}
	return CustomerPreference{
		ID: row.ID, Workspace: row.Workspace, Scope: row.Scope, Name: payload.Name, Value: payload.Value,
		Consent: row.Consent, SourceMessageID: row.SourceMessageID, UpdatedBy: payload.UpdatedBy, UpdatedAt: row.UpdatedAt,
	}, nil
}

func ListPreferences(ctx context.Context, workspace, scope string) ([]CustomerPreference, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	if !ValidScope(scope) {
		return nil, errors.New("invalid conversation")
	}
	rows, err := db.Select[preferenceRow](ctx, "select id,workspace,scope,ciphertext,consent,source_message_id,updated_at from chichi_crm_preferences where workspace=? and scope=? order by updated_at desc,id limit 100", workspace, scope)
	if err != nil {
		return nil, err
	}
	out := make([]CustomerPreference, 0, len(rows))
	for _, row := range rows {
		pref, err := decodePreference(ctx, row)
		if err != nil {
			return nil, err
		}
		out = append(out, pref)
	}
	return out, nil
}

// SavePreference stores an operator-editable customer preference only with
// explicit consent and source attribution.
func SavePreference(ctx context.Context, pref CustomerPreference) (CustomerPreference, error) {
	workspace, err := normalizeWorkspace(pref.Workspace)
	if err != nil {
		return pref, err
	}
	pref.Workspace = workspace
	if !ValidScope(pref.Scope) {
		return pref, errors.New("invalid conversation")
	}
	pref.Name = strings.TrimSpace(pref.Name)
	pref.Value = strings.TrimSpace(pref.Value)
	pref.UpdatedBy = strings.TrimSpace(pref.UpdatedBy)
	if pref.Name == "" || len(pref.Name) > 120 || len(pref.Value) > 2000 || len(pref.UpdatedBy) > 64 {
		return pref, errors.New("invalid customer preference")
	}
	if !pref.Consent {
		return pref, errors.New("explicit customer consent is required to store preferences")
	}
	if pref.ID == "" {
		pref.ID, err = integrations.NewID()
		if err != nil {
			return pref, err
		}
	}
	if !preferenceIDPattern.MatchString(pref.ID) {
		return pref, errors.New("invalid preference ID")
	}
	if pref.SourceMessageID != nil {
		count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_messages where id=? and scope=? and status!='erased'", *pref.SourceMessageID, pref.Scope)
		if err != nil || count != 1 {
			return pref, errors.New("source message does not belong to this conversation")
		}
	}
	raw, err := json.Marshal(preferencePayload{Name: pref.Name, Value: pref.Value, UpdatedBy: pref.UpdatedBy})
	if err != nil {
		return pref, err
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return pref, err
	}
	now := time.Now().UTC()
	acquired, err := cache.Lock("chichi:crm:preferences:"+pref.Scope, 20*time.Second).Run(ctx, func(ctx context.Context) error {
		rows, err := db.Select[preferenceRow](ctx, "select id,workspace,scope,ciphertext,consent,source_message_id,updated_at from chichi_crm_preferences where id=?", pref.ID)
		if err != nil {
			return err
		}
		if len(rows) > 0 && (rows[0].Workspace != workspace || rows[0].Scope != pref.Scope) {
			return errors.New("preference belongs to another conversation")
		}
		if len(rows) == 0 {
			count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_crm_preferences where workspace=? and scope=?", workspace, pref.Scope)
			if err != nil || count >= 50 {
				return errors.New("customer preference limit reached")
			}
			_, err = db.Exec(ctx, "insert into chichi_crm_preferences (id,workspace,scope,ciphertext,consent,source_message_id,created_at,updated_at) values (?,?,?,?,?,?,?,?)",
				pref.ID, workspace, pref.Scope, sealed, true, pref.SourceMessageID, now, now)
			pref.UpdatedAt = now
			return err
		}
		result, err := db.Exec(ctx, "update chichi_crm_preferences set ciphertext=?,consent=?,source_message_id=?,updated_at=? where id=? and workspace=? and scope=?",
			sealed, true, pref.SourceMessageID, now, pref.ID, workspace, pref.Scope)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.New("customer preference changed")
		}
		pref.UpdatedAt = now
		return nil
	})
	if err != nil {
		return pref, err
	}
	if !acquired {
		return pref, errors.New("customer preference store busy")
	}
	pref.Consent = true
	return pref, nil
}

func DeletePreference(ctx context.Context, workspace, scope, id string) error {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return err
	}
	if !ValidScope(scope) || !preferenceIDPattern.MatchString(id) {
		return errors.New("invalid customer preference")
	}
	result, err := db.Exec(ctx, "delete from chichi_crm_preferences where workspace=? and scope=? and id=?", workspace, scope, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.New("customer preference not found")
	}
	return nil
}

type TimelineEvent struct {
	ID       string         `json:"id"`
	Kind     string         `json:"kind"`
	At       time.Time      `json:"at"`
	Status   string         `json:"status,omitempty"`
	Summary  string         `json:"summary"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

func timelinePreview(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\n", " "))
	if len([]rune(text)) > 140 {
		text = string([]rune(text)[:140]) + "..."
	}
	return text
}

// CustomerTimeline combines existing message, request, pipeline, tool,
// feedback and preference records without duplicating their storage.
func CustomerTimeline(ctx context.Context, workspace, scope string) ([]TimelineEvent, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	if !ValidScope(scope) {
		return nil, errors.New("invalid conversation")
	}
	events := []TimelineEvent{}
	messages, err := loadConversationMessages(ctx, scope, 50)
	if err != nil {
		return nil, err
	}
	for _, message := range messages {
		summary := timelinePreview(message.Customer)
		if summary == "" {
			summary = "[media or attachment]"
		}
		events = append(events, TimelineEvent{
			ID: "message-" + strconv.FormatInt(message.ID, 10), Kind: "message", At: message.CreatedAt,
			Status: message.Status, Summary: "Customer: " + summary,
			Metadata: map[string]any{"message_id": message.ID, "gateway_id": message.GatewayID, "media_kind": message.MediaKind, "has_reply": message.Assistant != ""},
		})
	}
	type requestRow struct {
		ID        string    `db:"id"`
		Kind      string    `db:"kind"`
		Status    string    `db:"status"`
		CreatedAt time.Time `db:"created_at"`
	}
	requests, err := db.Select[requestRow](ctx, "select id,kind,status,created_at from chichi_requests where scope=? order by id desc limit 50", scope)
	if err != nil {
		return nil, err
	}
	for _, request := range requests {
		events = append(events, TimelineEvent{
			ID: "request-" + request.ID, Kind: "request", At: request.CreatedAt, Status: request.Status,
			Summary: request.Kind + " request", Metadata: map[string]any{"request_id": request.ID, "kind": request.Kind},
		})
	}
	type stageRow struct {
		ID        int64     `db:"id"`
		FromStage string    `db:"from_stage"`
		ToStage   string    `db:"to_stage"`
		CreatedAt time.Time `db:"created_at"`
	}
	stages, err := db.Select[stageRow](ctx, "select id,from_stage,to_stage,created_at from chichi_pipeline_events where scope=? order by id desc limit 50", scope)
	if err != nil {
		return nil, err
	}
	for _, stage := range stages {
		events = append(events, TimelineEvent{
			ID: "stage-" + strconv.FormatInt(stage.ID, 10), Kind: "stage", At: stage.CreatedAt,
			Summary: stage.FromStage + " -> " + stage.ToStage, Metadata: map[string]any{"from": stage.FromStage, "to": stage.ToStage},
		})
	}
	type actionRow struct {
		ID        string    `db:"id"`
		ToolID    string    `db:"tool_id"`
		State     string    `db:"state"`
		CreatedAt time.Time `db:"created_at"`
	}
	actions, err := db.Select[actionRow](ctx, "select id,tool_id,state,created_at from chichi_tool_actions where scope=? order by created_at desc limit 50", scope)
	if err != nil {
		return nil, err
	}
	for _, action := range actions {
		events = append(events, TimelineEvent{
			ID: "tool-" + action.ID, Kind: "tool_action", At: action.CreatedAt, Status: action.State,
			Summary: "Tool " + action.ToolID, Metadata: map[string]any{"tool_id": action.ToolID},
		})
	}
	type feedbackRow struct {
		MessageID   int64      `db:"message_id"`
		Rating      *int       `db:"rating"`
		CreatedAt   time.Time  `db:"created_at"`
		SubmittedAt *time.Time `db:"submitted_at"`
	}
	feedbacks, err := db.Select[feedbackRow](ctx, "select message_id,rating,created_at,submitted_at from chichi_feedback where scope=? order by created_at desc limit 20", scope)
	if err != nil {
		return nil, err
	}
	for _, feedback := range feedbacks {
		at, status := feedback.CreatedAt, "pending"
		if feedback.SubmittedAt != nil {
			at = *feedback.SubmittedAt
		}
		summary := "Feedback requested"
		if feedback.Rating != nil {
			status, summary = "submitted", "Feedback rating "+strconv.Itoa(*feedback.Rating)
		}
		events = append(events, TimelineEvent{
			ID: "feedback-" + strconv.FormatInt(feedback.MessageID, 10), Kind: "feedback", At: at, Status: status,
			Summary: summary, Metadata: map[string]any{"message_id": feedback.MessageID},
		})
	}
	preferences, err := db.Select[preferenceRow](ctx, "select id,workspace,scope,ciphertext,consent,source_message_id,updated_at from chichi_crm_preferences where workspace=? and scope=? order by updated_at desc limit 50", workspace, scope)
	if err != nil {
		return nil, err
	}
	for _, row := range preferences {
		pref, err := decodePreference(ctx, row)
		if err != nil {
			return nil, err
		}
		events = append(events, TimelineEvent{
			ID: "preference-" + pref.ID, Kind: "preference", At: pref.UpdatedAt,
			Summary: "Preference: " + pref.Name, Metadata: map[string]any{"preference_id": pref.ID, "consent": pref.Consent},
		})
	}
	sort.SliceStable(events, func(i, j int) bool {
		if !events[i].At.Equal(events[j].At) {
			return events[i].At.After(events[j].At)
		}
		return events[i].ID < events[j].ID
	})
	if len(events) > 100 {
		events = events[:100]
	}
	return events, nil
}

func EvaluateSegment(ctx context.Context, workspace string, segment Segment, limit int) ([]string, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	segment.Workspace = workspace
	if err := segment.Validate(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	defs, err := ListFieldDefinitions(ctx, workspace)
	if err != nil {
		return nil, err
	}
	defByID := map[string]FieldDefinition{}
	for _, def := range defs {
		defByID[def.ID] = def
	}
	contacts, _, err := Contacts(ctx, 0)
	if err != nil {
		return nil, err
	}
	matches := []string{}
	for _, contact := range contacts {
		if len(matches) >= limit {
			break
		}
		values, err := GetFieldValues(ctx, workspace, contact.Scope)
		if err != nil {
			return nil, err
		}
		fields := map[string]any{}
		for _, value := range values {
			fields[value.FieldID] = value.Value
			if def, ok := defByID[value.FieldID]; ok {
				fields[def.Name] = value.Value
			}
		}
		customer := SegmentCustomer{
			Scope: contact.Scope, Stage: contact.Stage, Labels: contact.Profile.Labels, Fields: fields,
			Consent: func() *bool { value := HasCampaignConsent(ctx, contact.Scope); return &value }(),
		}
		if latest, err := LatestLeadScore(ctx, workspace, contact.Scope); err == nil && latest != nil {
			score := latest.Score
			customer.Score = &score
		}
		if segment.Filter.Matches(customer) {
			matches = append(matches, contact.Scope)
		}
	}
	return matches, nil
}

func RecalculateLeadScore(ctx context.Context, workspace, scope, actor string) (ScoreResult, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return ScoreResult{}, err
	}
	if !ValidScope(scope) {
		return ScoreResult{}, errors.New("invalid conversation")
	}
	contact, err := Get(ctx, scope)
	if err != nil {
		return ScoreResult{}, err
	}
	if contact.Scope == "" {
		return ScoreResult{}, errors.New("contact not found")
	}
	rules, err := ListScoringRules(ctx, workspace)
	if err != nil {
		return ScoreResult{}, err
	}
	defs, err := ListFieldDefinitions(ctx, workspace)
	if err != nil {
		return ScoreResult{}, err
	}
	defByID := map[string]FieldDefinition{}
	fields := map[string]any{}
	values, err := GetFieldValues(ctx, workspace, scope)
	if err != nil {
		return ScoreResult{}, err
	}
	for _, def := range defs {
		defByID[def.ID] = def
	}
	for _, value := range values {
		fields[value.FieldID] = value.Value
		if def, ok := defByID[value.FieldID]; ok {
			fields[def.Name] = value.Value
		}
	}
	messageCount, _ := db.SelectOne[int64](ctx, "select count(*) from chichi_messages where scope=? and status!='erased'", scope)
	features := LeadFeatures{
		Stage: contact.Stage, Labels: contact.Profile.Labels, Fields: fields,
		MessageCount: int(messageCount),
	}
	result := EvaluateLeadScore(rules, features)
	record := LeadScoreRecord{Workspace: workspace, Scope: scope, Score: result.Score, Source: "rules", Contributions: result.Contributions, Actor: actor, CreatedAt: result.EvaluatedAt}
	if err := SaveLeadScore(ctx, record); err != nil {
		return ScoreResult{}, err
	}
	return result, nil
}

type storedPipelineRow struct {
	ID         string `db:"id"`
	Ciphertext string `db:"ciphertext"`
	Revision   string `db:"revision"`
}

func ListPipelines(ctx context.Context, workspace string) ([]PipelineDefinition, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[storedPipelineRow](ctx, "select id,ciphertext,revision from chichi_crm_pipelines where workspace=? order by id limit 100", workspace)
	if err != nil {
		return nil, err
	}
	out := make([]PipelineDefinition, 0, len(rows))
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, errors.New("pipeline configuration corrupted")
		}
		var pipeline PipelineDefinition
		if err := json.Unmarshal([]byte(raw), &pipeline); err != nil {
			return nil, errors.New("pipeline configuration corrupted")
		}
		pipeline.ID, pipeline.Workspace, pipeline.Revision = row.ID, workspace, row.Revision
		out = append(out, pipeline)
	}
	return out, nil
}

func TransitionContactStage(ctx context.Context, workspace, scope, pipelineID, targetStage, actor string) error {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return err
	}
	if !ValidScope(scope) {
		return errors.New("invalid conversation")
	}
	if !ValidStage(targetStage) || len(targetStage) > 24 {
		return errors.New("invalid target stage")
	}
	pipeline, err := GetPipeline(ctx, workspace, pipelineID)
	if err != nil {
		return err
	}
	contact, err := Get(ctx, scope)
	if err != nil {
		return err
	}
	if contact.Scope == "" {
		return errors.New("contact not found")
	}
	defs, err := ListFieldDefinitions(ctx, workspace)
	if err != nil {
		return err
	}
	defByID := map[string]FieldDefinition{}
	for _, def := range defs {
		defByID[def.ID] = def
	}
	values, err := GetFieldValues(ctx, workspace, scope)
	if err != nil {
		return err
	}
	merged := map[string]any{"stage": contact.Stage, "labels": contact.Profile.Labels, "name": contact.Profile.Name}
	for _, value := range values {
		merged[value.FieldID] = value.Value
		if def, ok := defByID[value.FieldID]; ok {
			merged[def.Name] = value.Value
		}
	}
	if err := pipeline.CanTransition(contact.Stage, targetStage, merged); err != nil {
		return err
	}
	return Update(ctx, contact, contact.Profile, targetStage, Assigned(contact))
}

