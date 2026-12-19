// Package logging stands in for external services when none is configured: it logs what would have
// been sent.
package logging

import (
	"context"
	"log"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
)

type Notifications struct{}

func (Notifications) Send(_ context.Context, destination, message string) error {
	log.Printf("notification to %s: %s", destination, message)
	return nil
}

type Publisher struct{}

func (Publisher) PublishAllocated(_ context.Context, event domain.Allocated) error {
	log.Printf("event %T%+v", event, event)
	return nil
}
