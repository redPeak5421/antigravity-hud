package telemetry

import (
	"encoding/json"
	"testing"
)

func TestVelocityUsesFollowingStepAcrossRefresh(t *testing.T) {
	var st tsState
	parseTranscriptLines(&st, []byte(`{"type":"SYSTEM_MESSAGE","created_at":"2026-12-24T07:27:37Z"}
{"type":"PLANNER_RESPONSE","created_at":"2026-12-24T07:27:37Z","output_tokens":1271}
`), false)
	if st.S.TokPerSec != 0 {
		t.Fatalf("no end timestamp yet, got %v", st.S.TokPerSec)
	}

	data, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var resumed tsState
	if err := json.Unmarshal(data, &resumed); err != nil {
		t.Fatal(err)
	}
	parseTranscriptLines(&resumed, []byte(`{"step_index":2,"type":"GENERIC","status":"DONE","created_at":"2026-12-24T07:27:43Z","content":"ok"}
`), true)
	if resumed.S.TokPerSec != 211.8 {
		t.Fatalf("expected 1271 tokens over 6 seconds, got %v", resumed.S.TokPerSec)
	}
	parseTranscriptLines(&resumed, []byte(`{"type":"PLANNER_RESPONSE","created_at":"2026-12-24T07:27:45Z","output_tokens":524}
{"type":"GENERIC","created_at":"2026-12-24T07:27:50Z"}
`), true)
	if resumed.S.TokPerSec != 142.3 {
		t.Fatalf("unexpected smoothed rate %v", resumed.S.TokPerSec)
	}
}

func TestVelocityRejectsUnknownDurationAndUserIdle(t *testing.T) {
	var st tsState
	parseTranscriptLines(&st, []byte(`{"type":"PLANNER_RESPONSE","created_at":"2026-12-24T07:27:45Z","output_tokens":524}
{"type":"GENERIC","created_at":"2026-12-24T07:27:45Z"}
{"type":"PLANNER_RESPONSE","created_at":"2026-12-24T07:27:50Z","output_tokens":508}
{"type":"USER_INPUT","created_at":"2026-12-24T07:28:00Z"}
{"type":"GENERIC","created_at":"2026-12-24T07:28:01Z"}
`), false)
	if st.S.TokPerSec != 0 {
		t.Fatalf("unmeasured output contributed %v", st.S.TokPerSec)
	}
}
