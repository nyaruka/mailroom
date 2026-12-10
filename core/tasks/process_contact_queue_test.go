package tasks_test

import (
	"fmt"
	"testing"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/uuids"
	"github.com/nyaruka/mailroom/v26/core/models"
	_ "github.com/nyaruka/mailroom/v26/core/runner/handlers"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/null/v3"
	"github.com/nyaruka/vkutil/assertvk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProcessContactQueue(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	vc := rt.VK.Get()
	defer vc.Close()

	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeNewConversation,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	})
	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeStopContact,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	})

	// simulate a pusher which only nudges once per drain
	_, err := vc.Do("SET", fmt.Sprintf("c:%d:%d:state", testdb.Org1.ID, testdb.Ann.ID), "nudged")
	require.NoError(t, err)

	tasksRan := testsuite.FlushTasks(t, rt)
	assert.Equal(t, map[string]int{"handle_contact_event": 2}, tasksRan)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'S'`, testdb.Ann.ID).Returns(1)

	// draining the contact's queue released its nudge
	assertvk.NotExists(t, vc, fmt.Sprintf("c:%d:%d:state", testdb.Org1.ID, testdb.Ann.ID))
}
