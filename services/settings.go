package services

import (
	"app/services/agent"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"time"
)

type Setting struct {
	Ciphertext string
	Revision   string
}

func AIConfig(ctx context.Context) (agent.Config, string, error) {
	s := From(ctx)
	rows, err := db.Select[Setting](ctx, "select ciphertext,revision from chichi_settings where name=?", "ai")
	if err != nil {
		return agent.Config{}, "", err
	}
	if len(rows) == 0 {
		return s.AI, "env", nil
	}
	raw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if err != nil {
		return agent.Config{}, "", err
	}
	var c agent.Config
	if err = json.Unmarshal([]byte(raw), &c); err != nil {
		return agent.Config{}, "", err
	}
	return c, rows[0].Revision, nil
}
func SaveAI(ctx context.Context, c agent.Config, revision string) error {
	acquired, err := cache.Lock("chichi:settings:ai", 15*time.Second).Run(ctx, func(ctx context.Context) error {
		previous, rev, err := AIConfig(ctx)
		if err != nil {
			return err
		}
		if rev != revision {
			return errors.New("settings revision changed")
		}
		if c.Key == "" && previous.Provider == c.Provider {
			c.Key = previous.Key
		}
		if err = c.Validate(); err != nil {
			return err
		}
		raw, err := json.Marshal(c)
		if err != nil {
			return err
		}
		cipher, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		b := make([]byte, 16)
		if _, err = rand.Read(b); err != nil {
			return err
		}
		now := time.Now().UTC()
		if rev == "env" {
			_, err = db.Exec(ctx, "insert into chichi_settings (name,ciphertext,revision,created_at,updated_at) values (?,?,?,?,?)", "ai", cipher, hex.EncodeToString(b), now, now)
			return err
		}
		res, err := db.Exec(ctx, "update chichi_settings set ciphertext=?,revision=?,updated_at=? where name=? and revision=?", cipher, hex.EncodeToString(b), now, "ai", rev)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("settings revision changed")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("settings busy")
	}
	return nil
}
