package events

// NewWithStore is the test seam: the recorder on a fake store.
func NewWithStore(store Store) *Recorder {
	return newRecorder(store)
}
