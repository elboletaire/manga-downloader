// Copyright (C) 2026 Òscar Casajuana Alonso

package http

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUseHTTP1(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, r.Proto)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()

	h2, h1 := transport, http1Transport
	t.Cleanup(func() { transport, http1Transport = h2, h1; http1Hosts.Clear() })
	transport, http1Transport = newTransport(), newHTTP1Transport()
	roots := server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	http1Transport.TLSClientConfig = &tls.Config{RootCAs: roots}

	get := func() string {
		body, err := Get(RequestParams{URL: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		defer body.Close()
		data, _ := io.ReadAll(body)
		return string(data)
	}
	if got := get(); got != "HTTP/2.0" {
		t.Errorf("before: %s, want HTTP/2.0", got)
	}
	UseHTTP1("https://other.example/page.jpg")
	if got := get(); got != "HTTP/2.0" {
		t.Errorf("another host's switch: %s, want HTTP/2.0", got)
	}
	UseHTTP1(server.URL + "/001.jpg")
	if got := get(); got != "HTTP/1.1" {
		t.Errorf("after: %s, want HTTP/1.1", got)
	}
}
