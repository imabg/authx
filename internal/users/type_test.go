package users

import (
	"testing"
	"time"
)

func TestUserActive(t *testing.T) {
	var nilUser *User
	if nilUser.Active() {
		t.Fatal("nil user must not be active")
	}
	if !(&User{Status: StatusActive}).Active() {
		t.Fatal("active status should be active")
	}
	if (&User{Status: "disabled"}).Active() {
		t.Fatal("disabled user must not be active")
	}
}

func TestUserMarkVerified(t *testing.T) {
	now := time.Now()
	verified := &User{EmailVerifiedAt: &now}
	verified.MarkVerified()
	if !verified.EmailVerified {
		t.Fatal("MarkVerified should set EmailVerified when verified_at is set")
	}
	unverified := &User{}
	unverified.MarkVerified()
	if unverified.EmailVerified {
		t.Fatal("MarkVerified must not set EmailVerified without verified_at")
	}
}
