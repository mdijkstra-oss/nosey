package events

// NewWithStore is the test seam: the recorder on a fake store.
func NewWithStore(store Store, sensitivePaths []string) (*Recorder, error) {
	return newRecorder(store, sensitivePaths)
}
