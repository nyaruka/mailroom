package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nyaruka/mailroom/v26/web"
	"github.com/stretchr/testify/assert"
)

func TestRedact(t *testing.T) {
	assert.Equal(t, "", web.RedactQuery(""))
	assert.Equal(t, "action=playback", web.RedactQuery("action=playback"))
	assert.Equal(t, "token=****&action=playback", web.RedactQuery("token=sesame&action=playback"))
	assert.Equal(t, "action=playback&Token=****", web.RedactQuery("action=playback&Token=se%2Fsame"))
	assert.Equal(t, "token&x=token", web.RedactQuery("token&x=token"))

	assert.Equal(t, "/mr/ivr/c/1234/callback", web.RedactURI("/mr/ivr/c/1234/callback"))
	assert.Equal(t, "/mr/ivr/c/1234/callback?a=1&token=****", web.RedactURI("/mr/ivr/c/1234/callback?a=1&token=sesame"))

	r := httptest.NewRequest(http.MethodGet, "https://mailroom.io/mr/ivr/c/1234/callback?token=sesame&action=playback", nil)
	r.ParseForm()

	logged := fmt.Sprintf("%+v", web.LoggableRequest(r))
	assert.NotContains(t, logged, "sesame")
	assert.Contains(t, logged, "token=****&action=playback")

	// original request is unchanged
	assert.Equal(t, "sesame", r.URL.Query().Get("token"))
	assert.Equal(t, "sesame", r.Form.Get("token"))
}
