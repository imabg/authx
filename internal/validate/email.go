package validate

import (
	netmail "net/mail"
	"strings"
)

// LooksLikeEmail reports whether s is a normalized, plausible email address.
func LooksLikeEmail(email string) bool {
	email = strings.TrimSpace(email)
	if email == "" {
		return false
	}
	addr, err := netmail.ParseAddress(email)
	if err != nil {
		return false
	}
	if !strings.EqualFold(addr.Address, email) {
		return false
	}
	local, domain, ok := strings.CutLast(addr.Address, "@")
	if !ok || local == "" || domain == "" {
		return false
	}
	if strings.ContainsAny(local, " \t\r\n") {
		return false
	}
	return strings.Contains(domain, ".") && !strings.ContainsAny(domain, " \t\r\n")
}
