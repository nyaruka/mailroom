package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	valkey "github.com/gomodule/redigo/redis"
	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/queues"
)

// taskLease is how long a popped task holds its org's slot without its worker extending the lease, before it's assumed
// lost and the slot released
const taskLease = 5 * time.Minute

// contactNudgeTTL is how long a contact's pending nudge stops further pushes from nudging, in case the task it was
// carried by is lost before draining the contact's queue
const contactNudgeTTL = 5 * time.Minute

type Queues struct {
	Realtime  TaskQueue
	Batch     TaskQueue
	Throttled TaskQueue

	// service requests made outside of flow handling, kept apart so that slow requests can't hold up other tasks
	Requests TaskQueue

	// per-contact queues, nudged via the realtime queue. Courier pushes onto these too so its keys have to match.
	Contacts *queues.ContactsV1

	// courier pops from this queue, so its key base has to match courier's
	Courier *queues.MsgsV2
}

func newQueues(cfg *Config) *Queues {
	// all queues are configured to allow a single owner to use up to half the workers
	realtime := NewFairQueue("realtime", int(float64(cfg.WorkersRealtime)*cfg.WorkerOwnerLimit), taskLease)

	return &Queues{
		Realtime:  realtime,
		Batch:     NewFairQueue("batch", int(float64(cfg.WorkersBatch)*cfg.WorkerOwnerLimit), taskLease),
		Throttled: NewFairQueue("throttled", int(float64(cfg.WorkersThrottled)*cfg.WorkerOwnerLimit), taskLease),
		Requests:  NewFairQueue("requests", cfg.RequestsOwnerLimit, taskLease),
		Contacts:  queues.NewContactsV1("c", realtime.base, contactNudgeTTL),
		Courier:   queues.NewMsgsV2("msgs"),
	}
}

// Tasks returns the queues which hold tasks, as opposed to contacts' events or messages
func (q *Queues) Tasks() []TaskQueue {
	return []TaskQueue{q.Realtime, q.Batch, q.Throttled, q.Requests}
}

// QueuedTask is a wrapper for encoding a task
type QueuedTask struct {
	ID         queues.TaskID   `json:"-"`
	OwnerID    int             `json:"-"`
	Queue      string          `json:"-"` // name of the queue it was popped from
	Type       string          `json:"type"`
	Task       json.RawMessage `json:"task"`
	QueuedOn   time.Time       `json:"queued_on"`
	ErrorCount int             `json:"error_count,omitempty"`
}

// TaskQueue is a queue of tasks owned by orgs
type TaskQueue interface {
	Push(ctx context.Context, vc valkey.Conn, taskType string, ownerID int, task any, priority bool) (queues.TaskID, error)
	Pop(ctx context.Context, vc valkey.Conn) (*QueuedTask, error)
	Lease() time.Duration
	Extend(ctx context.Context, vc valkey.Conn, task *QueuedTask) (bool, error)
	Done(ctx context.Context, vc valkey.Conn, task *QueuedTask) error
	Reconcile(ctx context.Context, vc valkey.Conn) (int, int, error)
	Pause(ctx context.Context, vc valkey.Conn, ownerID int) error
	Resume(ctx context.Context, vc valkey.Conn, ownerID int) error
	Queued(ctx context.Context, vc valkey.Conn) ([]int, error)
	Paused(ctx context.Context, vc valkey.Conn) ([]int, error)
	Size(ctx context.Context, vc valkey.Conn) (int, error)
	OwnerSize(ctx context.Context, vc valkey.Conn, ownerID int) (int, error)
	Dump(ctx context.Context, vc valkey.Conn) ([]byte, error)
}

// FairQueue is a task queue which distributes tasks fairly between orgs
type FairQueue struct {
	name string
	base *queues.FairV3
}

func NewFairQueue(name string, maxActivePerOwner int, lease time.Duration) *FairQueue {
	return &FairQueue{
		name: name,
		base: queues.NewFairV3(fmt.Sprintf("tasks:%s", name), maxActivePerOwner, lease),
	}
}

func (q *FairQueue) String() string {
	return q.name
}

func (q *FairQueue) Push(ctx context.Context, vc valkey.Conn, taskType string, ownerID int, task any, priority bool) (queues.TaskID, error) {
	return q.base.Push(ctx, vc, queues.OwnerID(fmt.Sprint(ownerID)), priority, EncodeTask(taskType, ownerID, task))
}

// EncodeTask encodes a task for pushing onto a fair queue
func EncodeTask(taskType string, ownerID int, task any) []byte {
	return jsonx.MustMarshal(&QueuedTask{Type: taskType, OwnerID: ownerID, Task: jsonx.MustMarshal(task), QueuedOn: dates.Now()})
}

