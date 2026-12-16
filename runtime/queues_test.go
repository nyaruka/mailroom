package runtime_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/vkutil/assertvk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFairQueue(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	dates.SetNowFunc(dates.NewSequentialNow(time.Date(2022, 1, 1, 12, 1, 2, 123456789, time.UTC), time.Second))
	defer dates.SetNowFunc(time.Now)

	var q runtime.TaskQueue = runtime.NewFairQueue("test", 10, time.Minute)
	assert.Equal(t, "test", fmt.Sprint(q))

	assertPop := func(expectedOwnerID int, expectedBody string) *runtime.QueuedTask {
		task, err := q.Pop(ctx, vc)
		require.NoError(t, err)
		if expectedBody != "" {
			assert.Equal(t, expectedOwnerID, task.OwnerID)
			assert.Equal(t, expectedBody, string(task.Task))
			assert.Equal(t, "test", task.Queue)
		} else {
			assert.Nil(t, task)
		}
		return task
	}

	assertSize := func(expecting int) {
		size, err := q.Size(ctx, vc)
		assert.NoError(t, err)
		assert.Equal(t, expecting, size)
	}

	assertOwners := func(expected []int) {
		actual, err := q.Queued(ctx, vc)
		assert.NoError(t, err)
		assert.ElementsMatch(t, expected, actual)
	}

	assertSize(0)

	q.Push(ctx, vc, "type1", 1, "task1", false)
	q.Push(ctx, vc, "type1", 1, "task2", true)
	q.Push(ctx, vc, "type1", 2, "task3", false)
	q.Push(ctx, vc, "type2", 1, "task4", false)
	q.Push(ctx, vc, "type2", 2, "task5", true)

	assertSize(5)

	ownerSize, err := q.OwnerSize(ctx, vc, 1)
	assert.NoError(t, err)
	assert.Equal(t, 3, ownerSize)

	task2 := assertPop(1, `"task2"`) // because it's highest priority for owner 1
	task5 := assertPop(2, `"task5"`) // because it's highest priority for owner 2
	task1 := assertPop(1, `"task1"`)

	assertOwners([]int{1, 2})
	assertSize(2)

	assert.Equal(t, time.Minute, q.Lease())

	extended, err := q.Extend(ctx, vc, task2)
	assert.NoError(t, err)
	assert.True(t, extended)

	// mark task2 and task1 (owner 1) as complete
	assert.NoError(t, q.Done(ctx, vc, task2))
	assert.NoError(t, q.Done(ctx, vc, task1))

	extended, err = q.Extend(ctx, vc, task2)
	assert.NoError(t, err)
	assert.False(t, extended)

	task4 := assertPop(1, `"task4"`)
	task3 := assertPop(2, `"task3"`)
	assertPop(0, "") // no more tasks

	assertSize(0)

	q.Push(ctx, vc, "type1", 1, "task6", false)
	q.Push(ctx, vc, "type1", 1, "task7", false)
	q.Push(ctx, vc, "type1", 2, "task8", false)
	q.Push(ctx, vc, "type1", 2, "task9", false)

	task6 := assertPop(1, `"task6"`)

	q.Pause(ctx, vc, 1)
	q.Pause(ctx, vc, 1) // no-op if already paused

	assertOwners([]int{1, 2})

	task8 := assertPop(2, `"task8"`)
	task9 := assertPop(2, `"task9"`)
	assertPop(0, "") // no more tasks

	q.Resume(ctx, vc, 1)
	q.Resume(ctx, vc, 1) // no-op if already active

	assertOwners([]int{1})

	task7 := assertPop(1, `"task7"`)

	for _, task := range []*runtime.QueuedTask{task3, task4, task5, task6, task7, task8, task9} {
		assert.NoError(t, q.Done(ctx, vc, task))
	}

	assertvk.ZGetAll(t, vc, "{tasks:test}:active", map[string]float64{})
	assertvk.HLen(t, vc, "{tasks:test}:leases", 0)
}

func TestFairQueueUndecodableTask(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	q := runtime.NewFairQueue("test", 10, time.Minute)

	_, err := vc.Do("RPUSH", "{tasks:test}:o:1/0", "01980000-0000-7000-8000-000000000001|not json")
	require.NoError(t, err)
	_, err = vc.Do("ZADD", "{tasks:test}:queued", 1, "1")
	require.NoError(t, err)

	_, err = q.Pop(ctx, vc)
	assert.Error(t, err)

	// task doesn't hold a slot
	assertvk.ZGetAll(t, vc, "{tasks:test}:active", map[string]float64{})
	assertvk.HLen(t, vc, "{tasks:test}:leases", 0)
}
