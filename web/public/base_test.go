package public_test

import (
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/mailroom/v26/web"
	"github.com/stretchr/testify/assert"
)

func TestDocs(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	testsuite.RunWebTests(t, rt, "testdata/docs.json")
}

func TestMetrics(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	promToken := "2d26a50841ff48237238bbdd021150f6a33a4196"
	rt.DB.MustExec(`UPDATE orgs_org SET prometheus_token = $1 WHERE id = $2`, promToken, testdb.Org1.ID)

	wg := &sync.WaitGroup{}
	server := web.NewServer(ctx, rt, wg)
	server.Start()

	// wait for the server to start
	time.Sleep(time.Second)
	defer server.Stop()

	tcs := []struct {
		Label    string
		URL      string
		Username string
		Password string
		Response string
		Contains []string
	}{
		{
			Label:    "no auth provided",
			URL:      fmt.Sprintf("http://localhost:%d/mr/org/%s/metrics", rt.Config.InternetPort, testdb.Org1.UUID),
			Username: "",
			Password: "",
			Response: `{"error": "invalid authentication"}`,
		},
		{
			Label:    "invalid password (token)",
			URL:      fmt.Sprintf("http://localhost:%d/mr/org/%s/metrics", rt.Config.InternetPort, testdb.Org1.UUID),
			Username: "metrics",
			Password: "invalid",
			Response: `{"error": "invalid authentication"}`,
		},
		{
			Label:    "invalid username (always metrics)",
			URL:      fmt.Sprintf("http://localhost:%d/mr/org/%s/metrics", rt.Config.InternetPort, testdb.Org1.UUID),
			Username: "invalid",
			Password: promToken,
			Response: `{"error": "invalid authentication"}`,
		},
		{
			Label:    "valid token but wrong org",
			URL:      fmt.Sprintf("http://localhost:%d/mr/org/%s/metrics", rt.Config.InternetPort, testdb.Org2.UUID),
			Username: "metrics",
			Password: promToken,
			Response: `{"error": "invalid authentication"}`,
		},
		{
			Label:    "empty password for org without a token",
			URL:      fmt.Sprintf("http://localhost:%d/mr/org/%s/metrics", rt.Config.InternetPort, testdb.Org2.UUID),
			Username: "metrics",
			Password: "",
			Response: `{"error": "invalid authentication"}`,
		},
		{
			Label:    "valid auth",
			URL:      fmt.Sprintf("http://localhost:%d/mr/org/%s/metrics", rt.Config.InternetPort, testdb.Org1.UUID),
			Username: "metrics",
			Password: promToken,
			Contains: []string{
				`rapidpro_group_contact_count{group_name="Active",group_uuid="b97f69f7-5edf-45c7-9fda-d37066eae91d",group_type="system",org="TextIt"} 124`,
				`rapidpro_group_contact_count{group_name="Doctors",group_uuid="c153e265-f7c9-4539-9dbc-9b358714b638",group_type="user",org="TextIt"} 121`,
				`# HELP rapidpro_channel_msg_count no longer supported and always 0`,
				`rapidpro_channel_msg_count{channel_name="Twilio",channel_uuid="74729f45-7f29-4868-9dc4-90e491e3c7d8",channel_type="T",msg_direction="in",msg_type="message",org="TextIt"} 0`,
				`rapidpro_channel_msg_count{channel_name="Twilio",channel_uuid="74729f45-7f29-4868-9dc4-90e491e3c7d8",channel_type="T",msg_direction="out",msg_type="voice",org="TextIt"} 0`,
				`rapidpro_channel_msg_count{channel_name="Vonage",channel_uuid="19012bfd-3ce3-4cae-9bb9-76cf92c73d49",channel_type="NX",msg_direction="out",msg_type="message",org="TextIt"} 0`,
			},
		},
	}

	for _, tc := range tcs {
		req, _ := http.NewRequest(http.MethodGet, tc.URL, nil)
		req.SetBasicAuth(tc.Username, tc.Password)
		resp, err := http.DefaultClient.Do(req)
		assert.NoError(t, err, "%s: received error", tc.Label)

		body, _ := io.ReadAll(resp.Body)

		if tc.Response != "" {
			assert.Equal(t, tc.Response, string(body), "%s: response mismatch", tc.Label)
		}
		for _, contains := range tc.Contains {
			assert.Contains(t, string(body), contains, "%s: does not contain: %s", tc.Label, contains)
		}
	}
}
