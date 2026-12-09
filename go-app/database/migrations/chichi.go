package migrations

import (
 "context"
 "go.laravel.com/schema"
)
func createChiChi(ctx context.Context) error {
 if err:=schema.Create(ctx,"chichi_messages",func(t *schema.Blueprint){
  t.ID();t.String("event_key").Length(64).Unique();t.String("scope").Length(64)
  t.String("gateway_id").Length(64);t.String("route_hash").Length(64)
  t.Text("payload");t.Text("answer").Nullable();t.String("status").Length(32)
  t.String("outgoing_id").Length(191).Nullable()
  t.Integer("generation_attempts").Default(0)
  t.Timestamp("created_at");t.Timestamp("updated_at")
  t.Index("scope","id");t.Index("status","updated_at")
 });err!=nil{return err}
 if err:=schema.Create(ctx,"chichi_offerings",func(t *schema.Blueprint){
  t.ID();t.String("sku").Length(100).Unique();t.String("kind").Length(20)
  t.String("name");t.String("category");t.Text("description")
  t.BigInteger("price_minor").Nullable();t.String("currency").Length(3)
  t.Integer("stock").Nullable();t.Boolean("published").Default(false)
  t.Timestamps();t.Index("published","category")
 });err!=nil{return err}
 if err:=schema.Create(ctx,"chichi_knowledge",func(t *schema.Blueprint){
  t.ID();t.String("slug").Length(100).Unique();t.String("title");t.Text("body")
  t.Boolean("published").Default(false);t.Timestamps()
 });err!=nil{return err}
 return schema.Create(ctx,"chichi_controls",func(t *schema.Blueprint){
  t.String("scope").Length(64).Unique();t.Boolean("paused").Default(false);t.Timestamps()
 })
}
