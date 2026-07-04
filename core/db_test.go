package core

import (
	"reflect"
	"testing"

	"GoShop/models"
)

func TestSchedulerDoesNotOwnOutboxTable(t *testing.T) {
	modelsForScheduler := migrationModelsForService("goshop-scheduler-service")
	if hasModel(modelsForScheduler, &models.OutboxEvent{}) {
		t.Fatal("scheduler must not migrate outbox_events")
	}
	if !hasModel(modelsForScheduler, &models.DeadLetterOrder{}) {
		t.Fatal("scheduler should still migrate dead_letter_orders")
	}
}

func TestOutboxOwnersMigrateOutboxTable(t *testing.T) {
	for _, service := range []string{"goshop-order-service", "goshop-payment-service", "goshop-aftersale-service"} {
		if !hasModel(migrationModelsForService(service), &models.OutboxEvent{}) {
			t.Fatalf("%s should migrate outbox_events", service)
		}
	}
}

func TestInboxConsumersMigrateInboxTable(t *testing.T) {
	for _, service := range []string{"goshop-order-service", "goshop-inventory-service", "goshop-promotion-service"} {
		if !hasModel(migrationModelsForService(service), &models.InboxEvent{}) {
			t.Fatalf("%s should migrate inbox_events", service)
		}
	}
}

func TestUnknownServiceDoesNotMigrateAnything(t *testing.T) {
	if got := migrationModelsForService(""); len(got) != 0 {
		t.Fatalf("empty service should not migrate %d models", len(got))
	}
	if got := migrationModelsForService("unknown-service"); len(got) != 0 {
		t.Fatalf("unknown service should not migrate %d models", len(got))
	}
}

func hasModel(modelsForService []interface{}, want interface{}) bool {
	wantType := reflect.TypeOf(want)
	for _, model := range modelsForService {
		if reflect.TypeOf(model) == wantType {
			return true
		}
	}
	return false
}
