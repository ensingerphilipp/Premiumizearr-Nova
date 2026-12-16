package premiumizeme

import (
	"encoding/json"
	"testing"
)

// TestRemainingFairUsePoints pins the balance arithmetic the download
// reserve (MinFairUsePoints) relies on: the unused share of the 1000 regular
// points plus booster points, clamped for out-of-range limit_used values,
// and "unknown" (not zero) when limit_used is missing.
func TestRemainingFairUsePoints(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantPts   float64
		wantKnown bool
	}{
		{name: "fresh balance", body: `{"status":"success","limit_used":0,"booster_points":0}`, wantPts: 1000, wantKnown: true},
		{name: "quarter used", body: `{"status":"success","limit_used":0.25,"booster_points":0}`, wantPts: 750, wantKnown: true},
		{name: "regular used up, booster left", body: `{"status":"success","limit_used":1,"booster_points":50}`, wantPts: 50, wantKnown: true},
		{name: "regular and booster add up", body: `{"status":"success","limit_used":0.9,"booster_points":120}`, wantPts: 220, wantKnown: true},
		{name: "limit_used above 1 is clamped", body: `{"status":"success","limit_used":1.2,"booster_points":0}`, wantPts: 0, wantKnown: true},
		{name: "negative limit_used is clamped", body: `{"status":"success","limit_used":-0.5,"booster_points":0}`, wantPts: 1000, wantKnown: true},
		{name: "negative booster is ignored", body: `{"status":"success","limit_used":0.5,"booster_points":-10}`, wantPts: 500, wantKnown: true},
		{name: "booster missing", body: `{"status":"success","limit_used":0.5}`, wantPts: 500, wantKnown: true},
		{name: "limit_used missing is unknown", body: `{"status":"success","booster_points":80}`, wantPts: 0, wantKnown: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var info AccountInfoResponse
			if err := json.Unmarshal([]byte(test.body), &info); err != nil {
				t.Fatalf("unmarshal %s: %v", test.body, err)
			}
			got, known := info.RemainingFairUsePoints()
			if known != test.wantKnown {
				t.Fatalf("known = %v, want %v", known, test.wantKnown)
			}
			// The inputs are exact in binary floating point except 0.9;
			// allow a tiny tolerance for it.
			if diff := got - test.wantPts; diff > 1e-9 || diff < -1e-9 {
				t.Fatalf("points = %v, want %v", got, test.wantPts)
			}
		})
	}
}
