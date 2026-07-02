package models

import (
	"os"
	"strings"
	"testing"
)

func TestInitSQLContainsM0RuntimeSchema(t *testing.T) {
	raw, err := os.ReadFile("../init.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	for _, want := range []string{
		"CREATE TABLE IF NOT EXISTS outbox_events",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_outbox_events_event_id ON outbox_events(event_id)",
		"CREATE TABLE IF NOT EXISTS inbox_events",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_orders_idempotency_key ON payment_orders(idempotency_key)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_orders_idempotency_key ON refund_orders(idempotency_key)",
		"CONSTRAINT idx_inventory_reservations_order_sku UNIQUE (order_id, sku_id)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_dead_letter_orders_order_id ON dead_letter_orders(order_id)",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("init.sql missing %q", want)
		}
	}
}
