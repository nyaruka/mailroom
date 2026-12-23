package templates_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/aws/dynamo/dyntest"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/templates"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/vkutil/locks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testChannelType = models.ChannelType("TST")

// a service which returns whatever it's been told to
type testService struct {
	calls        int
	translations []*templates.Translation
	invalid      []*templates.InvalidTemplateError
	err          error
}

func (s *testService) FetchTemplates(ctx context.Context, clog *models.ChannelLog) (*templates.Fetched, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return &templates.Fetched{Translations: slices.Clone(s.translations), Invalid: slices.Clone(s.invalid)}, nil
}

func (s *testService) RedactValues(*models.Channel) []string { return nil }

var svc = &testService{}

func init() {
	templates.RegisterService(testChannelType, func(*runtime.Config, *http.Client, *models.Channel) (templates.Service, error) {
		return svc, nil
	})
}

func newTranslation(name, locale string, numVars int) *templates.Translation {
	vars := make([]*templates.Variable, numVars)
	for i := range vars {
		vars[i] = &templates.Variable{Type: "text"}
	}
	return &templates.Translation{
		Name:           name,
		Locale:         i18n.Locale(locale),
		ExternalLocale: locale,
		Status:         templates.StatusApproved,
		Components:     []*templates.Component{{Name: "body", Type: "body/text", Content: "Hi", Variables: map[string]int{}}},
		Variables:      vars,
		IsSupported:    true,
	}
}

