package services

import (
	"app/services/gateways"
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

func GatewaySnapshot(ctx context.Context) (map[string]gateways.Connection, string, error) {
	base := baseServices(ctx)
	rows, e := db.Select[Setting](ctx, "select ciphertext,revision from chichi_settings where name=?", "gateways")
	if e != nil {
		return nil, "", e
	}
	if len(rows) == 0 {
		if base.GatewayConfigInvalid {
			return nil, "env", errors.New("gateway file invalid")
		}
		return base.Gateways, "env", nil
	}
	raw, e := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if e != nil {
		return nil, "", e
	}
	c, e := gateways.ParseConnections([]byte(raw))
	return c, rows[0].Revision, e
}
func SaveGateway(ctx context.Context, id string, c gateways.Connection, revision string) error {
	if baseServices(ctx).LiveEnabled {
		return errors.New("disable live messaging before changing gateways")
	}
	acquired, e := cache.Lock("chichi:settings:gateways", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		old, rev, e := GatewaySnapshot(ctx)
		if e != nil {
			return e
		}
		if rev != revision {
			return errors.New("gateway revision changed")
		}
		if old == nil {
			old = map[string]gateways.Connection{}
		}
		// Clone the map; the startup configuration remains immutable.
		next := map[string]gateways.Connection{}
		for key, v := range old {
			next[key] = v
		}
		if previous, ok := old[id]; ok {
			if previous.Type != c.Type || previous.Type == "generic" {
				return errors.New("existing type cannot be replaced here")
			}
			if c.Secret == "" {
				c.Secret = previous.Secret
			}
			if c.Auth == previous.Auth {
				if c.Password == "" {
					c.Password = previous.Password
				}
				if c.Token == "" {
					c.Token = previous.Token
				}
			}
			c.Social = previous.Social
		}
		if c.Type != "gowa" && c.Type != "gramrift" && c.Type != "telegram" && c.Type != "email" {
			return errors.New("unsupported editable gateway")
		}
		if c.Type == "telegram" && !From(ctx).Features.TelegramEnabled {
			return errors.New("Telegram gateway is disabled by feature flag")
		}
		if c.Type == "email" && !From(ctx).Features.EmailEnabled {
			return errors.New("Email gateway is disabled by feature flag")
		}
		if (c.AllowAll && c.Type != "gowa" && c.Type != "gramrift") || (c.Enabled && !c.InboundSenderPolicyConfigured()) {
			return errors.New("explicit allowlist or allow-all sender policy required")
		}
		if e = c.Validate(id); e != nil {
			return e
		}
		next[id] = c
		raw, e := json.Marshal(next)
		if e != nil {
			return e
		}
		if len(raw) > 1024*1024 {
			return errors.New("gateway configuration too large")
		}
		sealed, e := crypt.EncryptString(ctx, string(raw))
		if e != nil {
			return e
		}
		b := make([]byte, 16)
		if _, e = rand.Read(b); e != nil {
			return e
		}
		now := time.Now().UTC()
		newRevision := hex.EncodeToString(b)
		if rev == "env" {
			_, e = db.Exec(ctx, "insert into chichi_settings (name,ciphertext,revision,created_at,updated_at) values (?,?,?,?,?)", "gateways", sealed, newRevision, now, now)
			return e
		}
		res, e := db.Exec(ctx, "update chichi_settings set ciphertext=?,revision=?,updated_at=? where name=? and revision=?", sealed, newRevision, now, "gateways", rev)
		if e != nil {
			return e
		}
		n, e := res.RowsAffected()
		if e != nil || n != 1 {
			return errors.New("gateway revision changed")
		}
		return nil
	})
	if e != nil {
		return e
	}
	if !acquired {
		return errors.New("gateway settings busy")
	}
	return nil
}
