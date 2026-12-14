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
