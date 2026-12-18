package errcode

import (
	"errors"
	"fmt"
	"testing"
)

func TestDomainSentinelsAreDistinctAndWrappable(t *testing.T) {
	sentinels := []error{
		ErrValidation,
		ErrUnauthorized,
		ErrForbidden,
		ErrNotFound,
		ErrConflict,
		ErrQuotaExceeded,
		ErrNotImplemented,
	}
	for i, a := range sentinels {
		if a == nil || a.Error() == "" {
			t.Fatalf("sentinel #%d must be non-nil and non-empty", i)
		}
		wrapped := fmt.Errorf("%w: detail %d", a, i)
		if !errors.Is(wrapped, a) {
			t.Fatalf("wrapped sentinel #%d failed errors.Is", i)
		}
		for j, b := range sentinels {
			if i != j && errors.Is(wrapped, b) {
				t.Fatalf("sentinel #%d (%v) unexpectedly matched #%d (%v)", i, a, j, b)
			}
		}
	}
}
