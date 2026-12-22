package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"app/services/runtimeoptions"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

type ChannelVerification struct {
	GatewayID string    `json:"gateway_id"`
	OK        bool      `json:"ok"`
	CheckedAt time.Time `json:"checked_at"`
	Message   string    `json:"message"`
	Revision  string    `json:"revision"`
}

type ChannelTestResult struct {
	OK        bool      `json:"ok"`
	Supported bool      `json:"supported"`
	Status    string    `json:"status"`
	Message   string    `json:"message"`
	NextStep  string    `json:"next_step,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
}

func LoadChannelVerifications(ctx context.Context) (map[string]ChannelVerification, error) {
	out := map[string]ChannelVerification{}
	rows, err := db.Select[Setting](ctx, "select ciphertext,revision from chichi_settings where name=?", "channel_verifications")
	if err != nil {
		return out, err
	}
	if len(rows) == 0 {
		return out, nil
	}
	raw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return map[string]ChannelVerification{}, err
	}
	return out, nil
}

func saveChannelVerification(ctx context.Context, verification ChannelVerification) error {
	acquired, err := cache.Lock("chichi:settings:channel_verifications", 15*time.Second).Run(ctx, func(ctx context.Context) error {
		current, err := LoadChannelVerifications(ctx)
		if err != nil {
			return err
		}
		current[verification.GatewayID] = verification
		raw, err := json.Marshal(current)
		if err != nil {
			return err
		}
		sealed, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		_, err = db.Table("chichi_settings").Upsert(ctx, []db.Values{{
			"name": "channel_verifications", "ciphertext": sealed, "revision": verification.Revision, "created_at": now, "updated_at": now,
		}}, []string{"name"}, []string{"ciphertext", "revision", "updated_at"})
		return err
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("channel verification busy")
	}
	return nil
}

// TestChannelConnection performs a real, non-destructive connectivity check
// for a saved gateway and records the verification result against the current
// gateway configuration revision.
func TestChannelConnection(ctx context.Context, id string) (ChannelTestResult, error) {
	svc := From(ctx)
	c, ok := svc.Gateways[id]
	if !ok {
		return ChannelTestResult{Status: "not_found", Message: "This channel connection was not found. Save the connection first.", NextStep: "Open the connection form and save your channel details."}, nil
	}
	if !c.Enabled {
		return ChannelTestResult{Status: "paused", Message: "This channel is paused. Turn it on before testing the connection.", NextStep: "Enable the channel in the connection form and save it, then test again."}, nil
	}
	_, revision, err := GatewaySnapshot(ctx)
	if err != nil {
		return ChannelTestResult{}, err
	}
	probe := c.Probe(ctx)
	now := time.Now().UTC()
	result := ChannelTestResult{Supported: probe.Supported, OK: probe.OK, CheckedAt: now, Message: probe.Message}
	switch {
	case !probe.Supported:
		result.Status = "verification_required"
		result.NextStep = "Follow the setup guidance for this channel and verify with a sandbox message."
		return result, nil
	case probe.OK:
		result.Status = "connected"
		result.NextStep = "Your channel is ready. Keep live messaging disabled until you are ready to serve customers."
	case probe.Kind == "auth":
		result.Status = "connection_failed"
		result.NextStep = "Check the credentials in the connection form, save them, then test again."
	case probe.Kind == "timeout":
		result.Status = "verification_required"
		result.NextStep = "Check that the external gateway service is running and reachable, then test again."
	default:
		result.Status = "needs_attention"
		result.NextStep = "Review the connection details and setup instructions, save again, then retest."
	}
	message := probe.Message
	if len([]rune(message)) > 500 {
		message = string([]rune(message)[:500])
	}
	_ = saveChannelVerification(ctx, ChannelVerification{GatewayID: id, OK: probe.OK, CheckedAt: now, Message: message, Revision: revision})
	return result, nil
}

func WebChatConfigured(ctx context.Context) bool {
	return strings.TrimSpace(runtimeoptions.Get("CHICHI_WEB_CHAT_ORIGINS")) != ""
}
