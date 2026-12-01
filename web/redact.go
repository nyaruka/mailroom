package web

import (
	"net/http"
	"strings"
)

const redacted = "****"

// query parameters whose values are secrets, as some callers can only authenticate with one in their URL
var secretParams = []string{"token"}

// RedactQuery returns the given raw query with the values of parameters which are secrets replaced
func RedactQuery(raw string) string {
	pairs := strings.Split(raw, "&")
	for i, pair := range pairs {
		name, _, hasValue := strings.Cut(pair, "=")
		if !hasValue {
			continue
		}
		for _, s := range secretParams {
			if strings.EqualFold(name, s) {
				pairs[i] = name + "=" + redacted
			}
		}
	}
	return strings.Join(pairs, "&")
}

// RedactURI returns the given request URI with the values of query parameters which are secrets replaced
func RedactURI(uri string) string {
	path, query, hasQuery := strings.Cut(uri, "?")
	if !hasQuery {
		return uri
	}
	return path + "?" + RedactQuery(query)
}

// LoggableRequest returns a copy of the given request that can be logged
func LoggableRequest(r *http.Request) *http.Request {
	c := r.Clone(r.Context())
	c.URL.RawQuery = RedactQuery(c.URL.RawQuery)
	c.RequestURI = RedactURI(c.RequestURI)

	// parsed copies of the same values
	c.Form, c.PostForm = nil, nil
	return c
}