func (q *FairQueue) Pop(ctx context.Context, vc valkey.Conn) (*QueuedTask, error) {
	taskID, ownerID, raw, expired, err := q.base.Pop(ctx, vc)

	for _, e := range expired {
		slog.Warn("task lease expired, releasing its slot", "queue", q.name, "task_id", e.ID, "org", e.Owner)
	}

	if err != nil {
		return nil, fmt.Errorf("error popping task: %w", err)
	}
	if taskID == "" {
		return nil, nil // no task available
	}

	task := &QueuedTask{}
	if err := jsonx.Unmarshal(raw, task); err != nil {
		q.base.Done(ctx, vc, taskID) // release its slot now rather than when its lease expires
		return nil, fmt.Errorf("error unmarshaling task %s: %w", taskID, err)
	}

	task.ID = taskID
	task.OwnerID, _ = strconv.Atoi(string(ownerID))
	task.Queue = q.name

	return task, nil
}

func (q *FairQueue) Done(ctx context.Context, vc valkey.Conn, task *QueuedTask) error {
	released, err := q.base.Done(ctx, vc, task.ID)
	if err != nil {
		return err
	}
	if !released {
		slog.Warn("task completed after its lease expired", "queue", q.name, "task_id", task.ID, "org", task.OwnerID, "type", task.Type)
	}
	return nil
}

// Lease returns how long a popped task holds its owner's slot unless extended or marked done
func (q *FairQueue) Lease() time.Duration {
	return q.base.Lease()
}

// Extend renews the given task's lease, returning false if it had already expired and its slot been released
func (q *FairQueue) Extend(ctx context.Context, vc valkey.Conn, task *QueuedTask) (bool, error) {
	extended, err := q.base.Extend(ctx, vc, task.ID)
	if err != nil {
		return false, err
	}
	if !extended {
		slog.Warn("task lease expired before it could be extended", "queue", q.name, "task_id", task.ID, "org", task.OwnerID, "type", task.Type)
	}
	return extended, nil
}

// Reconcile corrects owners' active counts to match their leased tasks, returning the numbers of slots released from
// owners with too many and claimed for owners with too few
func (q *FairQueue) Reconcile(ctx context.Context, vc valkey.Conn) (int, int, error) {
	changes, err := q.base.Reconcile(ctx, vc)
	if err != nil {
		return 0, 0, err
	}

	released, claimed := 0, 0
	for _, c := range changes {
		slog.Warn("corrected active count for queue owner", "queue", q.name, "org", c.Owner, "old", c.Old, "new", c.New)
		if c.Old > c.New {
			released += c.Old - c.New
		} else {
			claimed += c.New - c.Old
		}
	}
	return released, claimed, nil
}

func (q *FairQueue) Queued(ctx context.Context, vc valkey.Conn) ([]int, error) {
	owners, err := q.base.Queued(ctx, vc)
	if err != nil {
		return nil, err
	}
	return ownerInts(owners), nil
}

func (q *FairQueue) Paused(ctx context.Context, vc valkey.Conn) ([]int, error) {
	owners, err := q.base.Paused(ctx, vc)
	if err != nil {
		return nil, err
	}
	return ownerInts(owners), nil
}

func (q *FairQueue) Size(ctx context.Context, vc valkey.Conn) (int, error) {
	owners, err := q.base.Queued(ctx, vc)
	if err != nil {
		return 0, fmt.Errorf("error getting queued task owners: %w", err)
	}

	total := 0
	for _, owner := range owners {
		size, err := q.base.Size(ctx, vc, owner)
		if err != nil {
			return 0, fmt.Errorf("error getting size for owner %s: %w", owner, err)
		}
		total += size
	}

	return total, nil
}

// OwnerSize returns the number of tasks queued for the given owner, not counting those in progress
func (q *FairQueue) OwnerSize(ctx context.Context, vc valkey.Conn, ownerID int) (int, error) {
	return q.base.Size(ctx, vc, queues.OwnerID(fmt.Sprint(ownerID)))
}

func (q *FairQueue) Pause(ctx context.Context, vc valkey.Conn, ownerID int) error {
	return q.base.Pause(ctx, vc, queues.OwnerID(fmt.Sprint(ownerID)))
}

func (q *FairQueue) Resume(ctx context.Context, vc valkey.Conn, ownerID int) error {
	return q.base.Resume(ctx, vc, queues.OwnerID(fmt.Sprint(ownerID)))
}

func (q *FairQueue) Dump(ctx context.Context, vc valkey.Conn) ([]byte, error) {
	return q.base.Dump(ctx, vc)
}

func ownerInts(owners []queues.OwnerID) []int {
	ints := make([]int, len(owners))
	for i, o := range owners {
		ints[i], _ = strconv.Atoi(string(o))
	}
	return ints
}

var _ TaskQueue = (*FairQueue)(nil)
