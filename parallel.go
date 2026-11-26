package main

import "sync"

func parallelFor(n int, fn func(lo, hi int)) {
	workers := maxWorkers()
	if n < 64 || workers <= 1 {
		fn(0, n)
		return
	}
	if workers > n {
		workers = n
	}
	per := (n + workers - 1) / workers
	var wg sync.WaitGroup
	for k := 0; k < workers; k++ {
		lo := k * per
		if lo >= n {
			break
		}
		hi := lo + per
		if hi > n {
			hi = n
		}
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			fn(lo, hi)
		}(lo, hi)
	}
	wg.Wait()
}
