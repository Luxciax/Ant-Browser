package proxy

import (
	"net/http"
	"testing"
	"time"
)

func TestProxyHTTPClientDisablesKeepAlives(t *testing.T) {
	c1, err := buildHTTPProxyClient("http://127.0.0.1:8080", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	tr1, ok := c1.Transport.(*http.Transport)
	if !ok || !tr1.DisableKeepAlives || tr1.IdleConnTimeout <= 0 {
		t.Fatalf("expected DisableKeepAlives=true and finite IdleConnTimeout on HTTP proxy client, got %+v", tr1)
	}

	c2, err := buildSocks5HTTPClient("127.0.0.1:1080", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	tr2, ok := c2.Transport.(*http.Transport)
	if !ok || !tr2.DisableKeepAlives || tr2.IdleConnTimeout <= 0 {
		t.Fatalf("expected DisableKeepAlives=true and finite IdleConnTimeout on SOCKS5 client, got %+v", tr2)
	}
}
