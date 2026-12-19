package providers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

var storeWorkspacePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,63}$`)
var routeIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func normalizeStoreWorkspace(workspace string) (string, error) {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return "default", nil
	}
	if !storeWorkspacePattern.MatchString(workspace) {
		return "", errors.New("invalid workspace")
	}
	return workspace, nil
}

type storedRow struct {
	ID         string `db:"id"`
	Workspace  string `db:"workspace"`
	Ciphertext string `db:"ciphertext"`
	Revision   string `db:"revision"`
	Enabled    bool   `db:"enabled"`
}

func newRevision() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ListStored returns redacted provider configurations across workspaces. It is
// kept for backward-compatible administrative callers and tests; application
// execution paths should use ListStoredForWorkspace.
func ListStored(ctx context.Context) ([]Config, error) {
	return listStored(ctx, "")
}

// ListStoredForWorkspace returns redacted provider configurations owned by one
// workspace. Secrets are decrypted only inside the server process.
func ListStoredForWorkspace(ctx context.Context, workspace string) ([]Config, error) {
	workspace, err := normalizeStoreWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	return listStored(ctx, workspace)
}

func listStored(ctx context.Context, workspace string) ([]Config, error) {
	query := "select id,workspace,ciphertext,revision,enabled from chichi_provider_configs"
	args := []any{}
	if workspace != "" {
		query += " where workspace=?"
		args = append(args, workspace)
	}
	query += " order by id limit 64"
	rows, err := db.Select[storedRow](ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := make([]Config, 0, len(rows))
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		var cfg Config
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return nil, err
		}
		cfg.ID, cfg.Workspace, cfg.Enabled, cfg.Revision = row.ID, row.Workspace, row.Enabled, row.Revision
		out = append(out, cfg.Public())
	}
	return out, nil
}

func storedRowForWorkspace(ctx context.Context, workspace, id string) (storedRow, error) {
	if !configIDPattern.MatchString(id) {
		return storedRow{}, errors.New("invalid provider ID")
	}
	query := "select id,workspace,ciphertext,revision,enabled from chichi_provider_configs where id=?"
	args := []any{id}
	if workspace != "" {
		query += " and workspace=?"
		args = append(args, workspace)
	}
	rows, err := db.Select[storedRow](ctx, query, args...)
	if err != nil {
		return storedRow{}, err
	}
	if len(rows) != 1 {
		return storedRow{}, errors.New("provider not found")
	}
	return rows[0], nil
}

func decodeStoredRow(ctx context.Context, row storedRow) (Config, error) {
	var cfg Config
	raw, err := crypt.DecryptString(ctx, row.Ciphertext)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, err
	}
	cfg.ID, cfg.Workspace, cfg.Enabled, cfg.Revision = row.ID, row.Workspace, row.Enabled, row.Revision
	return cfg, nil
}

func getStoredFull(ctx context.Context, id string) (Config, string, error) {
	row, err := storedRowForWorkspace(ctx, "", id)
	if err != nil {
		return Config{}, "", err
	}
	cfg, err := decodeStoredRow(ctx, row)
	return cfg, row.Revision, err
}

func getStoredFullForWorkspace(ctx context.Context, workspace, id string) (Config, string, error) {
	workspace, err := normalizeStoreWorkspace(workspace)
	if err != nil {
		return Config{}, "", err
	}
	row, err := storedRowForWorkspace(ctx, workspace, id)
	if err != nil {
		return Config{}, "", err
	}
	cfg, err := decodeStoredRow(ctx, row)
	return cfg, row.Revision, err
}

// SaveStored creates or updates a provider. When APIKey is blank, the old key
// is retained only if provider type and base URL are unchanged so a credential
// can never be rebound to a different endpoint. A provider ID is owned by one
// workspace and cannot be overwritten by another workspace.
func SaveStored(ctx context.Context, cfg Config, revision string) error {
	workspace, err := normalizeStoreWorkspace(cfg.Workspace)
	if err != nil {
		return err
	}
	cfg.Workspace = workspace
	acquired, err := cache.Lock("chichi:providers", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		rows, err := db.Select[storedRow](ctx, "select id,workspace,ciphertext,revision,enabled from chichi_provider_configs where id=?", cfg.ID)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			if revision != "" {
				return errors.New("stale provider revision")
			}
			count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_provider_configs where workspace=?", workspace)
			if err != nil {
				return err
			}
			if count >= 32 {
				return errors.New("provider limit reached")
			}
		} else {
			if rows[0].Workspace != workspace {
				return errors.New("provider belongs to another workspace")
			}
			if rows[0].Revision != revision {
				return errors.New("stale provider revision")
			}
			old, _, err := getStoredFullForWorkspace(ctx, workspace, cfg.ID)
			if err != nil {
				return err
			}
			if cfg.APIKey == "" && old.APIKey != "" && old.Type == cfg.Type && old.baseURL() == cfg.baseURL() {
				cfg.APIKey = old.APIKey
			}
		}
		cfg.Revision = ""
		if err := cfg.Validate(); err != nil {
			return err
		}
		raw, err := json.Marshal(cfg)
		if err != nil {
			return err
		}
		if len(raw) > 32000 {
			return errors.New("provider configuration too large")
		}
		sealed, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		next, err := newRevision()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if len(rows) == 0 {
			_, err = db.Exec(ctx, "insert into chichi_provider_configs (id,workspace,ciphertext,revision,enabled,created_at,updated_at) values (?,?,?,?,?,?,?)", cfg.ID, cfg.Workspace, sealed, next, cfg.Enabled, now, now)
			return err
		}
		res, err := db.Exec(ctx, "update chichi_provider_configs set ciphertext=?,revision=?,enabled=?,updated_at=? where id=? and revision=? and workspace=?", sealed, next, cfg.Enabled, now, cfg.ID, revision, workspace)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil || n != 1 {
			return errors.New("stale provider revision")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("provider settings busy")
	}
	return nil
}

func DeleteStored(ctx context.Context, id, revision string) error {
	return deleteStored(ctx, "", id, revision)
}

// DeleteStoredForWorkspace deletes a provider only when it belongs to the
// supplied workspace.
func DeleteStoredForWorkspace(ctx context.Context, workspace, id, revision string) error {
	workspace, err := normalizeStoreWorkspace(workspace)
	if err != nil {
		return err
	}
	return deleteStored(ctx, workspace, id, revision)
}

func deleteStored(ctx context.Context, workspace, id, revision string) error {
	acquired, err := cache.Lock("chichi:providers", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		row, err := storedRowForWorkspace(ctx, workspace, id)
		if err != nil {
			return err
		}
		if row.Revision != revision {
			return errors.New("stale provider revision")
		}
		// Refuse to leave routes pointing at a deleted provider.
		routes, err := ListRoutes(ctx)
		if err != nil {
			return err
		}
		for _, route := range routes {
			if route.Primary == id {
				return errors.New("provider is used by a model route")
			}
			for _, fallback := range route.Fallbacks {
				if fallback == id {
					return errors.New("provider is used by a model route")
				}
			}
		}
		res, err := db.Exec(ctx, "delete from chichi_provider_configs where id=? and revision=? and workspace=?", id, revision, row.Workspace)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil || n != 1 {
			return errors.New("stale provider revision")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("provider settings busy")
	}
	return nil
}

// LoadRegistry builds a live registry from stored provider configurations.
// It intentionally compiles every provider before returning so a malformed
// legacy row cannot partially enable a route.
func LoadRegistry(ctx context.Context) (*Registry, error) {
	return loadRegistry(ctx, "")
}

// LoadRegistryForWorkspace builds a registry containing only providers owned
// by the selected workspace.
func LoadRegistryForWorkspace(ctx context.Context, workspace string) (*Registry, error) {
	workspace, err := normalizeStoreWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	return loadRegistry(ctx, workspace)
}

func loadRegistry(ctx context.Context, workspace string) (*Registry, error) {
	query := "select id,workspace,ciphertext,revision,enabled from chichi_provider_configs"
	args := []any{}
	if workspace != "" {
		query += " where workspace=?"
		args = append(args, workspace)
	}
	query += " order by id limit 64"
	rows, err := db.Select[storedRow](ctx, query, args...)
	if err != nil {
		return nil, err
	}
	registry := NewRegistry()
	for _, row := range rows {
		cfg, err := decodeStoredRow(ctx, row)
		if err != nil {
			return nil, err
		}
		if err := registry.Register(cfg); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

type routeRow struct {
	ID         string `db:"id"`
	Workspace  string `db:"workspace"`
	Ciphertext string `db:"ciphertext"`
	Revision   string `db:"revision"`
}

func ListRoutes(ctx context.Context) ([]Route, error) {
	return listRoutes(ctx, "")
}

// ListRoutesForWorkspace lists model routes owned by one workspace.
func ListRoutesForWorkspace(ctx context.Context, workspace string) ([]Route, error) {
	workspace, err := normalizeStoreWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	return listRoutes(ctx, workspace)
}

func listRoutes(ctx context.Context, workspace string) ([]Route, error) {
	query := "select id,workspace,ciphertext,revision from chichi_model_routes"
	args := []any{}
	if workspace != "" {
		query += " where workspace=?"
		args = append(args, workspace)
	}
	query += " order by id limit 64"
	rows, err := db.Select[routeRow](ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := make([]Route, 0, len(rows))
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		var route Route
		if err := json.Unmarshal([]byte(raw), &route); err != nil {
			return nil, err
		}
		route.ID, route.Workspace = row.ID, row.Workspace
		route.Revision = row.Revision
		out = append(out, route)
	}
	return out, nil
}

func SaveRoute(ctx context.Context, route Route, revision string) error {
	if err := route.Validate(); err != nil {
		return err
	}
	if !routeIDPattern.MatchString(route.ID) {
		return errors.New("route ID required")
	}
	workspace, err := normalizeStoreWorkspace(route.Workspace)
	if err != nil {
		return err
	}
	route.Workspace = workspace
	acquired, err := cache.Lock("chichi:providers", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		refs := append([]string{route.Primary}, route.Fallbacks...)
		for _, id := range refs {
			if _, _, err := getStoredFullForWorkspace(ctx, workspace, id); err != nil {
				return errors.New("route references unknown provider in this workspace")
			}
		}
		rows, err := db.Select[routeRow](ctx, "select id,workspace,ciphertext,revision from chichi_model_routes where id=?", route.ID)
		if err != nil {
			return err
		}
		if len(rows) == 1 && rows[0].Workspace != workspace {
			return errors.New("route belongs to another workspace")
		}
		if len(rows) == 0 && revision != "" || len(rows) == 1 && rows[0].Revision != revision {
			return errors.New("stale route revision")
		}
		if len(rows) == 0 {
			count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_model_routes where workspace=?", workspace)
			if err != nil {
				return err
			}
			if count >= 64 {
				return errors.New("model route limit reached")
			}
		}
		raw, err := json.Marshal(route)
		if err != nil {
			return err
		}
		sealed, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		next, err := newRevision()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if len(rows) == 0 {
			_, err = db.Exec(ctx, "insert into chichi_model_routes (id,workspace,ciphertext,revision,created_at,updated_at) values (?,?,?,?,?,?)", route.ID, route.Workspace, sealed, next, now, now)
			return err
		}
		res, err := db.Exec(ctx, "update chichi_model_routes set ciphertext=?,revision=?,updated_at=? where id=? and revision=? and workspace=?", sealed, next, now, route.ID, revision, workspace)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil || n != 1 {
			return errors.New("stale route revision")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("provider settings busy")
	}
	return nil
}

func DeleteRoute(ctx context.Context, id, revision string) error {
	return deleteRoute(ctx, "", id, revision)
}

// DeleteRouteForWorkspace deletes a route only when owned by workspace.
func DeleteRouteForWorkspace(ctx context.Context, workspace, id, revision string) error {
	workspace, err := normalizeStoreWorkspace(workspace)
	if err != nil {
		return err
	}
	return deleteRoute(ctx, workspace, id, revision)
}

func deleteRoute(ctx context.Context, workspace, id, revision string) error {
	if len(strings.TrimSpace(id)) == 0 || len(id) > 64 {
		return errors.New("invalid route ID")
	}
	acquired, err := cache.Lock("chichi:providers", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		query := "select id,workspace,ciphertext,revision from chichi_model_routes where id=?"
		args := []any{id}
		if workspace != "" {
			query += " and workspace=?"
			args = append(args, workspace)
		}
		rows, err := db.Select[routeRow](ctx, query, args...)
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].Revision != revision {
			return errors.New("stale route revision")
		}
		res, err := db.Exec(ctx, "delete from chichi_model_routes where id=? and revision=? and workspace=?", id, revision, rows[0].Workspace)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil || n != 1 {
			return errors.New("stale route revision")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("provider settings busy")
	}
	return nil
}
