package allocation

import (
	"fmt"
	"slices"
	"testing"

	"connectrpc.com/connect"
	"pgregory.net/rapid"

	"github.com/moepig/arena/internal/store"
)

func TestPrimaryAllocationLifecycle(t *testing.T) {
	ctx := t.Context()
	rapid.Check(t, func(t *rapid.T) {
		fs, fp := newFakeStore(), newFakePool()
		a := New(fs, fp, func(_ *store.GameServer, alloc *store.Allocation) []byte { return []byte(alloc.ID) })
		states := map[string]store.State{}
		var queue []string
		n := rapid.IntRange(1, 3).Draw(t, "servers")
		for i := range n {
			id := fmt.Sprint(i)
			states[id] = store.StateReady
			fs.gameservers[id] = readyGS(id, "fleet", nil)
			queue = append(queue, id)
		}
		fp.queues["fleet"] = slices.Clone(queue)
		assigned := map[string]string{}
		released := map[string]bool{}
		steps := rapid.IntRange(10, 60).Draw(t, "steps")
		for range steps {
			key := fmt.Sprint(rapid.IntRange(0, 7).Draw(t, "key"))
			id, exists := assigned[key]
			switch rapid.SampledFrom([]string{"allocate", "allocate", "release", "release", "fail"}).Draw(t, "operation") {
			case "allocate":
				res, err := a.Allocate(ctx, Request{AllocationID: key, FleetID: "fleet"})
				if !exists {
					for len(queue) > 0 && states[queue[0]] != store.StateReady {
						queue = queue[1:]
					}
					if len(queue) > 0 {
						id, queue = queue[0], queue[1:]
						assigned[key] = id
						states[id] = store.StateAllocated
					}
				}
				if id == "" {
					if connect.CodeOf(err) != connect.CodeResourceExhausted || res != nil {
						t.Fatalf("expected exhaustion, got %v, %v", res, err)
					}
				} else if err != nil || res == nil || res.Reused != exists || res.GameServer.ID != id || res.Allocation.ID != key || res.Allocation.GameServerID != id || (res.Allocation.ReleasedAt != 0) != released[key] {
					t.Fatalf("allocate %s: want server %s reused=%v, got %+v, %v", key, id, exists, res, err)
				}
			case "release":
				// Release checks only the server state. A late retry after reuse
				// can release a newer session, so model retries before reuse only.
				if released[key] && states[id] == store.StateAllocated {
					continue
				}
				err := a.Release(ctx, key)
				if !exists {
					if connect.CodeOf(err) != connect.CodeNotFound {
						t.Fatalf("unknown release: %v", err)
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					if !released[key] && states[id] == store.StateAllocated {
						states[id] = store.StateReady
						queue = append(queue, id)
					}
					released[key] = true
				}
			case "fail":
				// Leave stale candidates queued to simulate a delayed pool cleanup.
				server := fmt.Sprint(rapid.IntRange(0, n-1).Draw(t, "failed server"))
				if states[server] != store.StateUnhealthy {
					if _, err := fs.TransitionState(ctx, server, states[server], store.StateUnhealthy, nil); err != nil {
						t.Fatal(err)
					}
					states[server] = store.StateUnhealthy
				}
			}
			if !slices.Equal(queue, fp.queues["fleet"]) {
				t.Fatalf("want queue %v, got %v", queue, fp.queues["fleet"])
			}
			if len(fs.allocations) != len(assigned) || len(fp.published) != len(assigned) {
				t.Fatalf("want %d allocations and pushes, got %d and %d", len(assigned), len(fs.allocations), len(fp.published))
			}
			active := map[string]string{}
			for k, server := range assigned {
				record := fs.allocations[k]
				if record == nil || record.GameServerID != server || (record.ReleasedAt != 0) != released[k] {
					t.Fatalf("unexpected record for %s: %+v", k, record)
				}
				if record.ReleasedAt == 0 {
					if other, ok := active[server]; ok {
						t.Fatalf("server %s assigned to both %s and %s", server, k, other)
					}
					active[server] = k
				}
			}
			for server, want := range states {
				if got := fs.gameservers[server].State; got != want {
					t.Fatalf("server %s: want %s, got %s", server, want, got)
				}
			}
		}
	})
}

func TestAllocatedCandidateCannotBeClaimedAgain(t *testing.T) {
	ctx := t.Context()
	rapid.Check(t, func(t *rapid.T) {
		fs, fp := newFakeStore(), newFakePool()
		a := New(fs, fp, nil)
		fs.gameservers["busy"] = readyGS("busy", "fleet", nil)
		fp.queues["fleet"] = []string{"busy"}
		if _, err := a.Allocate(ctx, Request{FleetID: "fleet", AllocationID: "first"}); err != nil {
			t.Fatal(err)
		}
		for i := range rapid.IntRange(1, 20).Draw(t, "attempts") {
			// Simulate a stale pool rebuild between requests.
			fp.queues["fleet"] = []string{"busy"}
			spare := rapid.Bool().Draw(t, "spare")
			id := fmt.Sprint(i)
			if spare {
				fs.gameservers[id] = readyGS(id, "fleet", nil)
				fp.queues["fleet"] = append(fp.queues["fleet"], id)
			}
			res, err := a.Allocate(ctx, Request{FleetID: "fleet", AllocationID: id})
			if spare {
				if err != nil || res == nil || res.GameServer.ID != id {
					t.Fatalf("expected spare %s, got %+v, %v", id, res, err)
				}
			} else if connect.CodeOf(err) != connect.CodeResourceExhausted || res != nil {
				t.Fatalf("expected exhaustion, got %+v, %v", res, err)
			}
			for key, record := range fs.allocations {
				if key != "first" && record.GameServerID == "busy" {
					t.Fatalf("duplicate claim by %s", key)
				}
			}
		}
	})
}
