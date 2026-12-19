package integrations

import (
	"app/services/runtimeoptions"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
)
type PluginManifest struct{ID string `json:"id"`;Name string `json:"name"`;Version string `json:"version"`;Description string `json:"description"`;License string `json:"license"`;Tools []Tool `json:"tools"`}
func(m PluginManifest)Validate()error{
 if !IDPattern.MatchString(m.ID)||strings.TrimSpace(m.Name)==""||len(m.Name)>100||m.Version==""||len(m.Version)>50||len(m.Description)>1000||len(m.License)>100||len(m.Tools)==0||len(m.Tools)>8{return errors.New("invalid plugin manifest")}
 seen:=map[string]bool{};for _,t:=range m.Tools{
  if seen[t.ID]||t.Token!=""||t.HasToken||t.ClearToken||t.OAuth!=nil||t.Enabled||t.Kind=="catalog_query"||strings.HasPrefix(t.Endpoint,"stdio:"){return errors.New("plugin manifests must contain disabled public HTTPS tools without credentials")}
  if e:=t.Validate();e!=nil{return e};seen[t.ID]=true
 };return nil
}
func ParsePlugin(raw string)(PluginManifest,error){
 var m PluginManifest;if len(raw)>64000{return m,errors.New("manifest too large")};d:=json.NewDecoder(strings.NewReader(raw));d.DisallowUnknownFields();if e:=d.Decode(&m);e!=nil{return m,errors.New("invalid manifest JSON")};if d.Decode(new(any))!=io.EOF{return m,errors.New("unexpected manifest content")};return m,m.Validate()
}
func PluginCatalog()([]PluginManifest,error){
 out:=[]PluginManifest{{ID:"stock_example",Name:"Stock lookup example",Version:"1.0.0",Description:"Synthetic example only. Replace example.com with your authorized public HTTPS endpoint before enabling.",License:"Example configuration",Tools:[]Tool{{ID:"example_stock",Kind:"get",Description:"Read public stock by SKU",Endpoint:"https://example.com/stock",Parameters:[]Parameter{{Name:"sku",Type:"string",Description:"Exact SKU"}},Output:[]string{"stock"}}}}}
 path:=runtimeoptions.Get("CHICHI_PLUGIN_CATALOG_FILE");if path==""{return out,nil};if !filepath.IsAbs(path){return nil,errors.New("plugin catalog path must be absolute")}
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close();b,e:=io.ReadAll(io.LimitReader(f,262145));if e!=nil||len(b)>262144{return nil,errors.New("catalog exceeds limit")}
 var entries []PluginManifest;if json.Unmarshal(b,&entries)!=nil||len(entries)>32{return nil,errors.New("invalid plugin catalog")};seen:=map[string]bool{"stock_example":true}
 for _,m:=range entries{if seen[m.ID]{return nil,errors.New("duplicate plugin ID")};if e=m.Validate();e!=nil{return nil,e};seen[m.ID]=true;out=append(out,m)};return out,nil
}
func ImportPluginTool(ctx context.Context,manifest PluginManifest,toolID,newID string)error{
 _,e:=InstallPluginTool(ctx,"default",manifest,toolID,newID,"admin");return e
}

