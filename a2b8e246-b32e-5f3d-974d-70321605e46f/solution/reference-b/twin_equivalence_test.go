// FORGE-CANARY-BEGIN
// FORGE-CANARY-SLOT-1: d6e770f6dbd6e1f029576bec43a2c3004dad4e7cc78f336bc08eb8d972a3656c
// FORGE-CANARY-SLOT-2: da1d4a7c92c6683d4062412de36802d6b12f27b0abade11cd7fe171252ebecfd
// FORGE-CANARY-SLOT-3: 817fb6de219614f225e28676754105847f1fd8dc72131d6dc8388ae8691b0b07
// FORGE-CANARY-SLOT-4: 39a35dff8f94f6f3bfa8bc9c95301aaffc12baf728184b7288e1cc7fcd89f917
// FORGE-CANARY-END
package kube

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	api_v1 "k8s.io/api/core/v1"
	meta_v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// These tests compare twin clients. Client a receives every replacement as one update; client b
// receives the matching delete and then the matching add instead. Every other call reaches both
// clients unchanged, and after every call the two caches must hold equal entries under equal
// keys. Seeded walks keep the sequences deterministic.

func twinClient(t *testing.T) *WatchClient {
	c, _ := newTestClient(t)
	rules := ExtractionRules{ContainerID: true}
	rules.Labels = append(rules.Labels, FieldExtractionRule{Name: "team", Key: "team", From: MetadataFromPod})
	for _, from := range []string{
		MetadataFromDeployment, MetadataFromStatefulSet, MetadataFromDaemonSet, MetadataFromJob,
		MetadataFromCronJob, MetadataFromHPA, MetadataFromReplicaSet,
	} {
		rules.Labels = append(rules.Labels, FieldExtractionRule{Name: "team", Key: "team", From: from})
	}
	c.Rules = rules
	c.Associations = append(c.Associations,
		Association{Sources: []AssociationSource{{From: ResourceSource, Name: "container.id"}}},
		Association{Sources: []AssociationSource{{From: ResourceSource, Name: "team"}}},
	)
	return c
}

func twinPods(c *WatchClient) map[PodIdentifier]Pod {
	c.m.RLock()
	defer c.m.RUnlock()
	out := make(map[PodIdentifier]Pod, len(c.Pods))
	for id, p := range c.Pods {
		out[id] = *p
	}
	return out
}

func twinValues[T any](m map[string]*T) map[string]T {
	out := make(map[string]T, len(m))
	for k, v := range m {
		out[k] = *v
	}
	return out
}

func twinWorkloads(c *WatchClient) []any {
	c.m.RLock()
	defer c.m.RUnlock()
	return []any{
		twinValues(c.Deployments), twinValues(c.StatefulSets), twinValues(c.DaemonSets), twinValues(c.Jobs),
		twinValues(c.CronJobs), twinValues(c.HPAs), twinValues(c.ReplicaSets),
	}
}

var (
	twinNames   = []string{"web-0", "web-1", "api-0"}
	twinIPs     = []string{"", "10.0.0.1", "10.0.0.2", "10.0.0.3"}
	twinStarts  = []int64{1, 2, 3}
	twinCIDs    = []string{"", "c1", "c2"}
	twinTeams   = []string{"", "red", "blue"}
	twinSpaces  = []string{"shop", "audit"}
	twinObjects = []string{"a", "b"}
)