func TestSyncChannel(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	ch := testdb.InsertChannel(t, rt, testdb.Org1, testChannelType, "Test", "1234", []string{"whatsapp"}, "SR", map[string]any{})

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshChannels)
	require.NoError(t, err)
	channel := oa.ChannelByID(ch.ID)

	assertTranslations := func(expected string) {
		t.Helper()
		assertdb.Query(t, rt.DB, `SELECT COALESCE(string_agg(t.name || ':' || tr.locale || ':' || tr.is_compatible || ':' || (t.base_translation_id = tr.id), ',' ORDER BY t.name, tr.locale), '')
			FROM templates_templatetranslation tr JOIN templates_template t ON t.id = tr.template_id WHERE tr.channel_id = $1`, ch.ID).Returns(expected)
	}
	resetModifiedOn := func() {
		rt.DB.MustExec(`UPDATE templates_template SET modified_on = '2020-01-01T00:00:00Z'`)
	}
	assertModified := func(expected string) {
		t.Helper()
		assertdb.Query(t, rt.DB, `SELECT COALESCE(string_agg(name, ',' ORDER BY name), '') FROM templates_template WHERE modified_on > '2020-01-01T00:00:00Z'`).Returns(expected)
	}

	// revive_issue already has translations on another channel, the base of which has 2 variables
	svc.translations = []*templates.Translation{
		newTranslation("revive_issue", "eng-US", 2),
		newTranslation("revive_issue", "spa", 1),
		newTranslation("welcome", "fra", 0),
		newTranslation("welcome", "eng", 1),
	}
	resetModifiedOn()

	num, err := templates.SyncChannel(ctx, rt, channel)
	assert.NoError(t, err)
	assert.Equal(t, 4, num)

	// revive_issue keeps its base and our spa translation doesn't match it, and welcome is based on the org's primary
	// language over its oldest
	assertTranslations("revive_issue:eng-US:true:false,revive_issue:spa:false:false,welcome:eng:true:true,welcome:fra:false:false")
	assertModified("revive_issue,welcome")
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM templates_template t JOIN orgs_org o ON o.id = t.org_id
		WHERE t.name = 'welcome' AND NOT t.is_system AND t.created_by_id = o.created_by_id AND t.modified_by_id = o.created_by_id`).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT sync_state->'templates'->>'failed' FROM channels_channel WHERE id = $1`, ch.ID).Returns("false")
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM channels_channel WHERE id = $1 AND (sync_state->'templates'->>'synced_on')::timestamptz > NOW() - INTERVAL '1 minute'`, ch.ID).Returns(1)

	// the sync is logged to the channel
	rt.Dynamo.Main.Flush()
	dyntest.AssertCount(t, rt.Dynamo.Main.Client(), rt.Dynamo.Main.Table(), 1)

	// syncing the same again changes nothing
	resetModifiedOn()

	num, err = templates.SyncChannel(ctx, rt, channel)
	assert.NoError(t, err)
	assert.Equal(t, 4, num)
	assertTranslations("revive_issue:eng-US:true:false,revive_issue:spa:false:false,welcome:eng:true:true,welcome:fra:false:false")
	assertModified("")

	// the base of welcome goes and our spa translation is updated to match the base of revive_issue
	svc.translations = []*templates.Translation{
		newTranslation("revive_issue", "eng-US", 2),
		newTranslation("revive_issue", "spa", 2),
		newTranslation("welcome", "fra", 0),
	}
	resetModifiedOn()

	num, err = templates.SyncChannel(ctx, rt, channel)
	assert.NoError(t, err)
	assert.Equal(t, 3, num)
	assertTranslations("revive_issue:eng-US:true:false,revive_issue:spa:true:false,welcome:fra:true:true")
	assertModified("revive_issue,welcome")

	// translations on other channels are untouched
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM templates_templatetranslation WHERE channel_id = $1`, testdb.FacebookChannel.ID).Returns(3)

	// a template that can't be parsed keeps its stored translations, as does one too long for the database, and a
	// translation whose status couldn't be fetched keeps its stored status, or is pending if new
	rt.DB.MustExec(`UPDATE templates_templatetranslation SET status = 'R' WHERE channel_id = $1 AND locale = 'spa'`, ch.ID)

	unknownStatus := newTranslation("revive_issue", "spa", 2)
	unknownStatus.Status = templates.StatusUnknown
	newUnknownStatus := newTranslation("brand_new", "eng", 0)
	newUnknownStatus.Status = templates.StatusUnknown
	tooLong := newTranslation("too_long", "eng", 0)
	tooLong.Namespace = strings.Repeat("x", 37)

	svc.translations = []*templates.Translation{newTranslation("revive_issue", "eng-US", 2), unknownStatus, newUnknownStatus, tooLong}
	svc.invalid = []*templates.InvalidTemplateError{{Name: "welcome", Err: errors.New("unrecognized language code: xx")}}
	resetModifiedOn()

	num, err = templates.SyncChannel(ctx, rt, channel)
	assert.NoError(t, err)
	assert.Equal(t, 3, num)
	assertTranslations("brand_new:eng:true:true,revive_issue:eng-US:true:false,revive_issue:spa:true:false,welcome:fra:true:true")
	assertModified("brand_new")
	assertdb.Query(t, rt.DB, `SELECT string_agg(locale || ':' || status, ',' ORDER BY locale) FROM templates_templatetranslation WHERE channel_id = $1`, ch.ID).
		Returns("eng:P,eng-US:A,fra:A,spa:R")
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM templates_template WHERE name = 'too_long'`).Returns(0)

	// both are logged as errors
	rt.Dynamo.Main.Flush()
	assert.Contains(t, channelLogErrors(t, rt), []any{
		map[string]any{"code": "", "message": "invalid template welcome: unrecognized language code: xx"},
		map[string]any{"code": "", "message": "invalid template too_long: translation eng has a field that is too long"},
	})

	// all of welcome's translations go
	svc.translations = []*templates.Translation{newTranslation("revive_issue", "eng-US", 2)}
	svc.invalid = nil
	resetModifiedOn()

	num, err = templates.SyncChannel(ctx, rt, channel)
	assert.NoError(t, err)
	assert.Equal(t, 1, num)
	assertTranslations("revive_issue:eng-US:true:false")
	assertModified("brand_new,revive_issue,welcome")
	assertdb.Query(t, rt.DB, `SELECT base_translation_id FROM templates_template WHERE name = 'welcome'`).Returns(nil)

	// a failed fetch leaves existing translations alone and is recorded on the channel
	svc.err = errors.New("boom")
	_, err = templates.SyncChannel(ctx, rt, channel)
	assert.EqualError(t, err, "error fetching templates: boom")

	assertTranslations("revive_issue:eng-US:true:false")
	assertdb.Query(t, rt.DB, `SELECT sync_state->'templates'->>'failed' FROM channels_channel WHERE id = $1`, ch.ID).Returns("true")

	// failures are logged to the channel too
	rt.Dynamo.Main.Flush()
	dyntest.AssertCount(t, rt.Dynamo.Main.Client(), rt.Dynamo.Main.Table(), 6)

	// and the next success clears it
	svc.err = nil
	_, err = templates.SyncChannel(ctx, rt, channel)
	assert.NoError(t, err)
	assertdb.Query(t, rt.DB, `SELECT sync_state->'templates'->>'failed' FROM channels_channel WHERE id = $1`, ch.ID).Returns("false")

	// state of other syncs is left alone
	rt.DB.MustExec(`UPDATE channels_channel SET sync_state = sync_state || '{"android": {"power_level": 50}}' WHERE id = $1`, ch.ID)
	_, err = templates.SyncChannel(ctx, rt, channel)
	assert.NoError(t, err)
	assertdb.Query(t, rt.DB, `SELECT sync_state->'android'->>'power_level' FROM channels_channel WHERE id = $1`, ch.ID).Returns("50")

	// can't sync while another sync, e.g. temba's, holds the lock
	locker := locks.NewLocker(fmt.Sprintf("refresh_channel_templates_%d", ch.ID), time.Minute)
	lock, err := locker.Grab(ctx, rt.VK, 0)
	require.NoError(t, err)

	_, err = templates.SyncChannel(ctx, rt, channel)
	assert.ErrorIs(t, err, templates.ErrSyncInProgress)

	locker.Release(ctx, rt.VK, lock)

	// channel type without a service
	_, err = templates.SyncChannel(ctx, rt, oa.ChannelByID(testdb.TwilioChannel.ID))
	assert.EqualError(t, err, "no registered templates service for channel type: T")
}

// returns the errors of each channel log in DynamoDB
func channelLogErrors(t *testing.T, rt *runtime.Runtime) []any {
	var errs []any
	for _, item := range dyntest.ScanAll(t, rt.Dynamo.Main.Client(), rt.Dynamo.Main.Table()) {
		data, err := item.GetData()
		require.NoError(t, err)
		errs = append(errs, data["errors"])
	}
	return errs
}

func TestSyncChannelConcurrentTemplateCreation(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	ch := testdb.InsertChannel(t, rt, testdb.Org1, testChannelType, "Test", "1234", []string{"whatsapp"}, "SR", map[string]any{})
	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshChannels)
	require.NoError(t, err)

	svc.translations = []*templates.Translation{newTranslation("racing", "eng", 0)}
	svc.invalid = nil
	svc.err = nil

	// another sync, e.g. of a different channel in the same workspace, is creating the same template
	other, err := rt.DB.BeginTxx(ctx, nil)
	require.NoError(t, err)
	_, err = other.ExecContext(ctx, `INSERT INTO templates_template(uuid, org_id, name, is_system, created_on, modified_on, created_by_id, modified_by_id)
		VALUES('7e2c1a8f-3a7b-4d0e-9d5a-1c6c2b7f1e00', 1, 'racing', FALSE, NOW(), NOW(), 2, 2)`)
	require.NoError(t, err)

	done := make(chan error)
	go func() {
		_, err := templates.SyncChannel(ctx, rt, oa.ChannelByID(ch.ID))
		done <- err
	}()

	time.Sleep(500 * time.Millisecond) // give our sync time to block on the other's insert
	require.NoError(t, other.Commit())

	assert.NoError(t, <-done)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM templates_templatetranslation tr JOIN templates_template t ON t.id = tr.template_id
		WHERE t.uuid = '7e2c1a8f-3a7b-4d0e-9d5a-1c6c2b7f1e00' AND tr.channel_id = $1`, ch.ID).Returns(1)
}