var (
	pluginWorkspacePattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	pluginInstallationIDPattern   = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

// PluginInstallation records that a declarative plugin tool was imported into
// a workspace. Import never executes plugin code or installs packages; the
// resulting tool starts disabled and must be configured, reviewed and enabled.
type PluginInstallation struct {
	ID           string    `json:"id" db:"id"`
	Workspace    string    `json:"workspace" db:"workspace"`
	PluginID     string    `json:"plugin_id" db:"plugin_id"`
	Version      string    `json:"version" db:"version"`
	ToolID       string    `json:"tool_id" db:"tool_id"`
	ToolKind     string    `json:"tool_kind,omitempty" db:"tool_kind"`
	ManifestHash string    `json:"manifest_hash" db:"manifest_hash"`
	Enabled      bool      `json:"enabled" db:"enabled"`
	InstalledBy  string    `json:"installed_by,omitempty" db:"installed_by"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time `json:"updated_at" db:"updated_at"`
}

func normalizePluginWorkspace(workspace string) (string, error) {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		workspace = "default"
	}
	if !pluginWorkspacePattern.MatchString(workspace) {
		return "", errors.New("invalid plugin workspace")
	}
	return workspace, nil
}

// InstallPluginTool validates a reviewed manifest, saves one of its tools as a
// disabled local draft and records the installation for lifecycle management.
func InstallPluginTool(ctx context.Context, workspace string, manifest PluginManifest, toolID, newID, actor string) (PluginInstallation, error) {
	var out PluginInstallation
	workspace, err := normalizePluginWorkspace(workspace)
	if err != nil {
		return out, err
	}
	if err := manifest.Validate(); err != nil {
		return out, err
	}
	if !IDPattern.MatchString(newID) || strings.TrimSpace(toolID) == "" || len(toolID) > 64 {
		return out, errors.New("invalid local tool ID")
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "admin"
	}
	if len(actor) > 64 {
		return out, errors.New("invalid plugin actor")
	}
	var selected *Tool
	for _, tool := range manifest.Tools {
		if tool.ID == toolID {
			copy := tool
			selected = &copy
			break
		}
	}
	if selected == nil {
		return out, errors.New("tool not found in manifest")
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		return out, err
	}
	manifestHash := Digest(string(raw))
	id := Digest(workspace + "|" + manifest.ID + "|" + newID)
	acquired, err := cache.Lock("chichi:plugins", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_plugin_installations where workspace=?", workspace)
		if err != nil {
			return err
		}
		if count >= 64 {
			return errors.New("plugin installation limit reached")
		}
		existing, err := db.SelectOne[int64](ctx, "select count(*) from chichi_plugin_installations where workspace=? and (id=? or (plugin_id=? and tool_id=?))", workspace, id, manifest.ID, newID)
		if err != nil {
			return err
		}
		if existing > 0 {
			return errors.New("plugin tool already installed")
		}
		toolCount, err := db.SelectOne[int64](ctx, "select count(*) from chichi_custom_tools where id=?", newID)
		if err != nil {
			return err
		}
		if toolCount > 0 {
			return errors.New("local tool ID already exists")
		}
		tool := *selected
		tool.ID, tool.Enabled = newID, false
		if err := Save(ctx, tool, ""); err != nil {
			return err
		}
		now := time.Now().UTC()
		out = PluginInstallation{
			ID: id, Workspace: workspace, PluginID: manifest.ID, Version: manifest.Version,
			ToolID: newID, ToolKind: tool.Kind, ManifestHash: manifestHash, Enabled: false,
			InstalledBy: actor, CreatedAt: now, UpdatedAt: now,
		}
		_, err = db.Exec(ctx, "insert into chichi_plugin_installations (id,workspace,plugin_id,version,tool_id,tool_kind,manifest_hash,enabled,installed_by,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)",
			out.ID, out.Workspace, out.PluginID, out.Version, out.ToolID, out.ToolKind, out.ManifestHash, false, out.InstalledBy, now, now)
		return err
	})
	if err != nil {
		return PluginInstallation{}, err
	}
	if !acquired {
		return PluginInstallation{}, errors.New("plugin store busy")
	}
	return out, nil
}

const pluginInstallationColumns = "id,workspace,plugin_id,version,tool_id,tool_kind,manifest_hash,enabled,installed_by,created_at,updated_at"

func ListPluginInstallations(ctx context.Context, workspace string) ([]PluginInstallation, error) {
	workspace, err := normalizePluginWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[PluginInstallation](ctx, "select "+pluginInstallationColumns+" from chichi_plugin_installations where workspace=? order by created_at desc,id asc limit 100", workspace)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []PluginInstallation{}
	}
	return rows, nil
}

func GetPluginInstallation(ctx context.Context, workspace, id string) (PluginInstallation, error) {
	workspace, err := normalizePluginWorkspace(workspace)
	if err != nil {
		return PluginInstallation{}, err
	}
	if !pluginInstallationIDPattern.MatchString(id) {
		return PluginInstallation{}, errors.New("invalid plugin installation")
	}
	rows, err := db.Select[PluginInstallation](ctx, "select "+pluginInstallationColumns+" from chichi_plugin_installations where workspace=? and id=?", workspace, id)
	if err != nil {
		return PluginInstallation{}, err
	}
	if len(rows) != 1 {
		return PluginInstallation{}, errors.New("plugin installation not found")
	}
	return rows[0], nil
}

// SetPluginInstallationEnabled toggles the imported tool after configuration
// and review. Credentials already stored on the tool are preserved.
func SetPluginInstallationEnabled(ctx context.Context, workspace, id string, enabled bool) (PluginInstallation, error) {
	workspace, err := normalizePluginWorkspace(workspace)
	if err != nil {
		return PluginInstallation{}, err
	}
	if !pluginInstallationIDPattern.MatchString(id) {
		return PluginInstallation{}, errors.New("invalid plugin installation")
	}
	var out PluginInstallation
	acquired, err := cache.Lock("chichi:plugins", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		installation, err := GetPluginInstallation(ctx, workspace, id)
		if err != nil {
			return err
		}
		entry, err := get(ctx, installation.ToolID)
		if err != nil {
			return errors.New("installed plugin tool is unavailable")
		}
		if entry.Tool.Enabled != enabled {
			entry.Tool.Enabled = enabled
			if err := Save(ctx, entry.Tool, entry.Revision); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		result, err := db.Exec(ctx, "update chichi_plugin_installations set enabled=?,updated_at=? where workspace=? and id=?", enabled, now, workspace, id)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			return errors.New("plugin installation not found")
		}
		installation.Enabled, installation.UpdatedAt = enabled, now
		out = installation
		return nil
	})
	if err != nil {
		return PluginInstallation{}, err
	}
	if !acquired {
		return PluginInstallation{}, errors.New("plugin store busy")
	}
	return out, nil
}

// DeletePluginInstallation removes a disabled plugin tool after checking that
// no tool action is pending or executing. Agent assignments are checked by the
// caller before invoking this function.
func DeletePluginInstallation(ctx context.Context, workspace, id string) error {
	workspace, err := normalizePluginWorkspace(workspace)
	if err != nil {
		return err
	}
	if !pluginInstallationIDPattern.MatchString(id) {
		return errors.New("invalid plugin installation")
	}
	acquired, err := cache.Lock("chichi:plugins", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		installation, err := GetPluginInstallation(ctx, workspace, id)
		if err != nil {
			return err
		}
		if installation.Enabled {
			return errors.New("disable plugin tool before uninstalling")
		}
		pending, err := db.SelectOne[int64](ctx, "select count(*) from chichi_tool_actions where tool_id=? and state in ('pending','executing')", installation.ToolID)
		if err != nil {
			return err
		}
		if pending > 0 {
			return errors.New("plugin tool has pending or executing actions")
		}
		if _, err := db.Exec(ctx, "delete from chichi_custom_tools where id=?", installation.ToolID); err != nil {
			return err
		}
		result, err := db.Exec(ctx, "delete from chichi_plugin_installations where workspace=? and id=?", workspace, id)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			return errors.New("plugin installation not found")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("plugin store busy")
	}
	return nil
}