func twinPod(r *rand.Rand, uid, name string) *api_v1.Pod {
	ip := twinIPs[r.IntN(len(twinIPs))]
	pod := &api_v1.Pod{
		ObjectMeta: meta_v1.ObjectMeta{Name: name, Namespace: "shop", UID: types.UID(uid)},
		Spec:       api_v1.PodSpec{NodeName: "node-a"},
		Status: api_v1.PodStatus{
			PodIP:     ip,
			Phase:     api_v1.PodRunning,
			StartTime: &meta_v1.Time{Time: time.Unix(twinStarts[r.IntN(len(twinStarts))], 0)},
		},
	}
	if ip == "" {
		pod.Status.Phase = api_v1.PodPending
	}
	if team := twinTeams[r.IntN(len(twinTeams))]; team != "" {
		pod.Labels = map[string]string{"team": team}
	}
	if cid := twinCIDs[r.IntN(len(twinCIDs))]; cid != "" {
		pod.Status.ContainerStatuses = []api_v1.ContainerStatus{{Name: "app", ContainerID: "containerd://" + cid}}
	}
	return pod
}

// twinVersion keeps the UID and name of pod and redraws the rest, as an update of a live pod or a
// payload that lags behind the cache would.
func twinVersion(r *rand.Rand, pod *api_v1.Pod) *api_v1.Pod {
	return twinPod(r, string(pod.UID), pod.Name)
}

func TestTwinPodReplacementEquivalence(t *testing.T) {
	for seed := uint64(1); seed <= 4000; seed++ {
		r := rand.New(rand.NewPCG(seed, 0x5022df))
		a, b := twinClient(t), twinClient(t)
		live := map[string]*api_v1.Pod{}
		seen := map[string]*api_v1.Pod{}
		next := 0
		fresh := func() string { next++; return fmt.Sprintf("u%04d-%03d", seed, next) }
		var log []string
		for step := 0; step < 30; step++ {
			name := twinNames[r.IntN(len(twinNames))]
			switch op := r.IntN(7); {
			case op == 0 && live[name] == nil:
				pod := twinPod(r, fresh(), name)
				a.handlePodAdd(pod)
				b.handlePodAdd(pod)
				live[name], seen[name] = pod, pod
				log = append(log, "add "+name)
			case op <= 1 && live[name] != nil:
				pod := twinVersion(r, live[name])
				a.handlePodUpdate(live[name], pod)
				b.handlePodUpdate(live[name], pod)
				live[name], seen[name] = pod, pod
				log = append(log, "resync "+name)
			case op <= 3:
				old := seen[name]
				switch {
				case old == nil:
					old = twinPod(r, fresh(), name)
				case r.IntN(4) == 0:
					old = twinVersion(r, old)
				}
				pod := twinPod(r, fresh(), name)
				a.handlePodUpdate(old, pod)
				b.handlePodDelete(old)
				b.handlePodAdd(pod)
				live[name], seen[name] = pod, pod
				log = append(log, "replace "+name)
			case op == 4 && seen[name] != nil:
				old := seen[name]
				if r.IntN(4) == 0 {
					old = twinVersion(r, old)
				}
				a.handlePodDelete(old)
				b.handlePodDelete(old)
				live[name] = nil
				log = append(log, "delete "+name)
			case op == 5:
				a.deleteLoopProcessing(0)
				b.deleteLoopProcessing(0)
				log = append(log, "sweep")
			default:
				a.deleteLoopProcessing(time.Hour)
				b.deleteLoopProcessing(time.Hour)
				log = append(log, "early-sweep")
			}
			if got, want := twinPods(a), twinPods(b); !reflect.DeepEqual(got, want) {
				t.Fatalf("seed %d step %d: pod caches differ after %s", seed, step, strings.Join(log, ", "))
			}
		}
	}
}

type twinKind struct {
	add    func(*WatchClient, any)
	update func(*WatchClient, any, any)
	del    func(*WatchClient, any)
}

