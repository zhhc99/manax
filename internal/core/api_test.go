package core

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type reply string

func (body reply) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
}

func TestDelayRequiresMeasurement(t *testing.T) {
	c := NewClient("http://localhost", "")
	c.providers = map[string]string{}
	for _, body := range []reply{"", "{}", "null", `{"delay":-1}`, `{"delay":null}`} {
		c.http.Transport = body
		if _, err := c.Delay("US1", 5000, ""); err == nil {
			t.Errorf("accepted %q as a healthy node", body)
		}
	}
	c.http.Transport = reply(`{"delay":10}`)
	if got, err := c.Delay("US1", 5000, ""); got != 10 || err != nil {
		t.Fatalf("got %d, %v", got, err)
	}
}
