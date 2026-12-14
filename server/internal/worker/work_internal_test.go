package worker

import (
	"testing"
	"time"
)

func TestWorkReconcileInterval(t *testing.T) {
	if workReconcileInterval != 5*time.Minute {
		t.Fatalf("workReconcileInterval = %v, want 5m", workReconcileInterval)
	}
}

func TestWorkReconcileTimeoutIsShorterThanTheInterval(t *testing.T) {
	if got := NewWorkReconcile(nil).Timeout(nil); got != 4*time.Minute || got >= workReconcileInterval {
		t.Fatalf("Timeout() = %v, want 4m and shorter than %v", got, workReconcileInterval)
	}
}
