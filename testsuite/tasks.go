package testsuite

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	valkey "github.com/gomodule/redigo/redis"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/require"
)

func QueueBatchTask(t *testing.T, rt *runtime.Runtime, org *testdb.Org, task tasks.Task) {
	ctx := context.Background()

	err := tasks.Queue(ctx, rt, rt.Queues.Batch, org.ID, task, false)
	require.NoError(t, err)
}

func QueueContactTask(t *testing.T, rt *runtime.Runtime, org *testdb.Org, contact *testdb.Contact, ctask ctasks.Task) {
	ctx := context.Background()

	err := tasks.QueueContact(ctx, rt, org.ID, contact.ID, ctask)
	require.NoError(t, err)
}

// QueueServiceResponse queues the given response to be handled for the given contact, as the task that makes its
// request does
func QueueServiceResponse(t *testing.T, rt *runtime.Runtime, org *testdb.Org, contact *testdb.Contact, response *ctasks.ServiceResponded) {
	err := tasks.Queue(t.Context(), rt, rt.Queues.Realtime, org.ID, &tasks.ProcessContactQueue{ContactID: contact.ID, Response: response}, false)
	require.NoError(t, err)
}

func CurrentTasks(t *testing.T, rt *runtime.Runtime, qname string) map[models.OrgID][]*runtime.QueuedTask {
	vc := rt.VK.Get()
	defer vc.Close()

	queued, err := valkey.Ints(vc.Do("ZRANGE", fmt.Sprintf("{tasks:%s}:queued", qname), 0, -1))
	require.NoError(t, err)

	tasks := make(map[models.OrgID][]*runtime.QueuedTask)
	for _, orgID := range queued {
		tasks1, err := valkey.Strings(vc.Do("LRANGE", fmt.Sprintf("{tasks:%s}:o:%d/1", qname, orgID), 0, -1))
		require.NoError(t, err)

		tasks0, err := valkey.Strings(vc.Do("LRANGE", fmt.Sprintf("{tasks:%s}:o:%d/0", qname, orgID), 0, -1))
		require.NoError(t, err)

		orgTasks := make([]*runtime.QueuedTask, len(tasks1)+len(tasks0))

		for i, rawTask := range slices.Concat(tasks1, tasks0) {
			parts := bytes.SplitN([]byte(rawTask), []byte("|"), 2) // split into id and task json

			task := &runtime.QueuedTask{}
			jsonx.MustUnmarshal(parts[1], task)
			orgTasks[i] = task
		}

		tasks[models.OrgID(orgID)] = orgTasks
	}

	return tasks
}

type TaskInfo struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

func GetQueuedTasks(t *testing.T, rt *runtime.Runtime) map[string][]TaskInfo {
	t.Helper()

	actual := make(map[string][]TaskInfo)

	for _, qname := range []string{"realtime", "batch", "throttled"} {
		for orgID, oTasks := range CurrentTasks(t, rt, qname) {
			key := fmt.Sprintf("%s/%d", qname, orgID)
			actual[key] = make([]TaskInfo, len(oTasks))
			for i, task := range oTasks {
				actual[key][i] = TaskInfo{Type: task.Type, Payload: task.Task}
			}
		}
	}

	return actual
}

func GetQueuedTaskTypes(t *testing.T, rt *runtime.Runtime) map[string][]string {
	t.Helper()

	actual := make(map[string][]string)

	for key, tasks := range GetQueuedTasks(t, rt) {
		types := make([]string, len(tasks))
		for i, task := range tasks {
			types[i] = task.Type
		}
		actual[key] = types
	}

	return actual
}

// FlushTasks processes any queued tasks
func FlushTasks(t *testing.T, rt *runtime.Runtime, qnames ...string) map[string]int {
	return drainTasks(t, rt, true, qnames...)
}

// ClearTasks removes any queued tasks without processing them
func ClearTasks(t *testing.T, rt *runtime.Runtime, qnames ...string) map[string]int {
	return drainTasks(t, rt, false, qnames...)
}

func drainTasks(t *testing.T, rt *runtime.Runtime, perform bool, qnames ...string) map[string]int {
	vc := rt.VK.Get()
	defer vc.Close()

	var task *runtime.QueuedTask
	var err error
	counts := make(map[string]int)

	var qs []runtime.TaskQueue
	for _, q := range []runtime.TaskQueue{rt.Queues.Realtime, rt.Queues.Batch, rt.Queues.Throttled} {
		if len(qnames) == 0 || slices.Contains(qnames, fmt.Sprint(q)) {
			qs = append(qs, q)
		}
	}

	for {
		// look for a task in the queues
		var q runtime.TaskQueue
		for _, q = range qs {
			task, err = q.Pop(t.Context(), vc)
			require.NoError(t, err)

			if task != nil {
				break
			}
		}

		if task == nil { // all done
			break
		}

		counts[task.Type]++

		if perform {
			err = tasks.Perform(t.Context(), rt, task)
			require.NoError(t, err, "unexpected error performing task %s", task.Type)
		}

		err = q.Done(t.Context(), vc, task)
		require.NoError(t, err, "unexpected error marking task %s as done", task.Type)
	}
	return counts
}
