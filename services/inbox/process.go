package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"app/services"
	"app/services/acceptancebudget"
	"app/services/agent"
	"app/services/agent/providers"
	"app/services/automation"
	"app/services/crm"
	"app/services/datasource"
	"app/services/gateways"
	"app/services/integrations"
	"app/services/requests"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/queue"
)

type Process struct{ EventKey string }

func (Process) JobOptions() queue.Options {
	return queue.Options{Queue: "chatbot", Tries: 4, Backoff: []time.Duration{10 * time.Second, 30 * time.Second, 60 * time.Second}, Timeout: 150 * time.Second}
}
func (j Process) Handle(ctx context.Context) error {
	s := services.From(ctx)
	if !s.LiveEnabled {
		slog.InfoContext(ctx, "auto_reply_processing_skipped", "reason", "live_messaging_disabled")
		return nil
	}
	if s.GatewayConfigInvalid {
		slog.InfoContext(ctx, "auto_reply_processing_skipped", "reason", "gateway_configuration_invalid")
		return nil
	}
	r, err := Load(ctx, j.EventKey)
	if err != nil {
		return err
	}
	switch r.Status {
	case StatusStored:
		return nil
	case "pending", "ready":
		if !s.AutomaticRepliesEnabled() {
			slog.InfoContext(ctx, "auto_reply_processing_skipped", "reason", "automatic_replies_disabled")
			return nil
		}
	case "manual_ready":
	default:
		return nil
	}
	acquired, err := cache.Lock("chichi:conversation:"+r.Scope, 200*time.Second).Run(ctx, func(ctx context.Context) error {
		ctx = s.OutboundAuthorizedContext(ctx)
		r, err := Load(ctx, j.EventKey)
		if err != nil {
			return err
		}
		if r.RemoteChange != nil {
			return nil
		}
		if r.Status != "pending" && r.Status != "ready" && r.Status != "manual_ready" {
			return nil
		}
		if (r.Status == "pending" || r.Status == "ready") && !s.AutomaticRepliesEnabled() {
			return nil
		}
		m, err := r.Message(ctx)
		if err != nil {
			return err
		}
		c, ok := s.Gateways[r.GatewayID]
		if !ok || !c.InboundSenderPolicyConfigured() || c.RouteHash() != r.RouteHash || !c.AllowsMessage(m) {
			_, err = Set(ctx, r.EventKey, r.Status, "gateway_unavailable", nil, nil)
			return err
		}
		trace := newInboxTrace()
		ctx = withInboxTrace(ctx, trace)
		incomingSpan := recordInboxSpan(ctx, "default", r.GatewayID, c.Type, "gateway", "incoming_message", "completed", time.Now().UTC(), nil, map[string]any{"media_kind": m.MediaKind, "status": r.Status})
		trace.ParentSpanID = incomingSpan
		ctx = withInboxTrace(ctx, trace)
		// Older unresolved rows must finish before a new turn is processed.
		earlier, err := db.SelectOne[int64](ctx, "select count(*) from chichi_messages where scope=? and id<? and status in ('pending','ready','sending','delivery_unknown','human_pending','manual_ready')", r.Scope, r.ID)
		if err != nil {
			return err
		}
		if earlier > 0 {
			return errors.New("earlier conversation turn unresolved")
		}
		if err = crm.Ensure(ctx, r.Scope, r.GatewayID); err != nil {
			return err
		}
		if r.Status == "pending" && m.MediaKind == "" && strings.EqualFold(strings.TrimSpace(m.Text), "STOP") {
			if err = crm.WriteCampaignConsent(ctx, r.Scope, "Customer sent STOP", false); err != nil {
				return err
			}
		}
		if r.Status == "pending" {
			if _, err = automation.Execute(ctx, automation.Event{Key: r.EventKey, Scope: r.Scope, Gateway: r.GatewayID, Media: m.MediaKind, Trigger: "incoming"}); err != nil {
				return err
			}
		}
		paused, err := db.SelectOne[int64](ctx, "select count(*) from chichi_controls where scope=? and paused=?", r.Scope, true)
		if err != nil {
			return err
		}
		if paused > 0 && r.Status != "manual_ready" {
			_, err = Set(ctx, r.EventKey, r.Status, "human_pending", nil, nil)
			return err
		}
		if m.MediaKind == "video" && r.Status != "manual_ready" {
			_, err = Set(ctx, r.EventKey, r.Status, "human_pending", nil, nil)
			return err
		}
		if r.Status == "manual_ready" && paused == 0 {
			return errors.New("manual reply requires paused conversation")
		}
		// Activity is opt-in and best effort; do not mark held or rejected turns read.
		if r.Status == "manual_ready" {
			return deliverPrepared(ctx, c, m, r)
		}
		return withActivity(ctx, c, m, func(ctx context.Context) error {
			if r.Status == "pending" {
				if r.GenerationAttempts >= 3 {
					_, err = Set(ctx, r.EventKey, "pending", "failed", nil, nil)
					return err
				}
				_, err = db.Exec(ctx, "update chichi_messages set generation_attempts=generation_attempts+1,private_source=null,private_revision=null,updated_at=? where event_key=? and status=?", time.Now().UTC(), r.EventKey, "pending")
				if err != nil {
					return err
				}
				r.PrivateSource = nil
				r.PrivateRevision = nil
				hist, err := History(ctx, r)
				if err != nil {
					return err
				}
				ai, _, err := services.AIConfig(ctx)
				if err != nil {
					return err
				}
				question := m.Text
				var attachments []gateways.Attachment
				answer := ""
				trace := []agent.TraceStep{}
				studioRevision := ""
				agentID := ""
				if m.MediaKind != "" {
					a, e := c.Download(ctx, m)
					if e != nil {
						answer = "Maaf, lampiran tidak dapat dibaca. Silakan kirim keterangan teks."
					} else if a.Kind == "audio" {
						transcript := ""
						var e error
						if r.Transcript != nil {
							transcript, e = crypt.DecryptString(ctx, *r.Transcript)
						} else {
							transcript, e = agent.Transcribe(ctx, s.TranscriptionKey, s.TranscriptionModel, a)
							if e == nil {
								sealed, se := crypt.EncryptString(ctx, transcript)
								if se != nil {
									return se
								}
								if _, se = db.Exec(ctx, "update chichi_messages set transcript=? where event_key=?", sealed, r.EventKey); se != nil {
									return se
								}
							}
						}
						if e != nil {
							answer = "Maaf, audio tidak dapat dibaca. Silakan kirim pesan teks."
						} else {
							question += "\n[Voice transcript: " + transcript + "]"
						}
					} else {
						attachments = append(attachments, a)
					}
				}
				if answer == "" {
					requestScope := requests.Scope{MessageID: r.ID, Scope: r.Scope, Gateway: r.GatewayID, Message: m}
					action, code, isCommand := requests.Command(m.Text)
					if m.MediaKind == "" && isCommand {
						answer, err = s.Requests.Apply(ctx, requestScope, action, code)
						if err != nil {
							return err
						}
					} else {
						older, e := OlderContext(ctx, r)
						if e != nil {
							return e
						}
						studio, rev, e := agent.LoadStudio(ctx)
						if e != nil {
							return e
						}
						runtime := studio.Select(r.GatewayID)
						contact, e := crm.Get(ctx, r.Scope)
						if e != nil {
							return e
						}
						if s.MemoryEnabled {
							shared, e := crm.SharedContext(ctx, contact)
							if e != nil {
								return e
							}
							if shared != "" {
								older += "\n" + shared
							}
						}
						if contact.Profile.Agent != "" {
							if p, ok := studio.Find(contact.Profile.Agent); ok {
								runtime = &agent.StudioRuntime{Config: studio, Current: p}
							}
						}
						if runtime != nil {
							studioRevision = rev
							if studio.Sticky && contact.Profile.Agent == "" {
								prior, e := db.Select[Row](ctx, "select * from chichi_messages where scope=? and id<? and status=? and studio_revision=? and agent_id is not null and agent_trace is not null and remote_change is null and outgoing_change is null and created_at>=? order by id desc limit 1", r.Scope, r.ID, "sent", rev, r.CreatedAt.Add(-30*time.Minute))
								if e != nil {
									return e
								}
								if len(prior) == 1 {
									if p, ok := studio.Find(*prior[0].AgentID); ok {
										runtime.Current = p
									}
								}
							}
						}
						businessLanguage := ""
						if businessProfile, _, profileErr := services.LoadBusinessProfile(ctx); profileErr == nil {
							businessLanguage = businessProfile.Language
						}
						options := agent.RunOptions{Attachments: attachments, OlderContext: older, Vector: s.Vector, Studio: runtime, IntentReview: s.IntentReview, ResponseReview: s.ResponseReview, ResponseRepair: s.ResponseRepair, DefaultLanguage: businessLanguage, ExternalScope: integrations.Scope{EventKey: r.EventKey, Scope: r.Scope}, Embedding: agent.DocumentEmbedding{Key: s.Vector.VoyageKey, Model: s.Vector.Model}, Trace: func(t agent.TraceStep) {
							if runtime != nil {
								trace = append(trace, t)
								agentID = t.Agent
							}
						}}
						options.SessionID = r.Scope
						options.Workspace = "default"
						options.AgentRevision = studioRevision
						if trace, ok := currentInboxTrace(ctx); ok {
							options.RunID, options.TraceID, options.ParentSpanID = trace.RunID, trace.TraceID, trace.ParentSpanID
						}
						if s.Requests.Enabled && m.MediaKind == "" {
							options.Prepare = func(ctx context.Context, args agent.RequestArgs) (string, error) {
								return s.Requests.Prepare(ctx, requestScope, args)
							}
						}
						if m.MediaKind == "" {
							eligible, e := datasource.Eligible(ctx, r.GatewayID, c, m)
							if e != nil {
								return e
							}
							if eligible {
								options.PrivateLookup = func(ctx context.Context, reference string) (string, error) {
									result, e := datasource.Lookup(ctx, r.GatewayID, c, m, reference)
									if e != nil {
										return "", e
									}
									if result.Source != "" {
										source, rev := result.Source, result.Revision
										if _, e = db.Exec(ctx, "update chichi_messages set private_source=?,private_revision=? where event_key=? and status='pending'", source, rev, r.EventKey); e != nil {
											return "", e
										}
										r.PrivateSource = &source
										r.PrivateRevision = &rev
									}
									return result.Text, nil
								}
							}
						}
						options.Quoted, err = Quoted(ctx, r, m.QuoteID)
						if err != nil {
							return err
						}
						if acceptancebudget.Exhausted(ctx) {
							recordInboxSpan(ctx, "default", r.GatewayID, c.Type, "gateway", "inbound_processing", "failed", time.Now().UTC(), acceptancebudget.ErrExhausted, map[string]any{"reason": "budget_exhausted", "generation_attempt": r.GenerationAttempts + 1})
							return markBudgetExhausted(ctx, r, trace, studioRevision, agentID)
						}
						agentCtx, cancel := context.WithTimeout(ctx, 65*time.Second)
						if m.MediaKind == "" {
							cancel()
							agentCtx, cancel = context.WithTimeout(ctx, 100*time.Second)
						}
						defer cancel()
						agentCtx = acceptancebudget.WithRequestMeta(agentCtx, acceptancebudget.RequestMeta{Retry: r.GenerationAttempts > 0})
						stopTyping := beginTyping(agentCtx, c, m)
						outcome, runErr := agent.RunDetailed(agentCtx, ai, question, hist, m.QuoteID, options)
						answer, err = outcome.Output, runErr
						stopTyping()
						if errors.Is(err, agent.ErrHumanHandoff) {
							recordInboxSpan(ctx, "default", r.GatewayID, c.Type, "human_approval", "human_handoff", "waiting_approval", time.Now().UTC(), nil, map[string]any{"agent_id": agentID})
							return db.Transaction(ctx, func(ctx context.Context) error {
								changed, e := Set(ctx, r.EventKey, "pending", "human_pending", nil, nil)
								if e != nil || !changed {
									return e
								}
								now := time.Now().UTC()
								if _, e = db.Table("chichi_controls").Upsert(ctx, []db.Values{{"scope": r.Scope, "paused": true, "created_at": now, "updated_at": now}}, []string{"scope"}, []string{"paused", "updated_at"}); e != nil {
									return e
								}
								return saveAgentTrace(ctx, r.EventKey, studioRevision, agentID, trace)
							})
						}
						if providers.IsBudgetExhausted(err) {
							recordInboxSpan(ctx, "default", r.GatewayID, c.Type, "gateway", "inbound_processing", "failed", time.Now().UTC(), err, map[string]any{"reason": "budget_exhausted", "generation_attempt": r.GenerationAttempts + 1})
							return markBudgetExhausted(ctx, r, trace, studioRevision, agentID)
						}
						if err != nil {
							recordInboxSpan(ctx, "default", r.GatewayID, c.Type, "gateway", "inbound_processing", "failed", time.Now().UTC(), err, map[string]any{"generation_attempt": r.GenerationAttempts + 1})
							return err
						}
					}
				}
				sealed, err := crypt.EncryptString(ctx, answer)
				if err != nil {
					return err
				}
				changed := false
				err = db.Transaction(ctx, func(ctx context.Context) error {
					var e error
					changed, e = Set(ctx, r.EventKey, "pending", "ready", &sealed, nil)
					if e != nil || !changed {
						return e
					}
					return saveAgentTrace(ctx, r.EventKey, studioRevision, agentID, trace)
				})
				if err != nil || !changed {
					return err
				}
				r.Answer = &sealed
				r.Status = "ready"
			}
			return deliverPrepared(ctx, c, m, r)
		})
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("conversation busy")
	}
	return nil
}
func markBudgetExhausted(ctx context.Context, r Row, trace []agent.TraceStep, studioRevision, agentID string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		changed, err := Set(ctx, r.EventKey, r.Status, "budget_exhausted", nil, nil)
		if err != nil {
			return err
		}
		if !changed {
			return errors.New("message state changed before budget exhaustion was recorded")
		}
		return saveAgentTrace(ctx, r.EventKey, studioRevision, agentID, trace)
	})
}
func saveAgentTrace(ctx context.Context, key, revision, id string, trace []agent.TraceStep) error {
	if len(trace) == 0 || revision == "" || id == "" {
		return nil
	}
	raw, e := json.Marshal(trace)
	if e != nil {
		return e
	}
	sealed, e := crypt.EncryptString(ctx, string(raw))
	if e != nil {
		return e
	}
	_, e = db.Exec(ctx, "update chichi_messages set agent_trace=?,studio_revision=?,agent_id=? where event_key=?", sealed, revision, id, key)
	return e
}
func deliverPrepared(ctx context.Context, c gateways.Connection, m gateways.Message, r Row) error {
	if r.Answer == nil {
		return errors.New("missing prepared reply")
	}
	if r.PrivateSource != nil && (r.PrivateRevision == nil || !datasource.PrivateStillAllowed(ctx, *r.PrivateSource, *r.PrivateRevision, r.GatewayID, c, m)) {
		_, e := Set(ctx, r.EventKey, r.Status, "human_pending", nil, nil)
		return e
	}
	answer, err := crypt.DecryptString(ctx, *r.Answer)
	if err != nil {
		return err
	}
	changed, err := Set(ctx, r.EventKey, r.Status, "sending", r.Answer, nil)
	if err != nil || !changed {
		return err
	}
	deliveryStarted := time.Now().UTC()
	result := c.SendText(ctx, m, answer)
	deliveryStatus := "completed"
	if result.State != "sent" {
		deliveryStatus = "failed"
	}
	recordInboxSpan(ctx, "default", r.GatewayID, c.Type, "gateway", "outbound_message", deliveryStatus, deliveryStarted, nil, map[string]any{"delivery_state": result.State, "remote_confirmed": result.State == "sent"})
	var remote *string
	if result.RemoteID != "" {
		remote = &result.RemoteID
	}
	// If persistence fails after send, recovery marks sending as unknown, never retries it.
	changed, err = Set(ctx, r.EventKey, "sending", result.State, r.Answer, remote)
	if err != nil || !changed {
		return err
	}
	return settleDeliveryRetry(ctx, r.EventKey, result.State, r.DeliveryRetryCount)
}
func History(ctx context.Context, r Row) ([]agent.Turn, error) {
	boundary, err := transactionBoundary(ctx, r)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[Row](ctx, "select * from chichi_messages where scope=? and id<? and id>=? and status='sent' and private_source is null and remote_change is null and outgoing_change is null and created_at>=? order by id desc limit 10", r.Scope, r.ID, boundary, r.CreatedAt.Add(-30*time.Minute))
	if err != nil {
		return nil, err
	}
	result := make([]agent.Turn, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		x := rows[i]
		if x.Answer == nil {
			continue
		}
		m, e := x.Message(ctx)
		if e != nil {
			return nil, e
		}
		a, e := crypt.DecryptString(ctx, *x.Answer)
		if e != nil {
			return nil, e
		}
		if x.Transcript != nil {
			tr, e := crypt.DecryptString(ctx, *x.Transcript)
			if e != nil {
				return nil, e
			}
			m.Text += "\n[Voice transcript: " + tr + "]"
		}
		result = append(result, agent.Turn{Customer: m.Text, Assistant: a})
	}
	return result, nil
}

