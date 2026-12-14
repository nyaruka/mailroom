package models_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/envs"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/utils"
	"github.com/nyaruka/mailroom/v26/core/goflow"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadOrg(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	tz, _ := time.LoadLocation("America/Los_Angeles")

	rt.DB.MustExec("UPDATE channels_channel SET country = 'FR' WHERE id = $1;", testdb.FacebookChannel.ID)
	rt.DB.MustExec("UPDATE channels_channel SET country = 'US' WHERE id IN ($1,$2);", testdb.TwilioChannel.ID, testdb.VonageChannel.ID)

	rt.DB.MustExec(`UPDATE orgs_org SET flow_languages = '{"fra", "eng"}' WHERE id = $1`, testdb.Org1.ID)
	rt.DB.MustExec(`UPDATE orgs_org SET flow_smtp = 'smtp://foo:bar' WHERE id = $1`, testdb.Org1.ID)
	rt.DB.MustExec(`UPDATE orgs_org SET features = '{"unrestricted_webhooks"}' WHERE id = $1`, testdb.Org1.ID)
	rt.DB.MustExec(`UPDATE orgs_org SET limits = '{"contacts": 1000}' WHERE id = $1`, testdb.Org1.ID)
	rt.DB.MustExec(`UPDATE orgs_org SET max_ticket_idle_days = 14 WHERE id = $1`, testdb.Org1.ID)
	rt.DB.MustExec(`UPDATE orgs_org SET limits = '{"groups": 250}' WHERE id = $1`, testdb.Org2.ID)
	testdb.Org2.SetStatus(t, rt, models.OrgStatusSuspended)
	rt.DB.MustExec(`UPDATE orgs_org SET flow_languages = '{}' WHERE id = $1`, testdb.Org2.ID)
	rt.DB.MustExec(`UPDATE orgs_org SET date_format = 'M' WHERE id = $1`, testdb.Org2.ID)

	org, err := models.LoadOrg(ctx, rt.Config, rt.DB.DB, testdb.Org1.ID)
	assert.NoError(t, err)

	assert.Equal(t, models.OrgID(1), org.ID())
	assert.Equal(t, models.OrgStatusActive, org.Status())
	assert.False(t, org.IsSuspended())
	assert.True(t, org.HasFeature(models.FeatureUnrestrictedWebhooks))
	assert.False(t, org.HasFeature("teams"))
	assert.Equal(t, "smtp://foo:bar", org.FlowSMTP())
	assert.Equal(t, 1000, org.ContactLimit())
	assert.Equal(t, 14, org.MaxTicketIdleDays())
	assert.Equal(t, envs.DateFormatDayMonthYear, org.Environment().DateFormat())
	assert.Equal(t, envs.TimeFormatHourMinute, org.Environment().TimeFormat())
	assert.Equal(t, envs.RedactionPolicyNone, org.Environment().RedactionPolicy())
	assert.Equal(t, [4]uint32{0xA3B1C, 0xD2E3F, 0x1A2B3, 0xC0FFEE}, org.Environment().ObfuscationKey())
	assert.Equal(t, "US", string(org.Environment().DefaultCountry()))
	assert.Equal(t, tz, org.Environment().Timezone())
	assert.Equal(t, []i18n.Language{"fra", "eng"}, org.Environment().AllowedLanguages())
	assert.Equal(t, i18n.Language("fra"), org.Environment().DefaultLanguage())
	assert.Equal(t, i18n.Locale("fra-US"), org.Environment().DefaultLocale())

	org, err = models.LoadOrg(ctx, rt.Config, rt.DB.DB, testdb.Org2.ID)
	assert.NoError(t, err)
	assert.Equal(t, models.OrgStatusSuspended, org.Status())
	assert.True(t, org.IsSuspended())
	assert.False(t, org.HasFeature(models.FeatureUnrestrictedWebhooks))
	assert.Equal(t, "", org.FlowSMTP())
	assert.Equal(t, models.NoLimit, org.ContactLimit()) // limits set but no contacts key
	assert.Equal(t, 30, org.MaxTicketIdleDays())
	assert.Equal(t, envs.DateFormatMonthDayYear, org.Environment().DateFormat())
	assert.Equal(t, []i18n.Language{}, org.Environment().AllowedLanguages())
	assert.Equal(t, i18n.NilLanguage, org.Environment().DefaultLanguage())
	assert.Equal(t, i18n.NilLocale, org.Environment().DefaultLocale())
	assert.Equal(t, [4]uint32{0xA3B1C, 0xD2E3F, 0x1A2B3, 0xC0FFEE}, org.Environment().ObfuscationKey())

	_, err = models.LoadOrg(ctx, rt.Config, rt.DB.DB, 99)
	assert.EqualError(t, err, "no org with id: 99")
}

