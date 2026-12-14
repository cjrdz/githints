mkdir -p store api jobs
cat >store/user.go <<'GO'
package store

// User is an account.
type User struct {
	ID   int
	Name string
}

var users = map[int]User{1: {1, "ana"}}

// GetUserByID returns the user with id.
func GetUserByID(id int) (User, bool) {
	u, ok := users[id]
	return u, ok
}
GO
cat >api/profile.go <<'GO'
package api

import "example.com/app/store"

// ProfileName returns the name shown on a profile page.
func ProfileName(id int) string {
	u, ok := store.GetUserByID(id)
	if !ok {
		return "unknown"
	}
	return u.Name
}
GO
cat >jobs/digest.go <<'GO'
package jobs

import "example.com/app/store"

// Recipient returns who receives the weekly digest for id.
func Recipient(id int) (string, bool) {
	u, ok := store.GetUserByID(id)
	return u.Name, ok
}
GO
rec store/user.go "User store with GetUserByID" "Profiles and digests need user lookups"
rec api/profile.go "Profile page name from the user store" "Profile page"
rec jobs/digest.go "Digest recipient from the user store" "Weekly digest job"
commit "users, profiles and digests"
