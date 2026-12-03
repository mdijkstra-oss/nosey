package nodesc

import "testing"

// A want comment cannot share the marker line without becoming its description,
// so this case is checked from the collected diagnostics instead.
func TestNoDescription(t *testing.T) {
	// 📦 Given
	x := 1

	// ⚡ When it is read
	y := x

	// ✅ Then it is one
	if y != 1 {
		t.Fatal("y")
	}
}
