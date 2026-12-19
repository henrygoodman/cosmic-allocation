package domain

import "time"

// Command asks for one thing to be done (chapter 10). It is named in the imperative, has exactly one
// handler, and if it fails the sender hears about it.
type Command interface{ isCommand() }

type CreateBatch struct {
	Ref string
	SKU string
	Qty int
	ETA *time.Time
}

type Allocate struct {
	OrderID string
	SKU     string
	Qty     int
}

type ChangeBatchQuantity struct {
	Ref string
	Qty int
}

func (CreateBatch) isCommand()         {}
func (Allocate) isCommand()            {}
func (ChangeBatchQuantity) isCommand() {}
