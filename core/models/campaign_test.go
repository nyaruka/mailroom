package models_test

import (
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/null/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadCampaigns(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, 1, models.RefreshCampaigns)
	require.NoError(t, err)

	event1 := oa.CampaignPointByID(testdb.RemindersPoint1.ID)
	assert.Equal(t, testdb.RemindersPoint1.ID, event1.ID)
	assert.Equal(t, testdb.RemindersPoint1.UUID, event1.UUID)
	assert.Nil(t, event1.Translations)

	event2 := oa.CampaignPointByID(testdb.RemindersPoint2.ID)
	assert.Equal(t, testdb.RemindersPoint2.UUID, event2.UUID)
	assert.Equal(t, core.BroadcastTranslations{
		"eng": &core.MsgContent{Text: "Hi @contact.name, it is time to consult with your patients."},
		"fra": &core.MsgContent{Text: "Bonjour @contact.name, il est temps de consulter vos patients."},
	}, event2.Translations)
	assert.Equal(t, null.String("eng"), event2.BaseLanguage)
	assert.Equal(t, models.NilTemplateID, event2.TemplateID)
	assert.Nil(t, event2.TemplateVariables)

	event3 := oa.CampaignPointByID(testdb.RemindersPoint3.ID)
	assert.Equal(t, testdb.RemindersPoint3.UUID, event3.UUID)

	// set template and template_variables on event 2 and reload
	rt.DB.MustExec(
		`UPDATE campaigns_campaignevent SET template_id = $1, template_variables = $2 WHERE id = $3`,
		testdb.GoodbyeTemplate.ID, pq.StringArray{"@contact.name", "foo"}, testdb.RemindersPoint2.ID,
	)

	oa, err = models.GetOrgAssetsWithRefresh(ctx, rt, 1, models.RefreshCampaigns)
	require.NoError(t, err)

	event2 = oa.CampaignPointByID(testdb.RemindersPoint2.ID)
	assert.Equal(t, testdb.GoodbyeTemplate.ID, event2.TemplateID)
	assert.Equal(t, []string{"@contact.name", "foo"}, event2.TemplateVariables)

	// events relative to a deleted field aren't loaded
	rt.DB.MustExec(`UPDATE contacts_contactfield SET deleted_on = NOW() WHERE id = $1`, testdb.JoinedField.ID)

	oa, err = models.GetOrgAssetsWithRefresh(ctx, rt, 1, models.RefreshCampaigns)
	require.NoError(t, err)

	assert.Nil(t, oa.CampaignPointByID(testdb.RemindersPoint1.ID))
	assert.Len(t, oa.CampaignByGroupID(testdb.DoctorsGroup.ID), 1)

	// and deleted campaigns aren't loaded at all
	rt.DB.MustExec(`UPDATE campaigns_campaign SET deleted_on = NOW() WHERE id = $1`, testdb.RemindersCampaign.ID)

	oa, err = models.GetOrgAssetsWithRefresh(ctx, rt, 1, models.RefreshCampaigns)
	require.NoError(t, err)

	assert.Len(t, oa.CampaignByGroupID(testdb.DoctorsGroup.ID), 0)
}

func TestScheduleForTime(t *testing.T) {
	eastern, _ := time.LoadLocation("US/Eastern")
	nilDate := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)

	tcs := []struct {
		eventOffset       int
		eventUnit         models.PointUnit
		eventDeliveryHour int
		timezone          *time.Location
		now               time.Time
		start             time.Time
		expectedScheduled time.Time
		expectedDelta     time.Duration
	}{
		{ // 0: crosses a DST boundary, so two days is really 49 hours (fall back)
			2, models.PointUnitDays, models.NilDeliveryHour,
			eastern, time.Now(), time.Date(2029, 11, 3, 0, 30, 0, 0, eastern),
			time.Date(2029, 11, 5, 0, 30, 0, 0, eastern), time.Hour * 49,
		},
		{ // 1: also crosses a boundary but in the other direction
			2, models.PointUnitDays, models.NilDeliveryHour,
			eastern, time.Now(), time.Date(2029, 3, 10, 2, 30, 0, 0, eastern),
			time.Date(2029, 3, 12, 2, 30, 0, 0, eastern), time.Hour * 47,
		},
		{ // 2: this event is in the past, no schedule
			2, models.PointUnitDays, models.NilDeliveryHour,
			eastern, time.Date(2018, 10, 31, 0, 0, 0, 0, eastern), time.Date(2018, 10, 15, 0, 0, 0, 0, eastern),
			nilDate, 0,
		},
		{ // 3
			2, models.PointUnitMinutes, models.NilDeliveryHour,
			eastern, time.Now(), time.Date(2029, 1, 1, 2, 58, 0, 0, eastern),
			time.Date(2029, 1, 1, 3, 0, 0, 0, eastern), time.Minute * 2,
		},
		{ // 4
			2, models.PointUnitMinutes, models.NilDeliveryHour,
			eastern, time.Now(), time.Date(2029, 1, 1, 2, 57, 32, 0, eastern),
			time.Date(2029, 1, 1, 3, 0, 0, 0, eastern), time.Minute*2 + time.Second*28,
		},
		{ // 5
			-2, models.PointUnitHours, models.NilDeliveryHour,
			eastern, time.Now(), time.Date(2029, 1, 2, 1, 58, 0, 0, eastern),
			time.Date(2029, 1, 1, 23, 58, 0, 0, eastern), time.Hour * -2,
		},
		{ // 6
			2, models.PointUnitWeeks, models.NilDeliveryHour,
			eastern, time.Now(), time.Date(2029, 1, 20, 1, 58, 0, 0, eastern),
			time.Date(2029, 2, 3, 1, 58, 0, 0, eastern), time.Hour * 24 * 14,
		},
		{ // 7
			2, models.PointUnitWeeks, 14,
			eastern, time.Now(), time.Date(2029, 1, 20, 1, 58, 0, 0, eastern),
			time.Date(2029, 2, 3, 14, 0, 0, 0, eastern), time.Hour*24*14 + 13*time.Hour - 58*time.Minute,
		},
	}

	for i, tc := range tcs {
		evt := &models.CampaignPoint{
			Offset:       tc.eventOffset,
			Unit:         tc.eventUnit,
			DeliveryHour: tc.eventDeliveryHour,
		}

		scheduled := evt.ScheduleForTime(tc.timezone, tc.now, tc.start)

		if tc.expectedScheduled.IsZero() {
			assert.Nil(t, scheduled, "%d: received unexpected value", i)
		} else {
			assert.Equal(t, tc.expectedScheduled.In(time.UTC), scheduled.In(time.UTC), "%d: mismatch in expected scheduled and actual", i)
			assert.Equal(t, scheduled.Sub(tc.start), tc.expectedDelta, "%d: mismatch in expected delta", i)
		}
	}
}