func TestGetOrgIDFromUUID(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	// mark org 2 deleted
	rt.DB.MustExec(`UPDATE orgs_org SET deleted_on = NOW() WHERE id = $1`, testdb.Org2.ID)

	orgID, err := models.GetOrgIDFromUUID(ctx, rt.DB.DB, models.OrgUUID(testdb.Org1.UUID))
	require.NoError(t, err)
	assert.Equal(t, testdb.Org1.ID, orgID)

	orgID2, err := models.GetOrgIDFromUUID(ctx, rt.DB.DB, models.OrgUUID(testdb.Org2.UUID))
	require.NoError(t, err)
	assert.Equal(t, orgID2, models.NilOrgID)

}

func TestEmailService(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	rt.Config.SMTPServer = `smtp://foo:bar@example.com?from=foo%40example.com`

	// make org 2 a child of org 1
	rt.DB.MustExec(`UPDATE orgs_org SET parent_id = $2 WHERE id = $1`, testdb.Org2.ID, testdb.Org1.ID)

	loadOrgs := func() (*models.Org, *models.Org) {
		models.FlushCache()
		org1, err := models.LoadOrg(ctx, rt.Config, rt.DB.DB, testdb.Org1.ID)
		require.NoError(t, err)
		org2, err := models.LoadOrg(ctx, rt.Config, rt.DB.DB, testdb.Org2.ID)
		require.NoError(t, err)
		return org1, org2
	}

	assertSMTP := func(org *models.Org, expectedURL string, expectedShared bool) {
		t.Helper()

		smtpURL, shared, err := org.EmailSMTP(ctx, rt)
		assert.NoError(t, err)
		assert.Equal(t, expectedURL, smtpURL)
		assert.Equal(t, expectedShared, shared)

		for _, simulated := range []bool{false, true} {
			svc, err := org.EmailService(ctx, rt, nil, simulated)
			if expectedURL == "" {
				assert.Equal(t, models.ErrNoEmailConfig, err)
				assert.Nil(t, svc)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, svc)
			}
		}
	}

	// orgs without their own configuration can't use the shared one by default
	org1, org2 := loadOrgs()
	assertSMTP(org1, "", false)
	assertSMTP(org2, "", false)

	// unless granted the feature, which children don't inherit
	rt.DB.MustExec(`UPDATE orgs_org SET features = '{"shared_email"}' WHERE id = $1`, testdb.Org1.ID)

	org1, org2 = loadOrgs()
	assertSMTP(org1, `smtp://foo:bar@example.com?from=foo%40example.com`, true)
	assertSMTP(org2, "", false)

	// but not if there's no shared configuration
	rt.Config.SMTPServer = ""
	assertSMTP(org1, "", false)
	rt.Config.SMTPServer = `smtp://foo:bar@example.com?from=foo%40example.com`

	// a child can be granted the feature itself, with or without its parent having it
	rt.DB.MustExec(`UPDATE orgs_org SET features = '{"shared_email"}' WHERE id = $1`, testdb.Org2.ID)

	org1, org2 = loadOrgs()
	assertSMTP(org1, `smtp://foo:bar@example.com?from=foo%40example.com`, true)
	assertSMTP(org2, `smtp://foo:bar@example.com?from=foo%40example.com`, true)

	rt.DB.MustExec(`UPDATE orgs_org SET features = '{}' WHERE id = $1`, testdb.Org1.ID)

	org1, org2 = loadOrgs()
	assertSMTP(org1, "", false)
	assertSMTP(org2, `smtp://foo:bar@example.com?from=foo%40example.com`, true)

	// a suspended workspace can't send email, whatever its configuration
	testdb.Org1.SetStatus(t, rt, models.OrgStatusSuspended)

	org1, _ = loadOrgs()
	for _, simulated := range []bool{false, true} {
		svc, err := org1.EmailService(ctx, rt, nil, simulated)
		assert.Equal(t, models.ErrOrgSuspended, err)
		assert.Nil(t, svc)
	}

	testdb.Org1.SetStatus(t, rt, models.OrgStatusActive)

	// a malformed configuration errors in simulated sessions too
	rt.DB.MustExec(`UPDATE orgs_org SET flow_smtp = 'xyz://zed' WHERE id = $1`, testdb.Org1.ID)

	org1, _ = loadOrgs()
	for _, simulated := range []bool{false, true} {
		_, err := org1.EmailService(ctx, rt, nil, simulated)
		assert.EqualError(t, err, "connection URL must use SMTP scheme")
	}

	// an org's own configuration is used ahead of the shared one, and children inherit it
	rt.DB.MustExec(`UPDATE orgs_org SET flow_smtp = 'smtp://zed:123@flows.com?from=foo%40flows.com' WHERE id = $1`, testdb.Org1.ID)

	org1, org2 = loadOrgs()
	assertSMTP(org1, `smtp://zed:123@flows.com?from=foo%40flows.com`, false)
	assertSMTP(org2, `smtp://zed:123@flows.com?from=foo%40flows.com`, false)
}

