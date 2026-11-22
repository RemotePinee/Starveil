package service

import (
	"errors"
	"testing"
)

func TestValidateCredentialsRequiresEightCharPassword(t *testing.T) {
	if err := validateCredentials("demo", "1234567"); !errors.Is(err, ErrWeakInput) {
		t.Fatalf("7 位口令应拒绝，实际 %v", err)
	}
	if err := validateCredentials("demo", "12345678"); err != nil {
		t.Fatalf("8 位口令应通过，实际 %v", err)
	}
}
