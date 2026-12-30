// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"strconv"
	"strings"
)

// bundleRange compacts the selected chapters into the range text a bundle is
// named after ("1-3,5,7.5"). numbers are the listed releases' numbers, sorted.
// A listed number with no release selected breaks a run; one not listed doesn't.
func bundleRange(numbers []float64, selected []bool) string {
	var parts []string
	var begin, end float64
	open := false
	flush := func() {
		if open {
			parts = append(parts, formatRun(begin, end))
			open = false
		}
	}
	for i := 0; i < len(numbers); {
		n, in := numbers[i], false
		for ; i < len(numbers) && numbers[i] == n; i++ {
			in = in || selected[i]
		}
		if !in {
			flush()
			continue
		}
		if !open {
			begin, open = n, true
		}
		end = n
	}
	flush()

	return strings.Join(parts, ",")
}

func formatRun(begin, end float64) string {
	if begin == end {
		return formatNumber(begin)
	}
	return formatNumber(begin) + "-" + formatNumber(end)
}

func formatNumber(n float64) string {
	return strconv.FormatFloat(n, 'f', -1, 64)
}
