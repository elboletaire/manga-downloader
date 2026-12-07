// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package pagecheck

import (
	"errors"
	"testing"
)

// pages returns one page per value, so equal values are identical pages.
func pages(values ...byte) [][]byte {
	out := make([][]byte, len(values))
	for i, v := range values {
		out[i] = []byte{v}
	}
	return out
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name    string
		pages   [][]byte
		wantErr string // the exact error text; empty means it must pass
	}{
		{
			name:    "all pages identical",
			pages:   pages(7, 7, 7, 7, 7),
			wantErr: "all 5 pages are the same image, probably the host's placeholder",
		},
		{
			name:    "majority identical",
			pages:   pages(1, 1, 1, 2, 3),
			wantErr: "3 of 5 pages are the same image, probably the host's placeholder",
		},
		{
			name:    "two identical pages fail",
			pages:   pages(4, 4),
			wantErr: "all 2 pages are the same image, probably the host's placeholder",
		},
		{
			name:  "half identical passes",
			pages: pages(1, 1, 2, 3),
		},
		{
			name:  "one repeated credits page passes",
			pages: pages(1, 2, 3, 4, 5, 1),
		},
		{
			name:  "two identical pages in a short chapter pass",
			pages: pages(1, 1, 2),
		},
		{
			name:  "single page passes",
			pages: pages(1),
		},
		{
			name:  "no pages pass",
			pages: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c Counter
			for _, p := range tt.pages {
				c.AddData(p)
			}
			err := c.Err()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Err() = %v, want nil", err)
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("Err() = %v, want %q", err, tt.wantErr)
			}
			if !errors.Is(err, ErrPlaceholder) {
				t.Errorf("errors.Is(%v, ErrPlaceholder) = false, want true", err)
			}
		})
	}
}
