// FORGE-CANARY-BEGIN
// FORGE-CANARY-SLOT-1: d6e770f6dbd6e1f029576bec43a2c3004dad4e7cc78f336bc08eb8d972a3656c
// FORGE-CANARY-SLOT-2: da1d4a7c92c6683d4062412de36802d6b12f27b0abade11cd7fe171252ebecfd
// FORGE-CANARY-SLOT-3: 817fb6de219614f225e28676754105847f1fd8dc72131d6dc8388ae8691b0b07
// FORGE-CANARY-SLOT-4: 39a35dff8f94f6f3bfa8bc9c95301aaffc12baf728184b7288e1cc7fcd89f917
// FORGE-CANARY-END

package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api_v1 "k8s.io/api/core/v1"
	meta_v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// recreateEntry is what a workload lookup reports: the cached UID, the name, and the value
// extracted from the object's team label.
type recreateEntry struct {
	uid, name, team string
}

// recreateKind drives one UID-keyed workload cache through its informer handlers and reads
// it back through the client's lookup method for that kind.
type recreateKind struct {
	name   string
	from   string
	add    func(*WatchClient, any)
	update func(*WatchClient, any, any)
	lookup func(*WatchClient, string) (recreateEntry, bool)
}

func recreateKinds() []recreateKind {
	return []recreateKind{
		{"Deployment", MetadataFromDeployment, (*WatchClient).handleDeploymentAdd, (*WatchClient).handleDeploymentUpdate,
			func(c *WatchClient, uid string) (recreateEntry, bool) {
				got, ok := c.GetDeployment(uid)
				if !ok {
					return recreateEntry{}, false
				}
				return recreateEntry{got.UID, got.Name, got.Attributes["team"]}, true
			}},
		{"StatefulSet", MetadataFromStatefulSet, (*WatchClient).handleStatefulSetAdd, (*WatchClient).handleStatefulSetUpdate,
			func(c *WatchClient, uid string) (recreateEntry, bool) {
				got, ok := c.GetStatefulSet(uid)
				if !ok {
					return recreateEntry{}, false
				}
				return recreateEntry{got.UID, got.Name, got.Attributes["team"]}, true
			}},
		{"DaemonSet", MetadataFromDaemonSet, (*WatchClient).handleDaemonSetAdd, (*WatchClient).handleDaemonSetUpdate,
			func(c *WatchClient, uid string) (recreateEntry, bool) {
				got, ok := c.GetDaemonSet(uid)
				if !ok {
					return recreateEntry{}, false
				}
				return recreateEntry{got.UID, got.Name, got.Attributes["team"]}, true
			}},
		{"Job", MetadataFromJob, (*WatchClient).handleJobAdd, (*WatchClient).handleJobUpdate,
			func(c *WatchClient, uid string) (recreateEntry, bool) {
				got, ok := c.GetJob(uid)
				if !ok {
					return recreateEntry{}, false
				}
				return recreateEntry{got.UID, got.Name, got.Attributes["team"]}, true
			}},
		{"CronJob", MetadataFromCronJob, (*WatchClient).handleCronJobAdd, (*WatchClient).handleCronJobUpdate,
			func(c *WatchClient, uid string) (recreateEntry, bool) {
				got, ok := c.GetCronJob(uid)
				if !ok {
					return recreateEntry{}, false
				}
				return recreateEntry{got.UID, got.Name, got.Attributes["team"]}, true
			}},
		{"HPA", MetadataFromHPA, (*WatchClient).handleHPAAdd, (*WatchClient).handleHPAUpdate,
			func(c *WatchClient, uid string) (recreateEntry, bool) {
				got, ok := c.GetHPA(uid)
				if !ok {
					return recreateEntry{}, false
				}
				return recreateEntry{got.UID, got.Name, got.Attributes["team"]}, true
			}},
		{"ReplicaSet", MetadataFromReplicaSet, (*WatchClient).handleReplicaSetAdd, (*WatchClient).handleReplicaSetUpdate,
			func(c *WatchClient, uid string) (recreateEntry, bool) {
				got, ok := c.GetReplicaSet(uid)
				if !ok {
					return recreateEntry{}, false
				}
				return recreateEntry{got.UID, got.Name, got.Attributes["team"]}, true
			}},
	}
}

