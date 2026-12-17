package android_test

import (
	"testing"

	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
)

func TestSync(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	testdb.InsertChannel(t, rt, testdb.Org1, "A", "Android 1", "123", []string{"tel"}, "SR", map[string]any{})
	testdb.InsertChannel(t, rt, testdb.Org1, "A", "Android 2", "234", []string{"tel"}, "SR", map[string]any{"FCM_ID": "FCMID3"})
	testdb.InsertChannel(t, rt, testdb.Org1, "A", "Android 3", "345", []string{"tel"}, "SR", map[string]any{"FCM_ID": "DEADFCMID"})
	deleted := testdb.InsertChannel(t, rt, testdb.Org1, "A", "Android 4", "456", []string{"tel"}, "SR", map[string]any{"FCM_ID": "FCMID4"})
	rt.DB.MustExec(`UPDATE channels_channel SET deleted_on = NOW() WHERE id = $1`, deleted.ID)

	testsuite.RunWebTests(t, rt, "testdata/sync.json")
}
