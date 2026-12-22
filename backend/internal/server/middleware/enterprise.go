package middleware

import "strings"

// Account authority comes from the database on each JWT request. The browser's
// navigation preferences never grant access to personal-only features.
func EnterprisePanelPathAllowed(path string) bool {
	// Only the lucky-box endpoints handle campaign-specific eligibility.
	switch path {
	case "/api/v1/activities/box/entry", "/api/v1/activities/box/bootstrap", "/api/v1/activities/box/draws", "/api/v1/activities/box/draws/recover":
		return true
	}
	for _, prefix := range []string{"/api/v1/redeem", "/api/v1/subscriptions", "/api/v1/group-buy", "/api/v1/activities", "/api/v1/user/aff", "/api/v1/promo", "/api/v1/payment/plans", "/api/v1/payment/coupons"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return false
		}
	}
	return true
}
