package viva

import (
	"reflect"
	"testing"
)

func TestPostedApplicationWorkIsQueuedAndOrdered(t *testing.T) {
	a, _ := serviceAdapter()
	var order []int
	a.Post(nil)
	a.Post(func() { order = append(order, 1); a.Post(func() { order = append(order, 3) }) })
	a.Post(func() { order = append(order, 2) })
	if len(order) != 0 {
		t.Fatal("Post executed synchronously")
	}
	pump(t, a)
	pump(t, a)
	if !reflect.DeepEqual(order, []int{1, 2, 3}) {
		t.Fatal(order)
	}
	a.Post(func() { t.Fatal("work ran after application closed") })
	a.closed = true
	pump(t, a)
}