func twinKinds() []twinKind {
	return []twinKind{
		{(*WatchClient).handleDeploymentAdd, (*WatchClient).handleDeploymentUpdate, (*WatchClient).handleDeploymentDelete},
		{(*WatchClient).handleStatefulSetAdd, (*WatchClient).handleStatefulSetUpdate, (*WatchClient).handleStatefulSetDelete},
		{(*WatchClient).handleDaemonSetAdd, (*WatchClient).handleDaemonSetUpdate, (*WatchClient).handleDaemonSetDelete},
		{(*WatchClient).handleJobAdd, (*WatchClient).handleJobUpdate, (*WatchClient).handleJobDelete},
		{(*WatchClient).handleCronJobAdd, (*WatchClient).handleCronJobUpdate, (*WatchClient).handleCronJobDelete},
		{(*WatchClient).handleHPAAdd, (*WatchClient).handleHPAUpdate, (*WatchClient).handleHPADelete},
		{(*WatchClient).handleReplicaSetAdd, (*WatchClient).handleReplicaSetUpdate, (*WatchClient).handleReplicaSetDelete},
	}
}

func twinObject(r *rand.Rand, uid, namespace, name string) *meta_v1.PartialObjectMetadata {
	object := &meta_v1.PartialObjectMetadata{
		ObjectMeta: meta_v1.ObjectMeta{Namespace: namespace, Name: name, UID: types.UID(uid)},
	}
	if team := twinTeams[r.IntN(len(twinTeams))]; team != "" {
		object.Labels = map[string]string{"team": team}
	}
	return object
}

func TestTwinWorkloadReplacementEquivalence(t *testing.T) {
	for seed := uint64(1); seed <= 1500; seed++ {
		r := rand.New(rand.NewPCG(seed, 0x5022df))
		a, b := twinClient(t), twinClient(t)
		kinds := twinKinds()
		live := map[string]*meta_v1.PartialObjectMetadata{}
		next := 0
		fresh := func() string { next++; return fmt.Sprintf("w%04d-%03d", seed, next) }
		var log []string
		for step := 0; step < 24; step++ {
			k := r.IntN(len(kinds))
			kind := kinds[k]
			namespace := twinSpaces[r.IntN(len(twinSpaces))]
			name := twinObjects[r.IntN(len(twinObjects))]
			key := fmt.Sprintf("%d/%s/%s", k, namespace, name)
			switch op := r.IntN(5); {
			case op == 0 && live[key] == nil:
				object := twinObject(r, fresh(), namespace, name)
				kind.add(a, object)
				kind.add(b, object)
				live[key] = object
				log = append(log, "add "+key)
			case op == 1 && live[key] != nil:
				object := twinObject(r, string(live[key].UID), namespace, name)
				kind.update(a, live[key], object)
				kind.update(b, live[key], object)
				live[key] = object
				log = append(log, "resync "+key)
			case op <= 3:
				old := live[key]
				if old == nil {
					old = twinObject(r, fresh(), namespace, name)
				}
				object := twinObject(r, fresh(), namespace, name)
				kind.update(a, old, object)
				kind.del(b, old)
				kind.add(b, object)
				live[key] = object
				log = append(log, "replace "+key)
			case live[key] != nil:
				kind.del(a, live[key])
				kind.del(b, live[key])
				live[key] = nil
				log = append(log, "delete "+key)
			default:
				continue
			}
			if got, want := twinWorkloads(a), twinWorkloads(b); !reflect.DeepEqual(got, want) {
				t.Fatalf("seed %d step %d: workload caches differ after %s", seed, step, strings.Join(log, ", "))
			}
		}
	}
}

// twinStartedPod builds a running pod of the namespace shop with one container and a start instant.
func twinStartedPod(uid, name, ip string, start int64, containerID string) *api_v1.Pod {
	return &api_v1.Pod{
		ObjectMeta: meta_v1.ObjectMeta{Name: name, Namespace: "shop", UID: types.UID(uid)},
		Spec:       api_v1.PodSpec{NodeName: "node-a"},
		Status: api_v1.PodStatus{
			PodIP:             ip,
			Phase:             api_v1.PodRunning,
			StartTime:         &meta_v1.Time{Time: time.Unix(start, 0)},
			ContainerStatuses: []api_v1.ContainerStatus{{Name: "app", ContainerID: "containerd://" + containerID}},
		},
	}
}

