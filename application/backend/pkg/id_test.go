package pkg

import (
	"sync"
	"testing"
)

func TestConcurrentIDsRemainUnique(t *testing.T) {
	const n = 2000
	var wg sync.WaitGroup
	values := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); values <- GenerateID() }()
	}
	wg.Wait()
	close(values)
	seen := map[string]bool{}
	for value := range values {
		if len(value) != 19 || seen[value] {
			t.Fatal("invalid or duplicate ID", value)
		}
		seen[value] = true
	}
	if len(seen) != n {
		t.Fatal("ID lost")
	}
}
