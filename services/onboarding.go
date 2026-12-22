package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"app/services/agent"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

type OnboardingState struct {
	Step           int   `json:"step"`
	Completed      bool  `json:"completed"`
	Skipped        bool  `json:"skipped"`
	SkippedSteps   []int `json:"skipped_steps,omitempty"`
	CompletedSteps []int `json:"completed_steps,omitempty"`
}

func stepIn(list []int, step int) bool {
	for _, value := range list {
		if value == step {
			return true
		}
	}
	return false
}

func addStep(list []int, step int) []int {
	if step < 1 || step > 7 || stepIn(list, step) {
		return list
	}
	return append(list, step)
}

func removeStep(list []int, step int) []int {
	out := make([]int, 0, len(list))
	for _, value := range list {
		if value != step {
			out = append(out, value)
		}
	}
	return out
}

type SetupChecklist struct {
	BusinessProfile bool `json:"business_profile"`
	AIService       bool `json:"ai_service"`
	Channel         bool `json:"channel"`
	Assistant       bool `json:"assistant"`
	Knowledge       bool `json:"knowledge"`
	Onboarding      bool `json:"onboarding"`
}

type OnboardingStatus struct {
	State      OnboardingState `json:"state"`
	Revision   string          `json:"revision"`
	Needed     bool            `json:"needed"`
	Checklist  SetupChecklist  `json:"checklist"`
	Channels   int             `json:"channels"`
	Live       bool            `json:"live"`
	Configured bool            `json:"configured"`
}

func LoadOnboardingState(ctx context.Context) (OnboardingState, string, error) {
	rows, err := db.Select[Setting](ctx, "select ciphertext,revision from chichi_settings where name=?", "onboarding")
	if err != nil {
		return OnboardingState{}, "", err
	}
	if len(rows) == 0 {
		return OnboardingState{Step: 1}, "env", nil
	}
	raw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if err != nil {
		return OnboardingState{}, "", err
	}
	var state OnboardingState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return OnboardingState{}, "", err
	}
	if state.Step < 1 || state.Step > 7 {
		state.Step = 1
	}
	return state, rows[0].Revision, nil
}

func SaveOnboardingState(ctx context.Context, state OnboardingState, revision string) error {
	if state.Step < 1 || state.Step > 7 || len(revision) > 64 {
		return errors.New("invalid onboarding state")
	}
	acquired, err := cache.Lock("chichi:settings:onboarding", 15*time.Second).Run(ctx, func(ctx context.Context) error {
		_, current, err := LoadOnboardingState(ctx)
		if err != nil {
			return err
		}
		if current != revision {
			return errors.New("onboarding revision changed")
		}
		raw, err := json.Marshal(state)
		if err != nil {
			return err
		}
		cipher, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		now := time.Now().UTC()
		next := hex.EncodeToString(b)
		if current == "env" {
			_, err = db.Exec(ctx, "insert into chichi_settings (name,ciphertext,revision,created_at,updated_at) values (?,?,?,?,?)", "onboarding", cipher, next, now, now)
			return err
		}
		res, err := db.Exec(ctx, "update chichi_settings set ciphertext=?,revision=?,updated_at=? where name=? and revision=?", cipher, next, now, "onboarding", current)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("onboarding revision changed")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("onboarding busy")
	}
	return nil
}

func LoadSetupChecklist(ctx context.Context) (SetupChecklist, int, error) {
	ai, _, err := AIConfig(ctx)
	if err != nil {
		return SetupChecklist{}, 0, err
	}
	_, profileRev, err := LoadBusinessProfile(ctx)
	if err != nil {
		return SetupChecklist{}, 0, err
	}
	channels := 0
	for _, c := range From(ctx).Gateways {
		if c.Enabled {
			channels++
		}
	}
	knowledge, err := db.SelectOne[int64](ctx, "select count(*) from chichi_knowledge")
	if err != nil {
		return SetupChecklist{}, 0, err
	}
	docs, err := agent.ListDocuments(ctx)
	if err != nil {
		return SetupChecklist{}, 0, err
	}
	studio, studioRev, err := agent.LoadStudio(ctx)
	if err != nil {
		return SetupChecklist{}, 0, err
	}
	state, _, err := LoadOnboardingState(ctx)
	if err != nil {
		return SetupChecklist{}, 0, err
	}
	return SetupChecklist{
		BusinessProfile: profileRev != "env" || (strings.TrimSpace(ai.Business) != "" && strings.TrimSpace(ai.Business) != "My Business"),
		AIService:       strings.TrimSpace(ai.Model) != "" && strings.TrimSpace(ai.Key) != "",
		Channel:         channels > 0,
		Assistant:       studioRev != "env" || strings.TrimSpace(studio.Default) != "",
		Knowledge:       knowledge > 0 || len(docs) > 0,
		Onboarding:      state.Completed,
	}, channels, nil
}

func IsNewInstallation(ctx context.Context) (bool, error) {
	_, onboardingRev, err := LoadOnboardingState(ctx)
	if err != nil {
		return false, err
	}
	if onboardingRev != "env" {
		return false, nil
	}
	ai, _, err := AIConfig(ctx)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(ai.Model) != "" && strings.TrimSpace(ai.Key) != "" {
		return false, nil
	}
	if strings.TrimSpace(ai.Business) != "" && strings.TrimSpace(ai.Business) != "My Business" {
		return false, nil
	}
	if _, profileRev, err := LoadBusinessProfile(ctx); err == nil && profileRev != "env" {
		return false, nil
	}
	if len(From(ctx).Gateways) > 0 {
		return false, nil
	}
	if _, gatewayRev, err := GatewaySnapshot(ctx); err == nil && gatewayRev != "env" {
		return false, nil
	}
	if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_offerings"); err == nil && count > 0 {
		return false, nil
	}
	if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_knowledge"); err == nil && count > 0 {
		return false, nil
	}
	if _, studioRev, err := agent.LoadStudio(ctx); err == nil && studioRev != "env" {
		return false, nil
	}
	return true, nil
}

func LoadOnboardingStatus(ctx context.Context) (OnboardingStatus, error) {
	state, rev, err := LoadOnboardingState(ctx)
	if err != nil {
		return OnboardingStatus{}, err
	}
	needed, err := IsNewInstallation(ctx)
	if err != nil {
		return OnboardingStatus{}, err
	}
	checklist, channels, err := LoadSetupChecklist(ctx)
	if err != nil {
		return OnboardingStatus{}, err
	}
	return OnboardingStatus{
		State: state, Revision: rev, Needed: needed, Checklist: checklist, Channels: channels,
		Live: From(ctx).LiveEnabled, Configured: checklist.AIService,
	}, nil
}
