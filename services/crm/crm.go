package crm

import (
	"app/services/integrations"
	"app/services/operators"
	"context"
	"encoding/json"
	"errors"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"regexp"
	"strings"
	"time"
)

var ErrAssigneeUnavailable = errors.New("assignee unavailable")
var scopePattern = regexp.MustCompile("^[a-f0-9]{64}$")
var labelPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9 _-]{0,39}$")
var customStagePattern = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,23}$")

type Profile struct {
	Name            string   `json:"name"`
	Notes           string   `json:"notes"`
	Labels          []string `json:"labels"`
	Agent           string   `json:"agent"`
	SharedMemory    string   `json:"shared_memory,omitempty"`
	ShareWithLinked bool     `json:"share_with_linked,omitempty"`
}
type Contact struct {
	Scope      string    `json:"scope"`
	GatewayID  string    `json:"gateway_id"`
	Ciphertext string    `json:"-"`
	Revision   string    `json:"revision"`
	GroupID    *string   `json:"group_id"`
	Assignee   *string   `json:"assignee"`
	Stage      string    `json:"stage"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	Profile    Profile   `json:"profile"`
}
type Summary struct {
	Scope       string    `json:"scope"`
	GatewayID   string    `json:"gateway_id"`
	MessageID   int64     `json:"message_id"`
	DeliveredID *int64    `json:"delivered_id"`
	Total       int64     `json:"total"`
	LastAt      time.Time `json:"last_at"`
}

func ValidScope(v string) bool { return scopePattern.MatchString(v) }
func ValidLabel(v string) bool { return labelPattern.MatchString(v) }
func ValidStage(s string) bool {
	switch s {
	case "new", "lead", "qualified", "customer", "closed":
		return true
	}
	return customStagePattern.MatchString(s)
}
func (p Profile) Validate() error {
	if len(p.Name) > 160 || len(p.Notes) > 4000 || len(p.Agent) > 64 || len(p.SharedMemory) > 2000 || len(p.Labels) > 20 {
		return errors.New("contact field too large")
	}
	seen := map[string]bool{}
	for _, s := range p.Labels {
		if !ValidLabel(s) || seen[s] {
			return errors.New("invalid label")
		}
		seen[s] = true
	}
	return nil
}
func Get(ctx context.Context, scope string) (Contact, error) {
	var out Contact
	if !ValidScope(scope) {
		return out, errors.New("invalid conversation")
	}
	rows, e := db.Select[Contact](ctx, "select scope,gateway_id,ciphertext,revision,group_id,assignee,stage,created_at,updated_at from chichi_contacts where scope=?", scope)
	if e != nil {
		return out, e
	}
	if len(rows) == 0 {
		return out, nil
	}
	out = rows[0]
	raw, e := crypt.DecryptString(ctx, out.Ciphertext)
	if e != nil {
		return out, e
	}
	e = json.Unmarshal([]byte(raw), &out.Profile)
	return out, e
}

// GetMany loads CRM contacts for a bounded set of conversation scopes in one
// query to avoid N+1 lookups when enriching inbox rows.
func GetMany(ctx context.Context, scopes []string) (map[string]Contact, error) {
	out := map[string]Contact{}
	if len(scopes) == 0 {
		return out, nil
	}
	if len(scopes) > 100 {
		return nil, errors.New("too many contact scopes")
	}
	for _, s := range scopes {
		if !ValidScope(s) {
			return nil, errors.New("invalid conversation")
		}
	}
	rows, e := db.Select[Contact](ctx, "select scope,gateway_id,ciphertext,revision,group_id,assignee,stage,created_at,updated_at from chichi_contacts where scope in (?)", db.In(scopes))
	if e != nil {
		return nil, e
	}
	for _, row := range rows {
		raw, e := crypt.DecryptString(ctx, row.Ciphertext)
		if e != nil {
			return nil, e
		}
		if e = json.Unmarshal([]byte(raw), &row.Profile); e != nil {
			return nil, e
		}
		out[row.Scope] = row
	}
	return out, nil
}
func Ensure(ctx context.Context, scope, gateway string) error {
	if !ValidScope(scope) || gateway == "" || len(gateway) > 64 {
		return errors.New("invalid contact scope")
	}
	current, e := Get(ctx, scope)
	if e != nil {
		return e
	}
	if current.Scope != "" {
		return nil
	}
	sealed, e := crypt.EncryptString(ctx, "{}")
	if e != nil {
		return e
	}
	rev, e := integrations.NewID()
	if e != nil {
		return e
	}
	now := time.Now().UTC()
	_, e = db.Table("chichi_contacts").Upsert(ctx, []db.Values{{"scope": scope, "gateway_id": gateway, "ciphertext": sealed, "revision": rev, "stage": "new", "created_at": now, "updated_at": now}}, []string{"scope"}, []string{"scope"})
	return e
}
func Contacts(ctx context.Context, offset int) ([]Contact, []Summary, error) {
	if offset < 0 || offset > 100000 {
		return nil, nil, errors.New("invalid offset")
	}
	q := "select scope,gateway_id,max(id) as message_id,max(case when status='sent' and remote_change is null and outgoing_change is null then id else null end) as delivered_id,count(*) as total,max(created_at) as last_at from chichi_messages m where status!='erased'"
	args := []any{}
	if operators.Scoped(ctx) {
		filter, params := operators.ScopePredicate("m", operators.Username(ctx))
		q += " and " + filter
		args = append(args, params...)
	}
	q += " group by scope,gateway_id order by max(id) desc limit 50 offset ?"
	args = append(args, offset)
	summaries, e := db.Select[Summary](ctx, q, args...)
	if e != nil {
		return nil, nil, e
	}
	out := []Contact{}
	for _, s := range summaries {
		v, e := Get(ctx, s.Scope)
		if e != nil {
			return nil, nil, e
		}
		if v.Scope == "" {
			v.Scope = s.Scope
			v.GatewayID = s.GatewayID
			v.Stage = "new"
		}
		out = append(out, v)
	}
	return out, summaries, nil
}
func Save(ctx context.Context, scope, revision string, p Profile, stage, assignee string) error {
	if !ValidScope(scope) || !ValidStage(stage) || p.Validate() != nil || len(assignee) > 64 {
		return errors.New("invalid contact")
	}
	acquired, e := cache.Lock("chichi:conversation:"+scope, 30*time.Second).Run(ctx, func(ctx context.Context) error {
		type row struct{ GatewayID string }
		rows, e := db.Select[row](ctx, "select gateway_id from chichi_messages where scope=? and status!='erased' order by id desc limit 1", scope)
		if e != nil {
			return e
		}
		if len(rows) == 0 {
			return errors.New("conversation unavailable")
		}
		if !operators.CanScope(ctx, scope) {
			return errors.New("contact access denied")
		}
		current, e := Get(ctx, scope)
		if e != nil {
			return e
		}
		if operators.Role(ctx) != "" && operators.Role(ctx) != "admin" && (current.Profile.Agent != p.Agent || current.Profile.SharedMemory != p.SharedMemory || current.Profile.ShareWithLinked != p.ShareWithLinked || operators.Scoped(ctx) && Assigned(current) != assignee) {
			return errors.New("administrator-controlled contact fields")
		}
		if current.Revision != revision {
			return errors.New("stale contact revision")
		}
		if current.Scope == "" {
			if e = Ensure(ctx, scope, rows[0].GatewayID); e != nil {
				return e
			}
			current, e = Get(ctx, scope)
			if e != nil {
				return e
			}
		}
		return Update(ctx, current, p, stage, assignee)
	})
	if e != nil {
		return e
	}
	if !acquired {
		return errors.New("conversation busy")
	}
	return nil
}

// Update is called while the conversation lock is held, including by automation.
func Update(ctx context.Context, c Contact, p Profile, stage, assignee string) error {
	if !ValidStage(stage) || p.Validate() != nil {
		return errors.New("invalid contact update")
	}
	if assignee != "" {
		n, e := db.SelectOne[int64](ctx, "select count(*) from chichi_operators where username=? and enabled=? and role=?", assignee, true, "support")
		if e != nil {
			return e
		}
		if n != 1 {
			return ErrAssigneeUnavailable
		}
	}
	raw, e := json.Marshal(p)
	if e != nil {
		return e
	}
	sealed, e := crypt.EncryptString(ctx, string(raw))
	if e != nil {
		return e
	}
	rev, e := integrations.NewID()
	if e != nil {
		return e
	}
	var owner any
	if assignee != "" {
		owner = assignee
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		res, e := db.Exec(ctx, "update chichi_contacts set ciphertext=?,revision=?,stage=?,assignee=?,updated_at=? where scope=? and revision=?", sealed, rev, stage, owner, time.Now().UTC(), c.Scope, c.Revision)
		if e != nil {
			return e
		}
		n, e := res.RowsAffected()
		if e != nil || n != 1 {
			return errors.New("contact changed")
		}
		if c.Stage != stage {
			_, e = db.Exec(ctx, "insert into chichi_pipeline_events (scope,gateway_id,from_stage,to_stage,created_at) values (?,?,?,?,?)", c.Scope, c.GatewayID, c.Stage, stage, time.Now().UTC())
			if e != nil {
				return e
			}
		}
		return nil
	})
}
func Assigned(c Contact) string {
	if c.Assignee == nil {
		return ""
	}
	return *c.Assignee
}
func HasLabel(c Contact, v string) bool {
	for _, x := range c.Profile.Labels {
		if x == v {
			return true
		}
	}
	return false
}
func Link(ctx context.Context, a, b string, confirmed bool) error {
	if !confirmed || !ValidScope(a) || !ValidScope(b) || a == b {
		return errors.New("explicit verified identity link required")
	}
	// Linked identities are a CRM view only: never share message history or private lookups.
	acquired, e := cache.Lock("chichi:crm:link", 15*time.Second).Run(ctx, func(ctx context.Context) error {
		x, e := Get(ctx, a)
		if e != nil {
			return e
		}
		y, e := Get(ctx, b)
		if e != nil {
			return e
		}
		if x.Scope == "" || y.Scope == "" {
			return errors.New("save both contacts before linking")
		}
		if x.GroupID != nil && y.GroupID != nil && *x.GroupID != *y.GroupID {
			return errors.New("unlink existing groups first")
		}
		id, e := integrations.NewID()
		if e != nil {
			return e
		}
		if x.GroupID != nil {
			id = *x.GroupID
		}
		if y.GroupID != nil {
			id = *y.GroupID
		}
		_, e = db.Exec(ctx, "update chichi_contacts set group_id=? where scope in (?)", id, db.In([]string{a, b}))
		return e
	})
	if e != nil {
		return e
	}
	if !acquired {
		return errors.New("identity link busy")
	}
	return nil
}
func Unlink(ctx context.Context, scope string) error {
	if !ValidScope(scope) {
		return errors.New("invalid contact")
	}
	_, e := db.Exec(ctx, "update chichi_contacts set group_id=null where scope=?", scope)
	return e
}
func Erase(ctx context.Context, scope string) error {
	for _, q := range []string{"delete from chichi_campaign_targets where scope=?", "delete from chichi_campaign_consents where scope=?", "delete from chichi_contact_teams where scope=?", "delete from chichi_contacts where scope=?", "delete from chichi_automation_runs where scope=?", "delete from chichi_tool_actions where scope=?", "delete from chichi_feedback where scope=?", "delete from chichi_pipeline_events where scope=?", "delete from chichi_revenue_entries where scope=?", "delete from chichi_crm_summaries where scope=?", "delete from chichi_crm_preferences where scope=?"} {
		if _, e := db.Exec(ctx, q, scope); e != nil {
			return e
		}
	}
	return nil
}
func HasUnresolvedAction(ctx context.Context, scope string) (bool, error) {
	n, e := db.SelectOne[int64](ctx, "select count(*) from chichi_tool_actions where scope=? and state in ('pending','executing','unknown')", scope)
	if e != nil || n > 0 {
		return n > 0, e
	}
	n, e = db.SelectOne[int64](ctx, "select count(*) from chichi_campaign_targets where scope=? and state in ('sending','delivery_unknown')", scope)
	return n > 0, e
}
func NormalizeLabel(v string) string { return strings.TrimSpace(v) }
