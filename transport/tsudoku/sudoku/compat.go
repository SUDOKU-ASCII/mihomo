package sudoku

// grow stands in for slices.Grow.
func grow(b []byte, n int) []byte {
	if n -= cap(b) - len(b); n > 0 {
		b = append(b[:cap(b)], make([]byte, n)...)[:len(b)]
	}
	return b
}

// min and max stand in for the Go 1.21 builtins.

type ordered interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr | ~float32 | ~float64
}

func min[T ordered](x T, y ...T) T {
	for _, v := range y {
		if v < x {
			x = v
		}
	}
	return x
}

func max[T ordered](x T, y ...T) T {
	for _, v := range y {
		if v > x {
			x = v
		}
	}
	return x
}
