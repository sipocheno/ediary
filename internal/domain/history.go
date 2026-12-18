package domain

// History maintains a bounded stack of diary snapshots for Undo/Redo operations.
type History struct {
	undoStack []*Diary
	redoStack []*Diary
	maxSize   int
}

func NewHistory(maxSize int) *History {
	if maxSize <= 0 {
		maxSize = 50
	}
	return &History{maxSize: maxSize}
}

// Push records a snapshot before a mutation and clears the redo history.
func (h *History) Push(snapshot *Diary) {
	if snapshot == nil {
		return
	}
	h.undoStack = append(h.undoStack, snapshot.Clone())
	if len(h.undoStack) > h.maxSize {
		h.undoStack = h.undoStack[1:]
	}
	h.redoStack = nil
}

// Undo pops the previous snapshot and pushes current onto the redo stack.
func (h *History) Undo(current *Diary) (*Diary, bool) {
	if len(h.undoStack) == 0 {
		return nil, false
	}
	prev := h.undoStack[len(h.undoStack)-1]
	h.undoStack = h.undoStack[:len(h.undoStack)-1]
	if current != nil {
		h.redoStack = append(h.redoStack, current.Clone())
	}
	return prev, true
}

// Redo re-applies the most recently undone snapshot.
func (h *History) Redo(current *Diary) (*Diary, bool) {
	if len(h.redoStack) == 0 {
		return nil, false
	}
	next := h.redoStack[len(h.redoStack)-1]
	h.redoStack = h.redoStack[:len(h.redoStack)-1]
	if current != nil {
		h.undoStack = append(h.undoStack, current.Clone())
	}
	return next, true
}

func (h *History) UndoLen() int { return len(h.undoStack) }
func (h *History) RedoLen() int { return len(h.redoStack) }
