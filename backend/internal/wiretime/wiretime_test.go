package wiretime_test

import (
	"encoding/json"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

func TestTimestampRoundTripsMilliseconds(t *testing.T) {
	// 📦 Given a wire time with milliseconds
	in := []byte(`"2026-12-03T12:00:05.120Z"`)

	// ⚡ When it is decoded and encoded again
	var ts wiretime.Timestamp
	errDecode := json.Unmarshal(in, &ts)
	out, errEncode := json.Marshal(ts)

	// ✅ Then the bytes are unchanged
	if errDecode != nil || errEncode != nil {
		t.Fatalf("decode %v, encode %v", errDecode, errEncode)
	}
	if string(out) != string(in) {
		t.Errorf("got %s, want %s", out, in)
	}
}

func TestTimestampRejectsOtherLayouts(t *testing.T) {
	for _, in := range []string{`"2026-12-03T12:00:05Z"`, `"2026-12-03T12:00:05.120+01:00"`, `1733227205`} {
		t.Run(in, func(t *testing.T) {
			// 📦 Given a time that is not RFC 3339 UTC with milliseconds
			var ts wiretime.Timestamp

			// ⚡ When it is decoded
			err := json.Unmarshal([]byte(in), &ts)

			// ✅ Then decoding fails
			if err == nil {
				t.Errorf("accepted %s", in)
			}
		})
	}
}
