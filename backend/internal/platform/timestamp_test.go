package platform_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

func TestTimestampRoundTripsMilliseconds(t *testing.T) {
	// 📦 Given a wire time with milliseconds
	in := []byte(`"2026-12-03T12:00:05.120Z"`)

	// ⚡ When it is decoded and encoded again
	var ts platform.Timestamp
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
			var ts platform.Timestamp

			// ⚡ When it is decoded
			err := json.Unmarshal([]byte(in), &ts)

			// ✅ Then decoding fails
			if err == nil {
				t.Errorf("accepted %s", in)
			}
		})
	}
}

func TestBackoffDoublesToTheCap(t *testing.T) {
	// 📦 Given the start-up backoff
	b := platform.DefaultBackoff
	want := []time.Duration{1, 2, 4, 8, 10, 10}

	// ⚡ When six delays are taken
	var got []time.Duration
	var d time.Duration
	for range 6 {
		d = b.Next(d)
		got = append(got, d)
	}

	// ✅ Then they are 1, 2, 4, 8, 10 and 10 seconds
	for i := range want {
		if got[i] != want[i]*time.Second {
			t.Errorf("delay %d = %v, want %v", i, got[i], want[i]*time.Second)
		}
	}
}
