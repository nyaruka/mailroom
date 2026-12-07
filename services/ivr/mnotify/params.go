package mnotify

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// params are the parameters of a callback, keyed by name without case or underscores.
// TODO(mnotify): unconfirmed - whether callbacks carry these in their URL or in a body, so both are read
type params map[string]string

func (p params) Get(name string) string { return p[name] }

// add sets the parameters from one part of a request that weren't in an earlier part. Within a part the first
// name in order that has a value wins, so that which wins of a parameter given under two names is always the same.
func (p params) add(values map[string]string) {
	part := make(params, len(values))
	for _, name := range slices.Sorted(maps.Keys(values)) {
		key := strings.ToLower(strings.ReplaceAll(name, "_", ""))
		if part[key] == "" {
			part[key] = values[name]
		}
	}

	for key, value := range part {
		if _, set := p[key]; !set {
			p[key] = value
		}
	}
}

// queryParams gets the parameters in the URL of a callback
func queryParams(r *http.Request) params {
	query := r.URL.Query()
	values := make(map[string]string, len(query))
	for name := range query {
		values[name] = query.Get(name)
	}

	ps := make(params)
	ps.add(values)
	return ps
}

// requestParams gets the parameters of a callback, which the provider documents as being in its URL but also
// shows as a JSON body, so they're taken from the URL and then from a body as JSON or a form
func requestParams(r *http.Request) params {
	ps := queryParams(r)
	ps.add(bodyParams(r))

	// values aren't consistent in their case either
	ps[paramAction] = strings.ToLower(strings.TrimSpace(ps[paramAction]))
	return ps
}

// parsedBody is the body of a request that has been read for its parameters, and can still be read
type parsedBody struct {
	io.Reader
	values map[string]string
}

func (b *parsedBody) Close() error { return nil }

// bodyParams gets the parameters in the body of a callback, reading it only once however often they're asked for
func bodyParams(r *http.Request) map[string]string {
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	if parsed, ok := r.Body.(*parsedBody); ok {
		return parsed.values
	}

	body, _ := io.ReadAll(r.Body)
	r.Body.Close()

	parsed := &parsedBody{Reader: bytes.NewReader(body), values: parseBody(body)}
	r.Body = parsed
	return parsed.values
}

func parseBody(body []byte) map[string]string {
	values := make(map[string]string)
	if len(bytes.TrimSpace(body)) == 0 {
		return values
	}

	asJSON := make(map[string]any)
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	if err := d.Decode(&asJSON); err == nil {
		for name, value := range asJSON {
			switch typed := value.(type) {
			case string:
				values[name] = typed
			case json.Number:
				values[name] = typed.String()
			case bool:
				values[name] = strconv.FormatBool(typed)
			}
		}
		return values
	}

	// a form that is only wrong in part still gives us the rest
	form, _ := url.ParseQuery(string(body))
	for name := range form {
		values[name] = form.Get(name)
	}
	return values
}