func TestSyncChannelRetry(t *testing.T) {
	for _, tc := range []struct {
		name, timing, code string
		failures, attempts int
	}{
		{"commit", "DEFERRABLE INITIALLY DEFERRED", "40P01", 1, 2},
		{"statement", "", "40P01", 1, 2},
		{"exhausted", "", "40P01", 2, 2},
		{"other", "", "40001", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, rt := testsuite.Runtime(t)
			ch := testdb.InsertChannel(t, rt, testdb.Org1, testChannelType, "Test", "1234", []string{"whatsapp"}, "SR", map[string]any{})
			oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshChannels)
			require.NoError(t, err)
			*svc = testService{translations: []*templates.Translation{newTranslation("retry_test", "eng", 1)}}
			defer func() { *svc = testService{} }()

			// Sequence increments survive rollback, so the retry can succeed.
			rt.DB.MustExec(fmt.Sprintf(`
CREATE SEQUENCE sync_attempt;
CREATE FUNCTION fail_sync() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF nextval('sync_attempt') <= %d THEN
        RAISE EXCEPTION 'sync failure' USING ERRCODE = '%s';
    END IF;
    RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER fail_sync AFTER INSERT ON templates_templatetranslation
    %s FOR EACH ROW EXECUTE FUNCTION fail_sync();`, tc.failures, tc.code, tc.timing))

			n, err := templates.SyncChannel(ctx, rt, oa.ChannelByID(ch.ID))
			expected := 1
			if tc.failures == tc.attempts {
				require.ErrorContains(t, err, "sync failure")
				expected = 0
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, expected, n)
			assert.Equal(t, 1, svc.calls)
			assertdb.Query(t, rt.DB, "SELECT last_value FROM sync_attempt").Returns(tc.attempts)
			assertdb.Query(t, rt.DB, "SELECT count(*) FROM templates_templatetranslation WHERE channel_id = $1",
				ch.ID).Returns(expected)
			assertdb.Query(t, rt.DB, `SELECT count(*) FROM channels_channel
                WHERE id = $1 AND sync_state->'templates'->>'failed' = 'false'`, ch.ID).Returns(expected)
			rt.Dynamo.Main.Flush()
			dyntest.AssertCount(t, rt.Dynamo.Main.Client(), rt.Dynamo.Main.Table(), 1)
		})
	}
}
