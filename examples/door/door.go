package door

// Step is the Go implementation of step in door.lean.
func Step(s State, e Event) State {
	switch v := s.V.(type) {
	case StateClosed:
		switch ev := e.V.(type) {
		case EventPull:
			return State{StateOpened{}}
		case EventLock:
			return State{StateLocked{Code: ev.Code}}
		}
	case StateOpened:
		if _, ok := e.V.(EventPush); ok {
			return State{StateClosed{}}
		}
	case StateLocked:
		if ev, ok := e.V.(EventUnlock); ok && ev.Code == v.Code {
			return State{StateClosed{}}
		}
	}
	return s
}