func TestWebhookServiceFactory(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	rt.Config.WebhooksBlockedDomains = []string{"blocked.com"}

	blocked, _ := url.Parse("https://blocked.com/foo")
	blockedSub, _ := url.Parse("https://api.blocked.com/foo")
	allowed, _ := url.Parse("https://example.com/foo")

	webhookService := func(oa *models.OrgAssets) flows.WebhookService {
		svc, err := goflow.Engine(rt).Services().Webhook(oa.SessionAssets())
		require.NoError(t, err)
		return svc
	}

	// calls the given URL with the given service - the request's context is already cancelled so that an allowed call
	// never reaches the network
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	call := func(svc flows.WebhookService, u *url.URL) error {
		req, err := http.NewRequestWithContext(cancelled, "GET", u.String(), nil)
		require.NoError(t, err)
		_, err = svc.Call(req)
		return err
	}

	// a refused call is the only one which returns a service error
	assertBlocked := func(svc flows.WebhookService, u *url.URL) {
		var se *flows.ServiceError
		if assert.ErrorAs(t, call(svc, u), &se, "expected call to %s to be refused", u) {
			assert.Equal(t, events.ErrorCodeURLBlocked, se.Code)
		}
	}
	assertAllowed := func(svc flows.WebhookService, u *url.URL) {
		var se *flows.ServiceError
		assert.False(t, errors.As(call(svc, u), &se), "expected call to %s not to be refused", u)
	}

	// by default an org can't call the blocked domains
	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	svc := webhookService(oa)
	assertBlocked(svc, blocked)
	assertBlocked(svc, blockedSub)
	assertAllowed(svc, allowed)

	// but an org with the feature can
	rt.DB.MustExec(`UPDATE orgs_org SET features = '{"unrestricted_webhooks"}' WHERE id = $1`, testdb.Org1.ID)
	models.FlushCache()

	oa, err = models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	svc = webhookService(oa)
	assertAllowed(svc, blocked)
	assertAllowed(svc, blockedSub)
	assertAllowed(svc, allowed)

	// which doesn't affect other orgs
	oa, err = models.GetOrgAssets(ctx, rt, testdb.Org2.ID)
	require.NoError(t, err)

	assertBlocked(webhookService(oa), blocked)
}

func TestStoreAttachment(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	image, err := os.Open("testdata/test.jpg")
	require.NoError(t, err)

	org, err := models.LoadOrg(ctx, rt.Config, rt.DB.DB, testdb.Org1.ID)
	assert.NoError(t, err)

	attachment, err := org.StoreAttachment(context.Background(), rt, "668383ba-387c-49bc-b164-1213ac0ea7aa.jpg", "image/jpeg", image)
	require.NoError(t, err)

	expectedURL := fmt.Sprintf("http://s3:8333/%s/attachments/1/6683/83ba/668383ba-387c-49bc-b164-1213ac0ea7aa.jpg", rt.Config.S3AttachmentsBucket)
	assert.Equal(t, utils.Attachment("image/jpeg:"+expectedURL), attachment)

	// err trying to read from same reader again
	_, err = org.StoreAttachment(context.Background(), rt, "668383ba-387c-49bc-b164-1213ac0ea7aa.jpg", "image/jpeg", image)
	assert.EqualError(t, err, "unable to read attachment content: read testdata/test.jpg: file already closed")
}

func TestGetOutboxCounts(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	rt.DB.MustExec(`INSERT INTO orgs_itemcount(org_id, scope, count, is_squashed) VALUES ($1, 'msgs:folder:O', -1, FALSE)`, testdb.Org1.ID)
	rt.DB.MustExec(`INSERT INTO orgs_itemcount(org_id, scope, count, is_squashed) VALUES ($1, 'msgs:folder:O', 2, FALSE)`, testdb.Org1.ID)
	rt.DB.MustExec(`INSERT INTO orgs_itemcount(org_id, scope, count, is_squashed) VALUES ($1, 'msgs:folder:O', 3, FALSE)`, testdb.Org1.ID)
	rt.DB.MustExec(`INSERT INTO orgs_itemcount(org_id, scope, count, is_squashed) VALUES ($1, 'msgs:folder:S', 3, FALSE)`, testdb.Org1.ID)
	rt.DB.MustExec(`INSERT INTO orgs_itemcount(org_id, scope, count, is_squashed) VALUES ($1, 'msgs:folder:O', 2, FALSE)`, testdb.Org2.ID)

	counts, err := models.GetOutboxCounts(ctx, rt.DB.DB, []models.OrgID{testdb.Org1.ID, testdb.Org2.ID, 3})
	assert.NoError(t, err)
	assert.Equal(t, map[models.OrgID]int{testdb.Org1.ID: 4, testdb.Org2.ID: 2}, counts)
}
