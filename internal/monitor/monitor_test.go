package monitor

import (
	"testing"
	"time"
)

func TestLeakFit(t *testing.T) {
	now := time.Now()
	var h []sample
	for i := 0; i < 20; i++ { // +100 MB/h, steady
		h = append(h, sample{now.Add(time.Duration(i) * 3 * time.Minute), 200 + float64(i)*5})
	}
	s, r2, ok := leakFit(h, time.Hour)
	if !ok || s < 95 || s > 105 || r2 < 0.99 {
		t.Fatalf("leak not detected: %v %v %v", s, r2, ok)
	}
	var flat []sample
	for i := 0; i < 20; i++ {
		flat = append(flat, sample{now.Add(time.Duration(i) * 3 * time.Minute), 300 + float64(i%3)})
	}
	if _, _, ok := leakFit(flat, time.Hour); ok {
		t.Fatal("flat usage flagged")
	}
}
