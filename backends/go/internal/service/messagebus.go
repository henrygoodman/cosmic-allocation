package service

import (
	"context"
	"fmt"
	"log"
	"reflect"
	"time"

	"github.com/henrygoodman/cosmic-allocation/backends/go/internal/domain"
)

// Handler does the work for one kind of message and returns the events that resulted, usually
// straight from UnitOfWork.Commit.
type Handler[M any] func(ctx context.Context, message M) ([]domain.Event, error)

// MessageBus routes each command to its one handler, then keeps going until every event that came
// out of it, directly or indirectly, has been handled too. Register handlers before using it.
type MessageBus struct {
	commands map[reflect.Type]Handler[domain.Command]
	events   map[reflect.Type][]Handler[domain.Event]
}

func NewMessageBus() *MessageBus {
	return &MessageBus{
		commands: map[reflect.Type]Handler[domain.Command]{},
		events:   map[reflect.Type][]Handler[domain.Event]{},
	}
}

// OnCommand sets the handler for commands of type C. (A function, because Go methods cannot have
// type parameters of their own.)
func OnCommand[C domain.Command](b *MessageBus, handle Handler[C]) {
	b.commands[reflect.TypeFor[C]()] = func(ctx context.Context, c domain.Command) ([]domain.Event, error) {
		return handle(ctx, c.(C))
	}
}

// OnEvent adds a handler for events of type E.
func OnEvent[E domain.Event](b *MessageBus, handle Handler[E]) {
	t := reflect.TypeFor[E]()
	b.events[t] = append(b.events[t], func(ctx context.Context, e domain.Event) ([]domain.Event, error) {
		return handle(ctx, e.(E))
	})
}

// Handle runs a command and returns its error. Once the command has succeeded Handle returns nil,
// whatever happens to the events: their failures are retried, then logged.
func (b *MessageBus) Handle(ctx context.Context, command domain.Command) error {
	handle, ok := b.commands[reflect.TypeOf(command)]
	if !ok {
		return fmt.Errorf("no handler for command %T", command)
	}
	queue, err := handle(ctx, command)
	if err != nil {
		return err
	}

	// The command is committed, so its consequences must run even if the caller hangs up now.
	ctx = context.WithoutCancel(ctx)
	for len(queue) > 0 {
		event := queue[0]
		queue = append(queue[1:], b.handleEvent(ctx, event)...)
	}
	return nil
}

func (b *MessageBus) handleEvent(ctx context.Context, event domain.Event) []domain.Event {
	var raised []domain.Event
	for _, handle := range b.events[reflect.TypeOf(event)] {
		err := Retry(ctx, func() error {
			more, err := handle(ctx, event)
			raised = append(raised, more...)
			return err
		})
		if err != nil {
			log.Printf("giving up on event %T%+v: %v", event, event, err)
		}
	}
	return raised
}

// Retry calls attempt up to three times, pausing a little longer each time. It suits failures that
// may pass, such as a ConflictError or a mail server restarting.
func Retry(ctx context.Context, attempt func() error) error {
	const attempts = 3
	pause := 50 * time.Millisecond
	for n := 1; ; n++ {
		err := attempt()
		if err == nil || n == attempts {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(pause):
			pause *= 2
		}
	}
}
