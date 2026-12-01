// FORGE-CANARY-BEGIN
// FORGE-CANARY-SLOT-1: d6e770f6dbd6e1f029576bec43a2c3004dad4e7cc78f336bc08eb8d972a3656c
// FORGE-CANARY-SLOT-2: da1d4a7c92c6683d4062412de36802d6b12f27b0abade11cd7fe171252ebecfd
// FORGE-CANARY-SLOT-3: 817fb6de219614f225e28676754105847f1fd8dc72131d6dc8388ae8691b0b07
// FORGE-CANARY-SLOT-4: 39a35dff8f94f6f3bfa8bc9c95301aaffc12baf728184b7288e1cc7fcd89f917
// FORGE-CANARY-END
package kube

import (
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api_v1 "k8s.io/api/core/v1"
	meta_v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// derivedPod builds a pod of the namespace shop with one container. A pod without an address is
// still pending.
func derivedPod(uid, name, ip string, start int64, containerID string) *api_v1.Pod {
	pod := &api_v1.Pod{
		ObjectMeta: meta_v1.ObjectMeta{Name: name, Namespace: "shop", UID: types.UID(uid), Labels: map[string]string{"app": "web"}},
		Spec:       api_v1.PodSpec{NodeName: "node-a"},
		Status: api_v1.PodStatus{
			PodIP:     ip,
			Phase:     api_v1.PodRunning,
			StartTime: &meta_v1.Time{Time: time.Unix(start, 0)},
		},
	}
	if ip == "" {
		pod.Status.Phase = api_v1.PodPending
	}
	if containerID != "" {
		pod.Status.ContainerStatuses = []api_v1.ContainerStatus{{Name: "main", ContainerID: "containerd://" + containerID}}
	}
	return pod
}

// derivedClient is the package's test client with container ids extracted and associated.
func derivedClient(t *testing.T) *WatchClient {
	c, _ := newTestClient(t)
	c.Rules = ExtractionRules{ContainerID: true}
	c.Associations = append(c.Associations, Association{Sources: []AssociationSource{{From: ResourceSource, Name: "container.id"}}})
	return c
}

// derivedTeamClient also extracts the pod's team label and associates pods by it.
func derivedTeamClient(t *testing.T) *WatchClient {
	c := derivedClient(t)
	c.Rules.Labels = append(c.Rules.Labels, FieldExtractionRule{Name: "team", Key: "team", From: MetadataFromPod})
	c.Associations = append(c.Associations, Association{Sources: []AssociationSource{{From: ResourceSource, Name: "team"}}})
	return c
}

func derivedTeamKey(team string) PodIdentifier {
	return newPodIdentifier("resource_attribute", "team", team)
}

func derivedUIDKey(uid string) PodIdentifier {
	return newPodIdentifier("resource_attribute", "k8s.pod.uid", uid)
}

func derivedAddrKey(ip string) PodIdentifier { return newPodIdentifier("connection", "", ip) }

func derivedPodIPKey(ip string) PodIdentifier {
	return newPodIdentifier("resource_attribute", "k8s.pod.ip", ip)
}

func derivedContainerKey(id string) PodIdentifier {
	return newPodIdentifier("resource_attribute", "container.id", id)
}

// derivedOwner is the UID of the pod an identifier resolves to, or "" when it resolves to none.
func derivedOwner(c *WatchClient, id PodIdentifier) string {
	if pod, ok := c.GetPod(id); ok {
		return pod.PodUID
	}
	return ""
}

func derivedGone(t *testing.T, c *WatchClient, ids ...PodIdentifier) {
	t.Helper()
	for _, id := range ids {
		assert.Empty(t, derivedOwner(c, id), "identifier %v still resolves", id)
	}
}

// derivedResolves asserts that every identifier resolves to the pod with the given UID.
func derivedResolves(t *testing.T, c *WatchClient, uid string, ids ...PodIdentifier) {
	t.Helper()
	for _, id := range ids {
		assert.Equal(t, uid, derivedOwner(c, id), "identifier %v", id)
	}
}

// A replacement that started before the pod it replaces: an add leaves every identifier the
// later-started pod holds with that pod, and the delete retires them after the grace period.
func TestDerivedEarlierStartedReplacement(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-early-a", "web-0", "10.30.0.1", 200, "early-a")
	replacement := derivedPod("uid-early-b", "web-0", "10.30.0.1", 100, "early-b")
	c.handlePodAdd(replaced)
	c.handlePodUpdate(replaced, replacement)

	assert.Equal(t, "uid-early-a", derivedOwner(c, derivedAddrKey("10.30.0.1")))
	assert.Equal(t, "uid-early-a", derivedOwner(c, derivedPodIPKey("10.30.0.1")))
	assert.Equal(t, "uid-early-a", derivedOwner(c, derivedUIDKey("uid-early-a")))
	assert.Equal(t, "uid-early-b", derivedOwner(c, derivedUIDKey("uid-early-b")))
	assert.Equal(t, "uid-early-b", derivedOwner(c, derivedContainerKey("early-b")))

	c.deleteLoopProcessing(time.Hour)
	assert.Equal(t, "uid-early-a", derivedOwner(c, derivedAddrKey("10.30.0.1")))

	c.deleteLoopProcessing(0)
	derivedGone(t, c, derivedAddrKey("10.30.0.1"), derivedPodIPKey("10.30.0.1"), derivedUIDKey("uid-early-a"), derivedContainerKey("early-a"))
	assert.Equal(t, "uid-early-b", derivedOwner(c, derivedUIDKey("uid-early-b")))
	assert.Equal(t, "uid-early-b", derivedOwner(c, derivedContainerKey("early-b")))
}

// An identifier of the replaced pod that another pod holds is not the replaced pod's to retire: the
// delete queues only what the cache resolves to the replaced pod's UID.
func TestDerivedThirdPodKeepsIdentifier(t *testing.T) {
	t.Run("a later-started pod took the address", derivedThirdLater)
	t.Run("a pod that started at the same instant took the address", derivedThirdSameInstant)
	t.Run("an earlier pod of the same name kept the address", derivedThirdSameName)
	t.Run("a later-started pod took the team label", derivedThirdTeam)
}

func derivedThirdLater(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-third-a", "web-0", "10.31.0.1", 100, "third-a")
	other := derivedPod("uid-third-c", "web-9", "10.31.0.1", 150, "third-c")
	replacement := derivedPod("uid-third-b", "web-0", "10.31.0.2", 200, "third-b")
	c.handlePodAdd(replaced)
	c.handlePodAdd(other)
	require.Equal(t, "uid-third-c", derivedOwner(c, derivedAddrKey("10.31.0.1")))

	c.handlePodUpdate(replaced, replacement)
	c.deleteLoopProcessing(0)

	assert.Equal(t, "uid-third-c", derivedOwner(c, derivedAddrKey("10.31.0.1")))
	assert.Equal(t, "uid-third-c", derivedOwner(c, derivedPodIPKey("10.31.0.1")))
	assert.Equal(t, "uid-third-c", derivedOwner(c, derivedContainerKey("third-c")))
	assert.Equal(t, "uid-third-b", derivedOwner(c, derivedAddrKey("10.31.0.2")))
	derivedGone(t, c, derivedUIDKey("uid-third-a"), derivedContainerKey("third-a"))
}

func derivedThirdSameInstant(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-even-a", "web-0", "10.47.0.1", 100, "even-a")
	other := derivedPod("uid-even-c", "web-9", "10.47.0.1", 100, "even-c")
	replacement := derivedPod("uid-even-b", "web-0", "10.47.0.2", 200, "even-b")
	c.handlePodAdd(replaced)
	c.handlePodAdd(other)
	require.Equal(t, "uid-even-c", derivedOwner(c, derivedAddrKey("10.47.0.1")))

	c.handlePodUpdate(replaced, replacement)
	c.deleteLoopProcessing(0)

	derivedResolves(t, c, "uid-even-c", derivedAddrKey("10.47.0.1"), derivedPodIPKey("10.47.0.1"), derivedContainerKey("even-c"))
	derivedGone(t, c, derivedUIDKey("uid-even-a"), derivedContainerKey("even-a"))
}

func derivedThirdSameName(t *testing.T) {
	c := derivedClient(t)
	earlier := derivedPod("uid-name-0", "web-0", "10.44.0.1", 50, "name-0")
	replaced := derivedPod("uid-name-1", "web-0", "10.44.0.1", 10, "name-1")
	replacement := derivedPod("uid-name-2", "web-0", "10.44.0.2", 300, "name-2")
	c.handlePodAdd(earlier)
	c.handlePodAdd(replaced)
	require.Equal(t, "uid-name-0", derivedOwner(c, derivedAddrKey("10.44.0.1")))

	c.handlePodUpdate(replaced, replacement)
	c.deleteLoopProcessing(0)

	derivedResolves(t, c, "uid-name-0",
		derivedAddrKey("10.44.0.1"), derivedPodIPKey("10.44.0.1"), derivedUIDKey("uid-name-0"), derivedContainerKey("name-0"))
	derivedGone(t, c, derivedUIDKey("uid-name-1"), derivedContainerKey("name-1"))
	derivedResolves(t, c, "uid-name-2", derivedUIDKey("uid-name-2"), derivedAddrKey("10.44.0.2"))
}

func derivedThirdTeam(t *testing.T) {
	c := derivedTeamClient(t)
	replaced := derivedPod("uid-team-a", "web-0", "10.46.0.1", 100, "team-a")
	replaced.Labels["team"] = "red"
	other := derivedPod("uid-team-c", "web-9", "10.46.0.9", 150, "team-c")
	other.Labels["team"] = "red"
	replacement := derivedPod("uid-team-b", "web-0", "10.46.0.2", 200, "team-b")
	replacement.Labels["team"] = "blue"
	c.handlePodAdd(replaced)
	c.handlePodAdd(other)
	require.Equal(t, "uid-team-c", derivedOwner(c, derivedTeamKey("red")))

	c.handlePodUpdate(replaced, replacement)
	c.deleteLoopProcessing(0)

	assert.Equal(t, "uid-team-c", derivedOwner(c, derivedTeamKey("red")))
	assert.Equal(t, "uid-team-b", derivedOwner(c, derivedTeamKey("blue")))
	derivedGone(t, c, derivedUIDKey("uid-team-a"), derivedAddrKey("10.46.0.1"), derivedContainerKey("team-a"))
}

// A delete retires what the cache holds for the old UID, not what the old object in the event
// carries, and every identifier the cached pod holds, one per container among them.
func TestDerivedCachedPodDecidesWhatIsRetired(t *testing.T) {
	t.Run("the event carries an older view of the pod", derivedCachedOlderView)
	t.Run("the replaced pod runs two containers", derivedCachedTwoContainers)
}

// Here the event carries an older view of the pod, from before it had an address.
func derivedCachedOlderView(t *testing.T) {
	c := derivedClient(t)
	running := derivedPod("uid-cache-a", "web-0", "10.32.0.1", 100, "cache-a")
	pending := derivedPod("uid-cache-a", "web-0", "", 100, "")
	replacement := derivedPod("uid-cache-b", "web-0", "10.32.0.2", 200, "cache-b")
	c.handlePodAdd(running)
	c.handlePodUpdate(pending, replacement)

	assert.Equal(t, "uid-cache-a", derivedOwner(c, derivedAddrKey("10.32.0.1")))
	c.deleteLoopProcessing(0)
	derivedGone(t, c, derivedAddrKey("10.32.0.1"), derivedPodIPKey("10.32.0.1"), derivedContainerKey("cache-a"), derivedUIDKey("uid-cache-a"))
	assert.Equal(t, "uid-cache-b", derivedOwner(c, derivedUIDKey("uid-cache-b")))
	assert.Equal(t, "uid-cache-b", derivedOwner(c, derivedAddrKey("10.32.0.2")))
}

func derivedCachedTwoContainers(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-pair-a", "web-0", "10.48.0.1", 100, "pair-a1")
	replaced.Status.ContainerStatuses = append(replaced.Status.ContainerStatuses,
		api_v1.ContainerStatus{Name: "side", ContainerID: "containerd://pair-a2"})
	replacement := derivedPod("uid-pair-b", "web-0", "10.48.0.2", 200, "pair-b")
	c.handlePodAdd(replaced)
	require.Equal(t, "uid-pair-a", derivedOwner(c, derivedContainerKey("pair-a2")))

	c.handlePodUpdate(replaced, replacement)
	c.deleteLoopProcessing(0)

	derivedGone(t, c, derivedContainerKey("pair-a1"), derivedContainerKey("pair-a2"),
		derivedUIDKey("uid-pair-a"), derivedAddrKey("10.48.0.1"))
	derivedResolves(t, c, "uid-pair-b", derivedUIDKey("uid-pair-b"), derivedContainerKey("pair-b"))
}

// The replacement is deleted before the grace period of the replaced pod has elapsed.
func TestDerivedReplacementDeletedInsideGrace(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-gone-a", "web-0", "10.33.0.1", 100, "gone-a")
	replacement := derivedPod("uid-gone-b", "web-0", "10.33.0.2", 200, "gone-b")
	c.handlePodAdd(replaced)
	c.handlePodUpdate(replaced, replacement)
	c.handlePodDelete(replacement)

	c.deleteLoopProcessing(time.Hour)
	assert.Equal(t, "uid-gone-a", derivedOwner(c, derivedUIDKey("uid-gone-a")))
	assert.Equal(t, "uid-gone-b", derivedOwner(c, derivedUIDKey("uid-gone-b")))

	c.deleteLoopProcessing(0)
	derivedGone(t, c,
		derivedUIDKey("uid-gone-a"), derivedAddrKey("10.33.0.1"), derivedContainerKey("gone-a"),
		derivedUIDKey("uid-gone-b"), derivedAddrKey("10.33.0.2"), derivedContainerKey("gone-b"))
}

// The replacement is resynced, unchanged, before the grace period of the replaced pod has elapsed.
func TestDerivedResyncInsideGrace(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-sync-a", "web-0", "10.34.0.1", 100, "sync-a")
	replacement := derivedPod("uid-sync-b", "web-0", "10.34.0.2", 200, "sync-b")
	c.handlePodAdd(replaced)
	c.handlePodUpdate(replaced, replacement)
	c.handlePodUpdate(replacement, replacement.DeepCopy())

	c.deleteLoopProcessing(0)
	derivedGone(t, c, derivedUIDKey("uid-sync-a"), derivedAddrKey("10.34.0.1"), derivedContainerKey("sync-a"))
	assert.Equal(t, "uid-sync-b", derivedOwner(c, derivedUIDKey("uid-sync-b")))
	assert.Equal(t, "uid-sync-b", derivedOwner(c, derivedAddrKey("10.34.0.2")))
}

// The replacement is itself replaced, once or more, before the grace period of the first pod has
// elapsed: every replaced pod keeps resolving until the delete loop runs, and then none does.
func TestDerivedSecondReplacementInsideGrace(t *testing.T) {
	t.Run("three pods", derivedChainThree)
	t.Run("four pods", derivedChainFour)
	t.Run("the third pod takes back the first address", derivedChainTakeBack)
}

func derivedChainThree(t *testing.T) {
	c := derivedClient(t)
	first := derivedPod("uid-chain-a", "web-0", "10.35.0.1", 100, "chain-a")
	second := derivedPod("uid-chain-b", "web-0", "10.35.0.2", 200, "chain-b")
	third := derivedPod("uid-chain-c", "web-0", "10.35.0.3", 300, "chain-c")
	c.handlePodAdd(first)
	c.handlePodUpdate(first, second)
	c.handlePodUpdate(second, third)

	derivedResolves(t, c, "uid-chain-a", derivedUIDKey("uid-chain-a"), derivedAddrKey("10.35.0.1"), derivedContainerKey("chain-a"))
	derivedResolves(t, c, "uid-chain-b", derivedUIDKey("uid-chain-b"), derivedAddrKey("10.35.0.2"), derivedContainerKey("chain-b"))

	c.deleteLoopProcessing(0)
	derivedGone(t, c,
		derivedUIDKey("uid-chain-a"), derivedAddrKey("10.35.0.1"), derivedContainerKey("chain-a"),
		derivedUIDKey("uid-chain-b"), derivedAddrKey("10.35.0.2"), derivedContainerKey("chain-b"))
	assert.Equal(t, "uid-chain-c", derivedOwner(c, derivedUIDKey("uid-chain-c")))
	assert.Equal(t, "uid-chain-c", derivedOwner(c, derivedAddrKey("10.35.0.3")))
}

func derivedChainFour(t *testing.T) {
	c := derivedClient(t)
	pods := []*api_v1.Pod{
		derivedPod("uid-four-a", "web-0", "10.49.0.1", 100, "four-a"),
		derivedPod("uid-four-b", "web-0", "10.49.0.2", 200, "four-b"),
		derivedPod("uid-four-c", "web-0", "10.49.0.3", 300, "four-c"),
		derivedPod("uid-four-d", "web-0", "10.49.0.4", 400, "four-d"),
	}
	c.handlePodAdd(pods[0])
	for i := 1; i < len(pods); i++ {
		c.handlePodUpdate(pods[i-1], pods[i])
	}

	c.deleteLoopProcessing(0)
	derivedGone(t, c,
		derivedUIDKey("uid-four-a"), derivedAddrKey("10.49.0.1"), derivedContainerKey("four-a"),
		derivedUIDKey("uid-four-b"), derivedAddrKey("10.49.0.2"), derivedContainerKey("four-b"),
		derivedUIDKey("uid-four-c"), derivedAddrKey("10.49.0.3"), derivedContainerKey("four-c"))
	derivedResolves(t, c, "uid-four-d", derivedUIDKey("uid-four-d"), derivedAddrKey("10.49.0.4"), derivedContainerKey("four-d"))
}

func derivedChainTakeBack(t *testing.T) {
	c := derivedClient(t)
	first := derivedPod("uid-back-a", "web-0", "10.50.0.1", 100, "back-a")
	second := derivedPod("uid-back-b", "web-0", "10.50.0.2", 200, "back-b")
	third := derivedPod("uid-back-c", "web-0", "10.50.0.1", 300, "back-c")
	c.handlePodAdd(first)
	c.handlePodUpdate(first, second)
	c.handlePodUpdate(second, third)

	c.deleteLoopProcessing(0)
	derivedResolves(t, c, "uid-back-c",
		derivedAddrKey("10.50.0.1"), derivedPodIPKey("10.50.0.1"), derivedUIDKey("uid-back-c"), derivedContainerKey("back-c"))
	derivedGone(t, c,
		derivedUIDKey("uid-back-a"), derivedContainerKey("back-a"),
		derivedUIDKey("uid-back-b"), derivedAddrKey("10.50.0.2"), derivedContainerKey("back-b"))
}

// derivedParked reports whether some goroutine with (*WatchClient).fn on its stack is waiting to
// acquire a lock.
// derivedStack is the one buffer derivedParked fills; only the test goroutine reads it.
var derivedStack = make([]byte, 1<<20)

func derivedParked(fn string) bool {
	n := goruntime.Stack(derivedStack, true)
	for _, block := range strings.Split(string(derivedStack[:n]), "\n\n") {
		header, frames, found := strings.Cut(block, "\n")
		if !found || !strings.Contains(frames, "(*WatchClient)."+fn+"(") {
			continue
		}
		// Only a goroutine waiting inside the read-write lock's Lock is queued behind the lock. A
		// goroutine waiting on anything else, such as a runtime semaphore while the collector
		// starts, has not reached the lock yet.
		if strings.Contains(frames, "sync.(*RWMutex).Lock(") &&
			(strings.Contains(header, "Lock") || strings.Contains(header, "semacquire")) {
			return true
		}
	}
	return false
}

// derivedWaitUntil polls cond until it holds. It gives up early once done is closed, because the
// goroutine it waits for has then finished without ever waiting.
func derivedWaitUntil(cond func() bool, done <-chan struct{}) bool {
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

// derivedFinished reports whether done is closed.
func derivedFinished(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// derivedWhileSweepWaits runs call on one goroutine and deleteLoopProcessing(0) on another and
// forces one interleaving: the test holds a read lock, so the call waits for the write lock inside
// handler; the delete loop starts next and waits behind it; releasing the read lock lets the call
// take the write lock before the delete loop does.
func derivedWhileSweepWaits(t *testing.T, c *WatchClient, handler string, call func()) {
	t.Helper()
	c.m.RLock()
	released := false
	defer func() {
		if !released {
			c.m.RUnlock()
		}
	}()
	callDone := make(chan struct{})
	go func() {
		defer close(callDone)
		call()
	}()
	if !derivedWaitUntil(func() bool { return derivedParked(handler) }, callDone) {
		// The call finished without waiting for the write lock, so no interleaving can be forced
		// and the sequence is the call followed by one delete loop run.
		require.True(t, derivedFinished(callDone), "%s neither waited for the write lock nor finished", handler)
		c.m.RUnlock()
		released = true
		c.deleteLoopProcessing(0)
		return
	}
	sweepDone := make(chan struct{})
	go func() {
		defer close(sweepDone)
		c.deleteLoopProcessing(0)
	}()
	if !derivedWaitUntil(func() bool { return derivedParked("deleteLoopProcessing") }, sweepDone) {
		require.True(t, derivedFinished(sweepDone), "the delete loop neither waited for the write lock nor finished")
	}
	c.m.RUnlock()
	released = true
	<-callDone
	<-sweepDone
}

// A delete loop run that is waiting for the lock while another pod takes over the replaced pod's
// address: the run must not remove what that pod now holds.
func TestDerivedSweepOverlappingAdd(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-race-a", "web-0", "10.36.0.1", 100, "race-a")
	replacement := derivedPod("uid-race-b", "web-0", "10.36.0.2", 200, "race-b")
	newcomer := derivedPod("uid-race-c", "web-7", "10.36.0.1", 300, "race-c")
	c.handlePodAdd(replaced)
	c.handlePodUpdate(replaced, replacement)

	derivedWhileSweepWaits(t, c, "handlePodAdd", func() { c.handlePodAdd(newcomer) })

	assert.Equal(t, "uid-race-c", derivedOwner(c, derivedAddrKey("10.36.0.1")))
	assert.Equal(t, "uid-race-c", derivedOwner(c, derivedPodIPKey("10.36.0.1")))
	assert.Equal(t, "uid-race-b", derivedOwner(c, derivedUIDKey("uid-race-b")))
	derivedGone(t, c, derivedUIDKey("uid-race-a"), derivedContainerKey("race-a"))
}

// A delete loop run that is waiting for the lock while the replaced pod is added again: whichever
// runs first, the pod that was added again resolves under every identifier it holds.
func TestDerivedSweepOverlappingReactivation(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-again-a", "web-0", "10.37.0.1", 100, "again-a")
	replacement := derivedPod("uid-again-b", "web-0", "10.37.0.2", 200, "again-b")
	c.handlePodAdd(replaced)
	c.handlePodUpdate(replaced, replacement)

	derivedWhileSweepWaits(t, c, "handlePodAdd", func() { c.handlePodAdd(replaced.DeepCopy()) })

	derivedResolves(t, c, "uid-again-a",
		derivedUIDKey("uid-again-a"), derivedAddrKey("10.37.0.1"), derivedPodIPKey("10.37.0.1"), derivedContainerKey("again-a"))
	derivedResolves(t, c, "uid-again-b", derivedUIDKey("uid-again-b"), derivedAddrKey("10.37.0.2"), derivedContainerKey("again-b"))
}

// A delete loop run that is waiting for the lock while the replacement is itself replaced by a pod
// that takes back the first pod's address: whichever runs first, that pod keeps the address.
func TestDerivedSweepOverlappingSecondReplacement(t *testing.T) {
	c := derivedClient(t)
	first := derivedPod("uid-turn-a", "web-0", "10.38.0.1", 100, "turn-a")
	second := derivedPod("uid-turn-b", "web-0", "10.38.0.2", 200, "turn-b")
	third := derivedPod("uid-turn-c", "web-0", "10.38.0.1", 300, "turn-c")
	c.handlePodAdd(first)
	c.handlePodUpdate(first, second)

	derivedWhileSweepWaits(t, c, "handlePodUpdate", func() { c.handlePodUpdate(second, third) })

	derivedResolves(t, c, "uid-turn-c",
		derivedAddrKey("10.38.0.1"), derivedPodIPKey("10.38.0.1"), derivedUIDKey("uid-turn-c"), derivedContainerKey("turn-c"))
	derivedGone(t, c, derivedUIDKey("uid-turn-a"), derivedContainerKey("turn-a"))
}

// A replacement without an address yet: the replaced pod keeps its address until the delete loop
// retires it, and the replacement resolves under its UID and container at once.
func TestDerivedAddresslessReplacement(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-bare-a", "web-0", "10.40.0.1", 100, "bare-a")
	replacement := derivedPod("uid-bare-b", "web-0", "", 200, "bare-b")
	c.handlePodAdd(replaced)
	c.handlePodUpdate(replaced, replacement)

	derivedResolves(t, c, "uid-bare-a", derivedAddrKey("10.40.0.1"), derivedPodIPKey("10.40.0.1"), derivedUIDKey("uid-bare-a"))
	derivedResolves(t, c, "uid-bare-b", derivedUIDKey("uid-bare-b"), derivedContainerKey("bare-b"))

	c.deleteLoopProcessing(time.Hour)
	derivedResolves(t, c, "uid-bare-a", derivedAddrKey("10.40.0.1"), derivedPodIPKey("10.40.0.1"))
	derivedResolves(t, c, "uid-bare-b", derivedUIDKey("uid-bare-b"))
}

// A replaced pod that never had an address: its delete still retires its UID and its container.
func TestDerivedReplacedPodWithoutAddress(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-none-a", "web-0", "", 100, "none-a")
	replacement := derivedPod("uid-none-b", "web-0", "10.41.0.2", 200, "none-b")
	c.handlePodAdd(replaced)
	require.Equal(t, "uid-none-a", derivedOwner(c, derivedContainerKey("none-a")))

	c.handlePodUpdate(replaced, replacement)
	c.deleteLoopProcessing(0)

	derivedGone(t, c, derivedUIDKey("uid-none-a"), derivedContainerKey("none-a"))
	derivedResolves(t, c, "uid-none-b", derivedUIDKey("uid-none-b"), derivedAddrKey("10.41.0.2"), derivedContainerKey("none-b"))
}

// A replacement on the host network holds no address identifier of its own, and the replaced pod's
// identifiers are retired as its delete retires them.
func TestDerivedHostNetworkReplacement(t *testing.T) {
	c := derivedClient(t)
	replaced := derivedPod("uid-host-a", "web-0", "10.42.0.1", 100, "host-a")
	replacement := derivedPod("uid-host-b", "web-0", "10.42.0.9", 200, "host-b")
	replacement.Spec.HostNetwork = true
	c.handlePodAdd(replaced)
	c.handlePodUpdate(replaced, replacement)
	derivedResolves(t, c, "uid-host-b", derivedUIDKey("uid-host-b"), derivedContainerKey("host-b"))

	c.deleteLoopProcessing(0)
	derivedGone(t, c,
		derivedUIDKey("uid-host-a"), derivedAddrKey("10.42.0.1"), derivedPodIPKey("10.42.0.1"), derivedContainerKey("host-a"),
		derivedAddrKey("10.42.0.9"))
	derivedResolves(t, c, "uid-host-b", derivedUIDKey("uid-host-b"), derivedContainerKey("host-b"))
}

// The replaced pod was never cached and a pod of its name runs in another namespace: neither the
// delete of the replaced pod nor the add of its replacement touches that pod.
func TestDerivedUnknownPodKeepsNamesake(t *testing.T) {
	c := derivedClient(t)
	namesake := derivedPod("uid-twin-z", "web-0", "10.43.0.9", 100, "twin-z")
	namesake.Namespace = "audit"
	replaced := derivedPod("uid-twin-a", "web-0", "10.43.0.1", 100, "twin-a")
	replacement := derivedPod("uid-twin-b", "web-0", "10.43.0.2", 200, "twin-b")
	c.handlePodAdd(namesake)

	c.handlePodUpdate(replaced, replacement)
	c.deleteLoopProcessing(0)

	derivedResolves(t, c, "uid-twin-z",
		derivedUIDKey("uid-twin-z"), derivedAddrKey("10.43.0.9"), derivedPodIPKey("10.43.0.9"), derivedContainerKey("twin-z"))
	derivedResolves(t, c, "uid-twin-b", derivedUIDKey("uid-twin-b"), derivedAddrKey("10.43.0.2"), derivedContainerKey("twin-b"))
}
