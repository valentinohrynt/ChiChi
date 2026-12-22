package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/db"
)

type Offering struct {
	SKU         string `db:"sku" json:"sku"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	PriceMinor  *int64 `json:"price_minor"`
	Currency    string `json:"currency"`
	Stock       *int64 `json:"stock"`
}
type Knowledge struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}
type category struct{ Category string }

func render(rows []Offering, language string) string {
	text := catalogTextFor(language)
	if len(rows) == 0 {
		return text.noMatch
	}
	parts := []string{}
	for _, r := range rows {
		price := text.priceQuote
		if r.PriceMinor != nil {
			v := *r.PriceMinor
			price = fmt.Sprintf(text.priceFormat, r.Currency, v/100, v%100)
		}
		stock := text.stockUnspecified
		if r.Stock != nil {
			stock = fmt.Sprintf(text.stockFormat, *r.Stock)
		}
		parts = append(parts, fmt.Sprintf("%s (%s)\n%s\n%s\n%s\n%s", r.Name, r.SKU, r.Category, price, stock, r.Description))
	}
	return strings.Join(parts, "\n\n")
}

type Criteria struct {
	Category      *string `json:"category"`
	Kind          *string `json:"kind"`
	Currency      *string `json:"currency"`
	MinPriceMinor *int64  `json:"min_price_minor"`
	MaxPriceMinor *int64  `json:"max_price_minor"`
	InStock       bool    `json:"in_stock"`
	Sort          string  `json:"sort"`
	Offset        int     `json:"offset"`
}

func filter(ctx context.Context, c Criteria, count bool, language string) (string, error) {
	if c.Offset < 0 || c.Offset > 10000 || (c.Kind != nil && *c.Kind != "product" && *c.Kind != "service") {
		return "", errors.New("invalid filters")
	}
	if c.Sort != "name" && c.Sort != "price_asc" && c.Sort != "price_desc" {
		return "", errors.New("invalid sort")
	}
	if (c.MinPriceMinor != nil || c.MaxPriceMinor != nil || c.Sort != "name") && c.Currency == nil {
		return "", errors.New("currency required")
	}
	if c.Currency != nil && len(*c.Currency) != 3 {
		return "", errors.New("invalid currency")
	}
	if c.MinPriceMinor != nil && *c.MinPriceMinor < 0 || c.MaxPriceMinor != nil && *c.MaxPriceMinor < 0 || c.MinPriceMinor != nil && c.MaxPriceMinor != nil && *c.MinPriceMinor > *c.MaxPriceMinor {
		return "", errors.New("invalid price range")
	}
	where := " where published=?"
	args := []any{true}
	if c.Category != nil {
		where += " and category=?"
		args = append(args, *c.Category)
	}
	if c.Kind != nil {
		where += " and kind=?"
		args = append(args, *c.Kind)
	}
	if c.Currency != nil {
		where += " and currency=?"
		args = append(args, *c.Currency)
	}
	if c.MinPriceMinor != nil {
		where += " and price_minor>=?"
		args = append(args, *c.MinPriceMinor)
	}
	if c.MaxPriceMinor != nil {
		where += " and price_minor<=?"
		args = append(args, *c.MaxPriceMinor)
	}
	if c.InStock {
		where += " and stock>0"
	}
	if count {
		n, e := db.SelectOne[int64](ctx, "select count(*) from chichi_offerings"+where, args...)
		return fmt.Sprintf(catalogTextFor(language).countFormat, n), e
	}
	order := "name,sku"
	if c.Sort == "price_asc" {
		where += " and price_minor is not null"
		order = "price_minor asc,name,sku"
	} else if c.Sort == "price_desc" {
		where += " and price_minor is not null"
		order = "price_minor desc,name,sku"
	}
	args = append(args, c.Offset)
	rows, e := db.Select[Offering](ctx, "select sku,kind,name,category,description,price_minor,currency,stock from chichi_offerings"+where+" order by "+order+" limit 5 offset ?", args...)
	if e != nil {
		return "", e
	}
	return render(rows, language), nil
}
func tool(ctx context.Context, name string, raw json.RawMessage, business, language string) (string, error) {
	text := catalogTextFor(language)
	switch name {
	case "catalog_overview", "welcome_customer":
		// No-argument tools: tolerate extra keys or empty JSON emitted by
		// weaker models, but still reject malformed or non-object arguments.
		if trimmed := strings.TrimSpace(string(raw)); trimmed != "" && trimmed != "{}" && trimmed != "null" {
			var x map[string]any
			if json.Unmarshal(raw, &x) != nil {
				return "", errors.New("invalid arguments")
			}
		}
		rows, e := db.Select[category](ctx, "select distinct category from chichi_offerings where published=? order by category limit 10", true)
		if e != nil {
			return "", e
		}
		names := []string{}
		for _, r := range rows {
			names = append(names, r.Category)
		}
		prefix := text.categoriesPrefix
		if name == "welcome_customer" {
			prefix = fmt.Sprintf(text.welcomePrefix, business)
		}
		if len(names) == 0 {
			return prefix + text.noneConfigured, nil
		}
		return prefix + strings.Join(names, ", "), nil
	case "search_offerings", "get_knowledge":
		var q struct {
			Query string `json:"query"`
		}
		if err := decodeArgs(raw, &q); err != nil || len(q.Query) > 200 {
			return "", errors.New("invalid query")
		}
		term := "%" + strings.ToLower(strings.TrimSpace(q.Query)) + "%"
		if name == "search_offerings" {
			rows, e := db.Select[Offering](ctx, "select sku,kind,name,category,description,price_minor,currency,stock from chichi_offerings where published=? and (lower(name) like ? or lower(category) like ? or lower(sku) like ? or lower(description) like ?) order by name,sku limit 5", true, term, term, term, term)
			if e != nil {
				return "", e
			}
			return render(rows, language), nil
		}
		rows, e := db.Select[Knowledge](ctx, "select title,body from chichi_knowledge where published=? and (lower(title) like ? or lower(body) like ?) order by title limit 3", true, term, term)
		if e != nil {
			return "", e
		}
		parts := []string{}
		for _, r := range rows {
			parts = append(parts, r.Title+"\n"+r.Body)
		}
		if len(parts) == 0 {
			return text.knowledgeNone, nil
		}
		return strings.Join(parts, "\n\n"), nil
	case "get_offering_details":
		var q struct {
			SKUs []string `json:"skus"`
		}
		if err := decodeArgs(raw, &q); err != nil || len(q.SKUs) < 1 || len(q.SKUs) > 5 {
			return "", errors.New("invalid SKU list")
		}
		rows, e := db.Select[Offering](ctx, "select sku,kind,name,category,description,price_minor,currency,stock from chichi_offerings where published=? and sku in (?) order by sku", true, db.In(q.SKUs))
		if e != nil {
			return "", e
		}
		return render(rows, language), nil
	case "filter_offerings", "count_offerings":
		var c Criteria
		if err := decodeArgs(raw, &c); err != nil {
			return "", err
		}
		return filter(ctx, c, name == "count_offerings", language)
	}
	return "", errors.New("unknown tool")
}