func recreateObject(namespace, name, uid, team string) *meta_v1.PartialObjectMetadata {
	object := &meta_v1.PartialObjectMetadata{
		ObjectMeta: meta_v1.ObjectMeta{Namespace: namespace, Name: name, UID: types.UID(uid)},
	}
	if team != "" {
		object.Labels = map[string]string{"team": team}
	}
	return object
}

// recreatePod builds pod web-0 in namespace shop with one container; an empty address
// gives a pod that is still pending.
func recreatePod(uid, ip, containerID string) *api_v1.Pod {
	pod := kubeletTestPod(uid, "web-0", "shop", "node-a", ip, map[string]string{"app": "web"})
	pod.Status.ContainerStatuses = []api_v1.ContainerStatus{{
		Name:        "app",
		ContainerID: "containerd://" + containerID,
	}}
	if ip == "" {
		pod.Status.Phase = api_v1.PodPending
	}
	return &pod
}

// recreateClient associates pods by connection address, by UID, and by container ID, and
// extracts the team label of every workload kind.
func recreateClient(t *testing.T) *WatchClient {
	c, _ := newTestClient(t)
	rules := ExtractionRules{ContainerID: true}
	for _, kind := range recreateKinds() {
		rules.Labels = append(rules.Labels, FieldExtractionRule{Name: "team", Key: "team", From: kind.from})
	}
	c.Rules = rules
	c.Associations = append(c.Associations, Association{
		Sources: []AssociationSource{{From: ResourceSource, Name: "container.id"}},
	})
	return c
}

func recreateUIDKey(uid string) PodIdentifier {
	return newPodIdentifier(ResourceSource, "k8s.pod.uid", uid)
}

// recreateKeys lists every identifier a pod built by recreatePod is cached under.
func recreateKeys(uid, ip, containerID string) []PodIdentifier {
	keys := []PodIdentifier{recreateUIDKey(uid), newPodIdentifier(ResourceSource, "container.id", containerID)}
	if ip != "" {
		keys = append(keys, newPodIdentifier(ConnectionSource, "", ip), newPodIdentifier(ResourceSource, "k8s.pod.ip", ip))
	}
	return keys
}

// recreateOwner returns the UID of the pod an identifier resolves to, or "" for none.
func recreateOwner(c *WatchClient, id PodIdentifier) string {
	if pod, ok := c.GetPod(id); ok {
		return pod.PodUID
	}
	return ""
}

// A pod update whose UIDs differ is a replacement even when the replacement keeps the address and
// the container, or has no address yet: the replaced pod's UID is forgotten as its delete forgets it.
func TestRecreateIsDecidedByUIDAlone(t *testing.T) {
	cases := []struct{ name, beforeCID, afterIP, afterCID string }{
		{"same address and container", "c-same", "10.1.0.7", "c-same"},
		{"replacement has no address yet", "c-before", "", "c-after"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := recreateClient(t)
			before := recreatePod("uid-before", "10.1.0.7", tc.beforeCID)
			c.handlePodAdd(before)
			c.handlePodUpdate(before, recreatePod("uid-after", tc.afterIP, tc.afterCID))
			c.deleteLoopProcessing(0)
			assert.Empty(t, recreateOwner(c, recreateUIDKey("uid-before")))
			for _, id := range []PodIdentifier{
				newPodIdentifier(ConnectionSource, "", "10.1.0.7"),
				newPodIdentifier(ResourceSource, "k8s.pod.ip", "10.1.0.7"),
			} {
				assert.NotEqual(t, "uid-before", recreateOwner(c, id), "the replaced pod still owns %v", id)
			}
		})
	}
}

// Every workload kind cached under its UID drops the replaced UID once the update returns, as the
// kind's delete handler would.
func TestRecreateEvictsReplacedWorkloadUID(t *testing.T) {
	for _, kind := range recreateKinds() {
		t.Run(kind.name, func(t *testing.T) {
			c := recreateClient(t)
			before := recreateObject("shop", "web", "uid-before", "")
			kind.add(c, before)
			_, cached := kind.lookup(c, "uid-before")
			require.True(t, cached)

			kind.update(c, before, recreateObject("shop", "web", "uid-after", ""))
			_, found := kind.lookup(c, "uid-before")
			assert.False(t, found)
		})
	}
}

