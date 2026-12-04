package cookies

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

func TestCookieHostOnlyTLDMaxAgeAndDeleteForURL(t *testing.T) {
	s := NewMemory()
	u, _ := url.Parse("https://app.example.com/api/v1")
	s.SetCookies(u, []*http.Cookie{
		{Name: "hostonly", Value: "1", Path: "/api"},
		{Name: "shared", Value: "2", Domain: ".example.com", Path: "/"},
		{Name: "badtld", Value: "3", Domain: "com", Path: "/"},
	})

	// Subdomain must see shared, NOT hostonly, and badtld must be rejected.
	sub, _ := url.Parse("https://sub.app.example.com/api/v1")
	gotSub := s.Cookies(sub)
	if len(gotSub) != 1 || gotSub[0].Name != "shared" {
		t.Fatalf("sub cookies = %+v, want only shared", gotSub)
	}

	// Upsert with MaxAge > 0 sets Expires.
	if err := s.Upsert(model.Cookie{Domain: "maxage.test", Name: "m", Value: "v", MaxAge: 60}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range s.List() {
		if c.Name == "m" && !c.Expires.IsZero() {
			found = true
		}
	}
	if !found {
		t.Fatal("Upsert with MaxAge > 0 did not populate Expires")
	}

	// DeleteForURL removes non-root-path and parent-domain cookies.
	if err := s.DeleteForURL(u, "hostonly"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteForURL(u, "shared"); err != nil {
		t.Fatal(err)
	}
	if len(s.Cookies(u)) != 0 {
		t.Fatalf("expected all cookies for %s deleted, got %+v", u, s.Cookies(u))
	}
}