func Quoted(ctx context.Context, row Row, id string) (*agent.Turn, error) {
	if id == "" {
		return nil, nil
	}
	// Resolve exact delivered outgoing references even outside the recent history window.
	exact, e := db.Select[Row](ctx, "select * from chichi_messages where scope=? and id<? and outgoing_id=? and status='sent' and private_source is null and remote_change is null and outgoing_change is null order by id desc limit 2", row.Scope, row.ID, id)
	if e != nil {
		return nil, e
	}
	if len(exact) > 1 {
		return nil, nil
	}
	if len(exact) == 1 {
		c := exact[0]
		if c.Answer == nil {
			return nil, nil
		}
		m, e := c.Message(ctx)
		if e != nil {
			return nil, e
		}
		a, e := crypt.DecryptString(ctx, *c.Answer)
		if e != nil {
			return nil, e
		}
		return &agent.Turn{Customer: m.Text, Assistant: a}, nil
	}
	candidates, err := db.Select[Row](ctx, "select * from chichi_messages where scope=? and id<? and status='sent' and private_source is null and remote_change is null and outgoing_change is null order by id desc limit 50", row.Scope, row.ID)
	if err != nil {
		return nil, err
	}
	for _, c := range candidates {
		m, err := c.Message(ctx)
		if err != nil {
			return nil, err
		}
		if (m.ID == id || c.OutgoingID != nil && *c.OutgoingID == id) && c.Answer != nil {
			a, e := crypt.DecryptString(ctx, *c.Answer)
			if e != nil {
				return nil, e
			}
			return &agent.Turn{Customer: m.Text, Assistant: a}, nil
		}
	}
	return nil, nil
}
