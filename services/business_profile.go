package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

// BusinessProfile is business-facing profile information shown in Simple Mode
// and onboarding. It is stored in chichi_settings alongside other encrypted
// workspace settings.
type BusinessProfile struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Language    string `json:"language"`
	Timezone    string `json:"timezone"`
}

func normalizeBusinessProfile(p BusinessProfile) (BusinessProfile, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Category = strings.TrimSpace(p.Category)
	p.Description = strings.TrimSpace(p.Description)
	p.Language = strings.TrimSpace(p.Language)
	p.Timezone = strings.TrimSpace(p.Timezone)
	if p.Name == "" || len(p.Name) > 255 || len(p.Category) > 120 || len(p.Description) > 2000 || len(p.Language) > 16 || len(p.Timezone) > 64 {
		return p, errors.New("invalid business profile")
	}
	if p.Language == "" {
		p.Language = "en"
	}
	if p.Timezone == "" {
		p.Timezone = "UTC"
	}
	return p, nil
}

func LoadBusinessProfile(ctx context.Context) (BusinessProfile, string, error) {
	rows, err := db.Select[Setting](ctx, "select ciphertext,revision from chichi_settings where name=?", "business_profile")
	if err != nil {
		return BusinessProfile{}, "", err
	}
	if len(rows) == 0 {
		ai, _, err := AIConfig(ctx)
		if err != nil {
			return BusinessProfile{}, "", err
		}
		return BusinessProfile{Name: ai.Business, Language: "en", Timezone: "UTC"}, "env", nil
	}
	raw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if err != nil {
		return BusinessProfile{}, "", err
	}
	var profile BusinessProfile
	if err := json.Unmarshal([]byte(raw), &profile); err != nil {
		return BusinessProfile{}, "", err
	}
	profile, err = normalizeBusinessProfile(profile)
	if err != nil {
		return BusinessProfile{}, "", err
	}
	return profile, rows[0].Revision, nil
}

func SaveBusinessProfile(ctx context.Context, profile BusinessProfile, revision string) error {
	profile, err := normalizeBusinessProfile(profile)
	if err != nil {
		return err
	}
	if len(revision) > 64 {
		return errors.New("invalid revision")
	}
	acquired, err := cache.Lock("chichi:settings:business_profile", 15*time.Second).Run(ctx, func(ctx context.Context) error {
		_, current, err := LoadBusinessProfile(ctx)
		if err != nil {
			return err
		}
		if current != revision {
			return errors.New("business profile revision changed")
		}
		raw, err := json.Marshal(profile)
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
			_, err = db.Exec(ctx, "insert into chichi_settings (name,ciphertext,revision,created_at,updated_at) values (?,?,?,?,?)", "business_profile", cipher, next, now, now)
			return err
		}
		res, err := db.Exec(ctx, "update chichi_settings set ciphertext=?,revision=?,updated_at=? where name=? and revision=?", cipher, next, now, "business_profile", current)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("business profile revision changed")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("business profile busy")
	}
	// Keep the legacy AI business name in sync when an AI configuration exists.
	if ai, aiRev, err := AIConfig(ctx); err == nil && aiRev != "" && strings.TrimSpace(ai.Model) != "" && strings.TrimSpace(ai.Key) != "" && ai.Business != profile.Name {
		ai.Business = profile.Name
		_ = SaveAI(ctx, ai, aiRev)
	}
	return nil
}
