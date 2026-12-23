package slice

import ("runtime"; "sync")

func ubcBase[T comparable](slice []T, comparator func(item T, other T) bool, numThreads int) []T {
	if numThreads <= 0 {
		numThreads = 1
	} else if numThreads > len(slice) {
		numThreads = len(slice)
	}

	maxThreads := runtime.NumCPU()
	if numThreads > maxThreads {
		numThreads = maxThreads
	}

	removeDuplicate := func(items []T, comparator func(item T, other T) bool) []T {
		var result []T
		for _, item := range items {
			seen := false
			for _, r := range result {
				if comparator(item, r) {
					seen = true
					break
				}
			}
			if !seen {
				result = append(result, item)
			}
		}
		return result
	}

	chunkSize := (len(slice) + numThreads - 1) / numThreads

	chunks := make([][]T, 0, numThreads)
	for i := 0; i < len(slice); i += chunkSize {
		end := i + chunkSize
		if end > len(slice) {
			end = len(slice)
		}
		chunks = append(chunks, slice[i:end])
	}

	resultCh := make(chan resultChunk[T], numThreads)
	var wg sync.WaitGroup

	for i, chunk := range chunks {
		wg.Add(1)
		go func(index int, chunk []T) {
			defer wg.Done()
			resultCh <- resultChunk[T]{index, removeDuplicate(chunk, comparator)}
		}(i, chunk)
	}

	go func() {
		wg.Wait()
		close(resultCh)
	}()

	results := make([][]T, len(chunks))
	for r := range resultCh {
		results[r.index] = r.data
	}

	result := []T{}
	seen := make(map[T]bool)

	for _, chunk := range results {
		for _, item := range chunk {
			if !seen[item] {
				seen[item] = true
				result = append(result, item)
			}
		}

	}

	return result
}

// merge parallelised by splitting every chunk's items over numThreads goroutines
func ubcPar[T comparable](slice []T, comparator func(item T, other T) bool, numThreads int) []T {
	if len(slice) == 0 {
		return []T{}
	}
	if numThreads <= 0 {
		numThreads = 1
	}
	if numThreads > len(slice) {
		numThreads = len(slice)
	}
	if m := runtime.NumCPU(); numThreads > m {
		numThreads = m
	}
	size := (len(slice) + numThreads - 1) / numThreads
	// unseen returns items that match nothing in previous
	filter := func(items, previous []T) []T {
		parts := make([][]T, numThreads)
		n := (len(items) + numThreads - 1) / numThreads
		var wg sync.WaitGroup
		for p := 0; p*n < len(items); p++ {
			end := (p + 1) * n
			if end > len(items) {
				end = len(items)
			}
			wg.Add(1)
			go func(p int, part []T) {
				defer wg.Done()
				for _, item := range part {
					seen := false
					for _, r := range previous {
						if comparator(item, r) {
							seen = true
							break
						}
					}
					if !seen {
						parts[p] = append(parts[p], item)
					}
				}
			}(p, items[p*n:end])
		}
		wg.Wait()
		var out []T
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	chunks := make([][]T, (len(slice)+size-1)/size)
	var wg sync.WaitGroup
	for i := range chunks {
		end := (i + 1) * size
		if end > len(slice) {
			end = len(slice)
		}
		wg.Add(1)
		go func(i int, c []T) {
			defer wg.Done()
			chunks[i] = UniqueByComparator(c, comparator)
		}(i, slice[i*size:end])
	}
	wg.Wait()
	result := []T{}
	for _, c := range chunks {
		result = append(result, filter(c, result)...)
	}
	return result
}

func ubcPrev[T comparable](slice []T, comparator func(item T, other T) bool, numThreads int) []T {
	if len(slice) == 0 {
		return []T{}
	}

	if numThreads <= 0 {
		numThreads = 1
	} else if numThreads > len(slice) {
		numThreads = len(slice)
	}

	maxThreads := runtime.NumCPU()
	if numThreads > maxThreads {
		numThreads = maxThreads
	}

	removeDuplicate := func(items []T, comparator func(item T, other T) bool) []T {
		var result []T
		for _, item := range items {
			seen := false
			for _, r := range result {
				if comparator(item, r) {
					seen = true
					break
				}
			}
			if !seen {
				result = append(result, item)
			}
		}
		return result
	}

	chunkSize := (len(slice) + numThreads - 1) / numThreads

	chunks := make([][]T, 0, numThreads)
	for i := 0; i < len(slice); i += chunkSize {
		end := i + chunkSize
		if end > len(slice) {
			end = len(slice)
		}
		chunks = append(chunks, slice[i:end])
	}

	resultCh := make(chan resultChunk[T], numThreads)
	var wg sync.WaitGroup

	for i, chunk := range chunks {
		wg.Add(1)
		go func(index int, chunk []T) {
			defer wg.Done()
			resultCh <- resultChunk[T]{index, removeDuplicate(chunk, comparator)}
		}(i, chunk)
	}

	go func() {
		wg.Wait()
		close(resultCh)
	}()

	results := make([][]T, len(chunks))
	for r := range resultCh {
		results[r.index] = r.data
	}

	result := []T{}

	for _, chunk := range results {
		// Items of one chunk are already unique, compare them with the previous chunks only.
		previous := result
		for _, item := range chunk {
			seen := false
			for _, r := range previous {
				if comparator(item, r) {
					seen = true
					break
				}
			}
			if !seen {
				result = append(result, item)
			}
		}
	}

	return result
}
