// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"errors"
	"net/url"
)

// errNotURL is why an entry's URL isn't a series URL
var errNotURL = errors.New("not a URL: it must start with http:// or https://")

// URLProblem returns why s isn't a series URL, nil when it is: an http or https
// address with a host. The app and the CLI both refuse an entry it fails.
func URLProblem(s string) error {
	u, err := url.Parse(s)
	if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		return nil
	}

	return errNotURL
}
