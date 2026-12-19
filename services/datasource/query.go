package datasource

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// QueryApproved executes one of the bounded, read-only query templates against
// the source's approved public view. Workflow authors never supply raw SQL.
func QueryApproved(ctx context.Context, id, template string, parameters map[string]any) ([]map[string]any, error) {
	if !sourceID.MatchString(id) {
		return nil, errors.New("invalid data source")
	}
	if parameters == nil {
		parameters = map[string]any{}
	}
	if len(parameters) > 8 {
		return nil, errors.New("too many query parameters")
	}
	if template != "by_sku" && template != "list" {
		return nil, errors.New("unsupported approved query template")
	}
	_, c, err := Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !c.Approved || !c.Enabled || c.Private != nil || c.Driver == "rest" {
		return nil, errors.New("data source is not approved for query")
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	err = c.read(ctx, func(ctx context.Context, tx *sql.Tx) error {
		views, err := c.views(ctx, tx)
		if err != nil {
			return err
		}
		allowed := map[string]bool{}
		for _, view := range views {
			if view.Name == c.View {
				for _, column := range view.Columns {
					allowed[column.Name] = true
				}
			}
		}
		if len(allowed) == 0 {
			return errors.New("approved view not found")
		}
		mapping := c.Mapping
		columns := []struct{ name, column string }{
			{"sku", mapping.SKU}, {"name", mapping.Name}, {"category", mapping.Category},
			{"description", mapping.Description}, {"price", mapping.Price}, {"stock", mapping.Stock},
			{"currency", mapping.Currency}, {"kind", mapping.Kind}, {"image", mapping.Image},
		}
		parts, names := []string{}, []string{}
		for _, item := range columns {
			if item.column == "" {
				continue
			}
			if !ident.MatchString(item.column) || !allowed[item.column] {
				return errors.New("approved column unavailable")
			}
			parts = append(parts, c.quote(item.column))
			names = append(names, item.name)
		}
		if len(parts) == 0 {
			return errors.New("no approved columns")
		}
		relation := c.quote(c.View)
		if c.Driver == "postgres" || c.Driver == "oracle" || c.Driver == "sqlserver" {
			relation = c.quote(c.Schema) + "." + relation
		}
		limit := 20
		if template == "by_sku" {
			limit = 1
		} else if value, ok := numberParam(parameters["limit"]); ok {
			limit = value
		}
		if limit < 1 || limit > 100 {
			return errors.New("query limit out of range")
		}
		prefix := "select "
		if c.Driver == "sqlserver" {
			prefix = "select top (" + strconv.Itoa(limit) + ") "
		}
		query := prefix + strings.Join(parts, ",") + " from " + relation
		args := []any{}
		if template == "by_sku" {
			sku, ok := parameters["sku"].(string)
			if !ok || strings.TrimSpace(sku) == "" || len(sku) > 256 {
				return errors.New("sku parameter required")
			}
			if mapping.SKU == "" || !allowed[mapping.SKU] {
				return errors.New("approved SKU mapping unavailable")
			}
			query += " where " + c.quote(mapping.SKU) + " = " + c.placeholder(1)
			args = append(args, sku)
		}
		switch c.Driver {
		case "sqlserver":
		case "oracle":
			query += " fetch first " + strconv.Itoa(limit) + " rows only"
		default:
			query += " limit " + strconv.Itoa(limit)
		}
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return errors.New("approved query failed")
		}
		defer rows.Close()
		for rows.Next() {
			values := make([]sql.NullString, len(names))
			dest := make([]any, len(names))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := rows.Scan(dest...); err != nil {
				return errors.New("approved query scan failed")
			}
			item := map[string]any{}
			for i, name := range names {
				if values[i].Valid {
					item[name] = values[i].String
				} else {
					item[name] = nil
				}
			}
			out = append(out, item)
			if len(out) >= limit {
				break
			}
		}
		if err := rows.Err(); err != nil {
			return errors.New("approved query incomplete")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c Config) placeholder(index int) string {
	switch c.Driver {
	case "postgres":
		return "$" + strconv.Itoa(index)
	case "oracle":
		return ":" + strconv.Itoa(index)
	case "sqlserver":
		return "@p" + strconv.Itoa(index)
	default:
		return "?"
	}
}

func numberParam(value any) (int, bool) {
	switch v := value.(type) {
	case float64:
		return int(v), v == float64(int(v))
	case int:
		return v, true
	case int64:
		return int(v), true
	case json.Number:
		n, err := v.Int64()
		return int(n), err == nil
	default:
		return 0, false
	}
}
