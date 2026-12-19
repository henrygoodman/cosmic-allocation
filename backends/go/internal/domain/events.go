package domain

// Event records something that has happened (chapter 8). It is named in the past tense, can have any
// number of handlers, and a handler that fails does not undo the event or bother the sender.
type Event interface{ isEvent() }

type Allocated struct {
	OrderID  string
	SKU      string
	Qty      int
	BatchRef string
}

// Deallocated means a line lost its batch because the batch shrank.
type Deallocated struct {
	OrderID string
	SKU     string
	Qty     int
}

type OutOfStock struct{ SKU string }

func (Allocated) isEvent()   {}
func (Deallocated) isEvent() {}
func (OutOfStock) isEvent()  {}