// The replacing workload is cached as the kind's add handler caches it, from its own name and
// labels, whether or not the replaced object was cached.
func TestRecreateCachesReplacementWorkload(t *testing.T) {
	for _, kind := range recreateKinds() {
		t.Run(kind.name, func(t *testing.T) {
			for _, seen := range []bool{true, false} {
				c := recreateClient(t)
				before := recreateObject("shop", "web", "uid-before", "red")
				if seen {
					kind.add(c, before)
				}
				kind.update(c, before, recreateObject("shop", "web", "uid-after", "blue"))
				got, found := kind.lookup(c, "uid-after")
				require.True(t, found, "replaced object cached first: %t", seen)
				assert.Equal(t, recreateEntry{"uid-after", "web", "blue"}, got, "replaced object cached first: %t", seen)
			}
		})
	}
}

// A replacement removes nothing but the replaced object, so a same-named object of another
// namespace and another object of the namespace stay cached.
func TestRecreateKeepsOtherWorkloads(t *testing.T) {
	for _, kind := range recreateKinds() {
		t.Run(kind.name, func(t *testing.T) {
			c := recreateClient(t)
			before := recreateObject("shop", "web", "uid-before", "")
			kind.add(c, recreateObject("staging", "web", "uid-twin", ""))
			kind.add(c, recreateObject("shop", "api", "uid-other", ""))
			kind.add(c, before)
			kind.update(c, before, recreateObject("shop", "web", "uid-after", ""))
			for _, uid := range []string{"uid-twin", "uid-other"} {
				got, found := kind.lookup(c, uid)
				assert.True(t, found, uid)
				assert.Equal(t, uid, got.uid)
			}
		})
		// The delete of an object the client never cached removes nothing, so neither does a
		// replacement of one; and the add of an object already cached removes nothing either.
		t.Run(kind.name+" replaced object never cached", func(t *testing.T) {
			c := recreateClient(t)
			kind.add(c, recreateObject("staging", "web", "uid-twin", ""))
			kind.add(c, recreateObject("audit", "web", "uid-twin-2", ""))
			kind.update(c, recreateObject("shop", "web", "uid-before", ""), recreateObject("shop", "web", "uid-after", ""))
			for _, uid := range []string{"uid-twin", "uid-twin-2"} {
				got, found := kind.lookup(c, uid)
				assert.True(t, found, uid)
				assert.Equal(t, uid, got.uid)
			}
		})
		t.Run(kind.name+" replacement already cached", func(t *testing.T) {
			c := recreateClient(t)
			before := recreateObject("shop", "web", "uid-before", "")
			after := recreateObject("shop", "web", "uid-after", "")
			kind.add(c, recreateObject("staging", "web", "uid-twin", ""))
			kind.add(c, before)
			kind.add(c, after)
			kind.update(c, before, after)
			got, found := kind.lookup(c, "uid-twin")
			assert.True(t, found, "uid-twin")
			assert.Equal(t, "uid-twin", got.uid)
		})
	}
}

// An update that keeps the UID is not a replacement: the entry is refreshed, and the pod keeps
// resolving under its UID and current identifiers after later delete loop runs.
func TestSameUIDUpdateIsNotReplacement(t *testing.T) {
	for _, kind := range recreateKinds() {
		t.Run(kind.name, func(t *testing.T) {
			c := recreateClient(t)
			current := recreateObject("shop", "web", "uid-same", "red")
			kind.add(c, current)
			kind.update(c, current, recreateObject("shop", "web", "uid-same", "blue"))
			got, found := kind.lookup(c, "uid-same")
			assert.True(t, found)
			assert.Equal(t, recreateEntry{"uid-same", "web", "blue"}, got)
		})
	}
	cases := []struct{ name, beforeIP, afterIP string }{
		{"labels change", "10.1.0.7", "10.1.0.7"},
		{"address change", "10.1.0.7", "10.1.0.9"},
		{"address assigned", "", "10.1.0.9"},
	}
	for _, tc := range cases {
		t.Run("Pod "+tc.name, func(t *testing.T) {
			c := recreateClient(t)
			current := recreatePod("uid-same", tc.beforeIP, "c-same")
			c.handlePodAdd(current)
			changed := recreatePod("uid-same", tc.afterIP, "c-same")
			changed.Labels = map[string]string{"app": "web", "revision": "2"}
			c.handlePodUpdate(current, changed)
			c.deleteLoopProcessing(0)
			for _, id := range recreateKeys("uid-same", tc.afterIP, "c-same") {
				assert.Equal(t, "uid-same", recreateOwner(c, id), "%v", id)
			}
		})
	}
}
