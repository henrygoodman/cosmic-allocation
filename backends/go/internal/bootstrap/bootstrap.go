// Package bootstrap is the composition root (chapter 13): the one place that knows which handler
// answers which message, and which adapters they get.
package bootstrap

import "github.com/henrygoodman/cosmic-allocation/backends/go/internal/service"

// MessageBus registers every handler. Entrypoints pass real adapters, tests pass fakes.
func MessageBus(h *service.Handlers) *service.MessageBus {
	bus := service.NewMessageBus()

	service.OnCommand(bus, h.CreateBatch)
	service.OnCommand(bus, h.Allocate)
	service.OnCommand(bus, h.ChangeBatchQuantity)

	service.OnEvent(bus, h.PublishAllocated)
	service.OnEvent(bus, h.Reallocate)
	service.OnEvent(bus, h.SendOutOfStockNotification)

	return bus
}