// twinWaiting reports whether a goroutine with (*WatchClient).fn on its stack waits for a lock.
// twinStack is the one buffer twinWaiting fills; only the test goroutine reads it.
var twinStack = make([]byte, 1<<20)

func twinWaiting(fn string) bool {
	n := goruntime.Stack(twinStack, true)
	for _, block := range strings.Split(string(twinStack[:n]), "\n\n") {
		header, frames, found := strings.Cut(block, "\n")
		// Only a goroutine waiting inside the read-write lock's Lock is queued behind the lock; one
		// waiting on a runtime semaphore while the collector starts has not reached it yet.
		if found && strings.Contains(frames, "(*WatchClient)."+fn+"(") &&
			strings.Contains(frames, "sync.(*RWMutex).Lock(") &&
			(strings.Contains(header, "Lock") || strings.Contains(header, "semacquire")) {
			return true
		}
	}
	return false
}

// twinEventually polls cond until it holds, giving up early once done is closed.
func twinEventually(cond func() bool, done <-chan struct{}) bool {
	for range 200000 {
		if cond() {
			return true
		}
		select {
		case <-done:
			return false
		default:
		}
		goruntime.Gosched()
	}
	return false
}

func twinClosed(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// twinOverlapCall runs call and deleteLoopProcessing(0) on two goroutines in one forced order: a
// held read lock makes the call wait for the write lock inside handler, the delete loop then waits
// behind it, and releasing the read lock lets the call take the write lock first.
func twinOverlapCall(t *testing.T, c *WatchClient, handler string, call func()) {
	t.Helper()
	c.m.RLock()
	held := true
	defer func() {
		if held {
			c.m.RUnlock()
		}
	}()
	called := make(chan struct{})
	go func() {
		defer close(called)
		call()
	}()
	if !twinEventually(func() bool { return twinWaiting(handler) }, called) {
		// The call finished without waiting, so the sequence is the call and then one run.
		require.True(t, twinClosed(called))
		c.m.RUnlock()
		held = false
		c.deleteLoopProcessing(0)
		return
	}
	swept := make(chan struct{})
	go func() {
		defer close(swept)
		c.deleteLoopProcessing(0)
	}()
	if !twinEventually(func() bool { return twinWaiting("deleteLoopProcessing") }, swept) {
		require.True(t, twinClosed(swept))
	}
	c.m.RUnlock()
	held = false
	<-called
	<-swept
}

func twinOverlap(t *testing.T, c *WatchClient, pod *api_v1.Pod) {
	t.Helper()
	twinOverlapCall(t, c, "handlePodAdd", func() { c.handlePodAdd(pod) })
}

// An add of a third pod that takes the replaced pod's address overlaps a delete loop run: the twins
// must end with the same cache, before and after one more run.
func TestTwinSweepOverlappingAdd(t *testing.T) {
	a, b := twinClient(t), twinClient(t)
	replaced := twinStartedPod("uid-twin-a", "web-0", "10.44.0.1", 100, "twin-a")
	replacement := twinStartedPod("uid-twin-b", "web-0", "10.44.0.2", 200, "twin-b")
	newcomer := twinStartedPod("uid-twin-c", "web-7", "10.44.0.1", 300, "twin-c")
	a.handlePodAdd(replaced)
	b.handlePodAdd(replaced)
	a.handlePodUpdate(replaced, replacement)
	b.handlePodDelete(replaced)
	b.handlePodAdd(replacement)

	twinOverlap(t, a, newcomer)
	twinOverlap(t, b, newcomer)
	require.True(t, reflect.DeepEqual(twinPods(a), twinPods(b)), "caches differ after the overlapping calls")

	a.deleteLoopProcessing(0)
	b.deleteLoopProcessing(0)
	require.True(t, reflect.DeepEqual(twinPods(a), twinPods(b)), "caches differ after a later delete loop run")
}

// The replaced pod is added again while a delete loop run waits for the lock: the twins must end
// with the same cache, before and after one more run.
func TestTwinSweepOverlappingReactivation(t *testing.T) {
	a, b := twinClient(t), twinClient(t)
	replaced := twinStartedPod("uid-twin-ra", "web-0", "10.45.0.1", 100, "twin-ra")
	replacement := twinStartedPod("uid-twin-rb", "web-0", "10.45.0.2", 200, "twin-rb")
	a.handlePodAdd(replaced)
	b.handlePodAdd(replaced)
	a.handlePodUpdate(replaced, replacement)
	b.handlePodDelete(replaced)
	b.handlePodAdd(replacement)

	twinOverlap(t, a, replaced.DeepCopy())
	twinOverlap(t, b, replaced.DeepCopy())
	require.True(t, reflect.DeepEqual(twinPods(a), twinPods(b)), "caches differ after the overlapping calls")

	a.deleteLoopProcessing(0)
	b.deleteLoopProcessing(0)
	require.True(t, reflect.DeepEqual(twinPods(a), twinPods(b)), "caches differ after a later delete loop run")
}

// The replacement is itself replaced, by a pod that takes back the first address, while a delete
// loop run waits for the lock: once a later run has retired what both twins queued, they agree.
func TestTwinSweepOverlappingSecondReplacement(t *testing.T) {
	a, b := twinClient(t), twinClient(t)
	first := twinStartedPod("uid-twin-ta", "web-0", "10.46.0.1", 100, "twin-ta")
	second := twinStartedPod("uid-twin-tb", "web-0", "10.46.0.2", 200, "twin-tb")
	third := twinStartedPod("uid-twin-tc", "web-0", "10.46.0.1", 300, "twin-tc")
	a.handlePodAdd(first)
	b.handlePodAdd(first)
	a.handlePodUpdate(first, second)
	b.handlePodDelete(first)
	b.handlePodAdd(second)

	twinOverlapCall(t, a, "handlePodUpdate", func() { a.handlePodUpdate(second, third) })
	twinOverlapCall(t, b, "handlePodAdd", func() {
		b.handlePodDelete(second)
		b.handlePodAdd(third)
	})
	a.deleteLoopProcessing(0)
	b.deleteLoopProcessing(0)
	require.True(t, reflect.DeepEqual(twinPods(a), twinPods(b)), "caches differ after a later delete loop run")
}

// twinScriptPod builds a pod for the scripted twins from its namespace, name, address, start
// instant, team label and container IDs; host puts it on the host network.
func twinScriptPod(uid, namespace, name, ip string, start int64, team string, host bool, containers ...string) *api_v1.Pod {
	pod := &api_v1.Pod{
		ObjectMeta: meta_v1.ObjectMeta{Name: name, Namespace: namespace, UID: types.UID(uid)},
		Spec:       api_v1.PodSpec{NodeName: "node-a", HostNetwork: host},
		Status: api_v1.PodStatus{
			PodIP:     ip,
			Phase:     api_v1.PodRunning,
			StartTime: &meta_v1.Time{Time: time.Unix(start, 0)},
		},
	}
	if ip == "" {
		pod.Status.Phase = api_v1.PodPending
	}
	if team != "" {
		pod.Labels = map[string]string{"team": team}
	}
	for i, id := range containers {
		pod.Status.ContainerStatuses = append(pod.Status.ContainerStatuses,
			api_v1.ContainerStatus{Name: fmt.Sprintf("c%d", i), ContainerID: "containerd://" + id})
	}
	return pod
}

// twinStep is one call of a script: an add, an update that keeps the UID, a replacement, a
// delete, an elapsed delete loop run or an unelapsed one.
type twinStep struct {
	op       int
	old, pod *api_v1.Pod
}

const (
	twinAdd = iota
	twinResync
	twinReplace
	twinDelete
	twinSweep
	twinEarly
)

func twinScript(t *testing.T, steps []twinStep) {
	t.Helper()
	a, b := twinClient(t), twinClient(t)
	for i, s := range steps {
		switch s.op {
		case twinAdd:
			a.handlePodAdd(s.pod)
			b.handlePodAdd(s.pod)
		case twinResync:
			a.handlePodUpdate(s.old, s.pod)
			b.handlePodUpdate(s.old, s.pod)
		case twinReplace:
			a.handlePodUpdate(s.old, s.pod)
			b.handlePodDelete(s.old)
			b.handlePodAdd(s.pod)
		case twinDelete:
			a.handlePodDelete(s.old)
			b.handlePodDelete(s.old)
		case twinSweep:
			a.deleteLoopProcessing(0)
			b.deleteLoopProcessing(0)
		case twinEarly:
			a.deleteLoopProcessing(time.Hour)
			b.deleteLoopProcessing(time.Hour)
		}
		require.Truef(t, reflect.DeepEqual(twinPods(a), twinPods(b)), "pod caches differ after step %d", i)
	}
}

func TestTwinScriptedPodReplacements(t *testing.T) {
	p := twinScriptPod
	add := func(pod *api_v1.Pod) twinStep { return twinStep{op: twinAdd, pod: pod} }
	replace := func(old, pod *api_v1.Pod) twinStep { return twinStep{op: twinReplace, old: old, pod: pod} }
	sweep, early := twinStep{op: twinSweep}, twinStep{op: twinEarly}

	hostA, hostB := p("h-a", "shop", "web-0", "10.9.1.1", 100, "red", false, "h-a"), p("h-b", "shop", "web-0", "10.9.1.9", 200, "red", true, "h-b")
	evenA, evenC := p("e-a", "shop", "web-0", "10.9.2.1", 100, "", false, "e-a"), p("e-c", "shop", "web-9", "10.9.2.1", 100, "", false, "e-c")
	evenB := p("e-b", "shop", "web-0", "10.9.2.2", 200, "", false, "e-b")
	nameV0, nameV1 := p("n-0", "shop", "web-0", "10.9.3.1", 50, "", false, "n-0"), p("n-1", "shop", "web-0", "10.9.3.1", 10, "", false, "n-1")
	nameV2 := p("n-2", "shop", "web-0", "10.9.3.2", 300, "", false, "n-2")
	teamA, teamC := p("t-a", "shop", "web-0", "10.9.4.1", 100, "red", false, "t-a"), p("t-c", "shop", "web-9", "10.9.4.9", 150, "red", false, "t-c")
	teamB := p("t-b", "shop", "web-0", "10.9.4.2", 200, "blue", false, "t-b")
	pairA, pairB := p("p-a", "shop", "web-0", "10.9.5.1", 100, "", false, "p-a1", "p-a2"), p("p-b", "shop", "web-0", "10.9.5.2", 200, "", false, "p-b")
	fourA, fourB := p("f-a", "shop", "web-0", "10.9.6.1", 100, "", false, "f-a"), p("f-b", "shop", "web-0", "10.9.6.2", 200, "", false, "f-b")
	fourC, fourD := p("f-c", "shop", "web-0", "10.9.6.3", 300, "", false, "f-c"), p("f-d", "shop", "web-0", "10.9.6.4", 400, "", false, "f-d")
	backA, backB := p("k-a", "shop", "web-0", "10.9.7.1", 100, "", false, "k-a"), p("k-b", "shop", "web-0", "10.9.7.2", 200, "", false, "k-b")
	backC := p("k-c", "shop", "web-0", "10.9.7.1", 300, "", false, "k-c")
	twinZ, twinA := p("z-z", "audit", "web-0", "10.9.8.9", 100, "", false, "z-z"), p("z-a", "shop", "web-0", "10.9.8.1", 100, "", false, "z-a")
	twinB := p("z-b", "shop", "web-0", "10.9.8.2", 200, "", false, "z-b")
	sameA, sameB := p("s-a", "shop", "web-0", "10.9.9.1", 100, "", false, "s-a"), p("s-b", "shop", "web-0", "", 100, "", false, "s-b")
	bareA, bareB := p("b-a", "shop", "web-0", "10.9.10.1", 100, "", false, "b-a"), p("b-b", "shop", "web-0", "", 200, "", false, "b-b")
	noneA, noneB := p("o-a", "shop", "web-0", "", 100, "", false, "o-a"), p("o-b", "shop", "web-0", "10.9.11.2", 200, "", false, "o-b")

	scripts := []struct {
		name  string
		steps []twinStep
	}{
		{"host network replacement", []twinStep{add(hostA), replace(hostA, hostB), early, sweep}},
		{"third pod started at the same instant", []twinStep{add(evenA), add(evenC), replace(evenA, evenB), early, sweep}},
		{"earlier pod of the same name", []twinStep{add(nameV0), add(nameV1), replace(nameV1, nameV2), early, sweep}},
		{"third pod shares the team", []twinStep{add(teamA), add(teamC), replace(teamA, teamB), early, sweep}},
		{"two containers", []twinStep{add(pairA), replace(pairA, pairB), early, sweep}},
		{"four pods", []twinStep{add(fourA), replace(fourA, fourB), replace(fourB, fourC), replace(fourC, fourD), early, sweep}},
		{"third pod takes back the first address", []twinStep{add(backA), replace(backA, backB), replace(backB, backC), early, sweep}},
		{"unknown pod with a namesake elsewhere", []twinStep{add(twinZ), replace(twinA, twinB), early, sweep}},
		{"addressless replacement started with it", []twinStep{add(sameA), replace(sameA, sameB), early, sweep}},
		{"addressless replacement", []twinStep{add(bareA), replace(bareA, bareB), early, sweep}},
		{"replaced pod without an address", []twinStep{add(noneA), replace(noneA, noneB), early, sweep}},
	}
	for _, script := range scripts {
		t.Run(script.name, func(t *testing.T) { twinScript(t, script.steps) })
	}
}

func TestTwinScriptedWorkloadReplacements(t *testing.T) {
	object := func(uid, namespace string) *meta_v1.PartialObjectMetadata {
		return &meta_v1.PartialObjectMetadata{ObjectMeta: meta_v1.ObjectMeta{Namespace: namespace, Name: "web", UID: types.UID(uid)}}
	}
	for k, kind := range twinKinds() {
		t.Run(fmt.Sprintf("kind %d never cached", k), func(t *testing.T) {
			a, b := twinClient(t), twinClient(t)
			for _, twin := range []*meta_v1.PartialObjectMetadata{object("w-twin", "staging"), object("w-twin-2", "audit")} {
				kind.add(a, twin)
				kind.add(b, twin)
			}
			old, replacement := object("w-old", "shop"), object("w-new", "shop")
			kind.update(a, old, replacement)
			kind.del(b, old)
			kind.add(b, replacement)
			require.True(t, reflect.DeepEqual(twinWorkloads(a), twinWorkloads(b)), "workload caches differ")
		})
		t.Run(fmt.Sprintf("kind %d replacement cached", k), func(t *testing.T) {
			a, b := twinClient(t), twinClient(t)
			old, replacement := object("w-old", "shop"), object("w-new", "shop")
			for _, o := range []*meta_v1.PartialObjectMetadata{object("w-twin", "staging"), old, replacement} {
				kind.add(a, o)
				kind.add(b, o)
			}
			kind.update(a, old, replacement)
			kind.del(b, old)
			kind.add(b, replacement)
			require.True(t, reflect.DeepEqual(twinWorkloads(a), twinWorkloads(b)), "workload caches differ")
		})
	}
}
