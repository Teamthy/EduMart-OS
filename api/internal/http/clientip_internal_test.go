package http

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	const edge = "CF-Connecting-IP"
	for name, tc := range map[string]struct {
		from    addressSource
		headers map[string]string
		want    string
	}{
		"nothing trusted":                  {addressSource{}, map[string]string{"X-Forwarded-For": "1.1.1.1", edge: "2.2.2.2"}, "192.0.2.1"},
		"the proxy's own entry":            {addressSource{trustProxy: true}, map[string]string{"X-Forwarded-For": "6.6.6.6, 1.1.1.1"}, "1.1.1.1"},
		"the edge's header wins":           {addressSource{trustProxy: true, header: edge}, map[string]string{"X-Forwarded-For": "6.6.6.6, 10.0.0.1", edge: "2.2.2.2"}, "2.2.2.2"},
		"the edge's header is missing":     {addressSource{trustProxy: true, header: edge}, map[string]string{"X-Forwarded-For": "1.1.1.1"}, "1.1.1.1"},
		"the edge's header is not address": {addressSource{header: edge}, map[string]string{edge: "me"}, "192.0.2.1"},
		"IPv6":                             {addressSource{header: edge}, map[string]string{edge: "2001:DB8::1"}, "2001:db8::1"},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			if got := clientIP(r, tc.from); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}
