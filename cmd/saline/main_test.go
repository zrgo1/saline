package main

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestInOrder(t *testing.T) {
	var running, most atomic.Int32
	square := func(n int) int {
		most.Store(max(most.Load(), running.Add(1)))
		time.Sleep(time.Duration(n%3) * time.Millisecond) // Finish out of order.
		running.Add(-1)
		return n * n
	}
	var items, want []int
	for n := range 50 {
		items, want = append(items, n), append(want, n*n)
	}
	if got := slices.Collect(inOrder(items, square)); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
	if most.Load() > maxPapers {
		t.Errorf("%d ran at once", most.Load())
	}
	for got := range inOrder(items, square) { // Stopping early must not block.
		if got == 4 {
			break
		}
	}
	if got := slices.Collect(inOrder(nil, square)); len(got) != 0 {
		t.Errorf("no items: got %v", got)
	}
}
