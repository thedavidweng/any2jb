package transport

import "testing"

func TestBootstrapPlanNormalizesRepeatedCarriageReturns(t *testing.T) {
	for _, text := range []string{"\r\n", "\r\r\n"} {
		plan, total, err := bootstrapPlan(text)
		if err != nil {
			t.Fatalf("bootstrapPlan(%q): %v", text, err)
		}
		if total != 1 || len(plan) != 1 || len(plan[0]) != 1 || plan[0][0] != [8]byte{0, 0, 40} {
			t.Fatalf("bootstrapPlan(%q) = %v, %d", text, plan, total)
		}
	}
	if _, _, err := bootstrapPlan("\r\r\r\n"); err == nil {
		t.Fatal("bootstrapPlan accepted a bare carriage return")
	}
}
