// FORGE-CANARY-BEGIN
// FORGE-CANARY-SLOT-1: d6e770f6dbd6e1f029576bec43a2c3004dad4e7cc78f336bc08eb8d972a3656c
// FORGE-CANARY-SLOT-2: da1d4a7c92c6683d4062412de36802d6b12f27b0abade11cd7fe171252ebecfd
// FORGE-CANARY-SLOT-3: 817fb6de219614f225e28676754105847f1fd8dc72131d6dc8388ae8691b0b07
// FORGE-CANARY-SLOT-4: 39a35dff8f94f6f3bfa8bc9c95301aaffc12baf728184b7288e1cc7fcd89f917
// FORGE-CANARY-END

package kube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	api_v1 "k8s.io/api/core/v1"
	meta_v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// swapFamily feeds one workload kind's informer handlers and reads back its whole cache as a
// map from cache key to the UID and the extracted team label recorded in the cached entry.
type swapFamily struct {
	kind    string
	from    string
	add     func(*WatchClient, any)
	update  func(*WatchClient, any, any)
	entries func(*WatchClient) map[string]string
}

func swapIndex[V any](cache map[string]V, read func(V) (string, map[string]string)) map[string]string {
	out := make(map[string]string, len(cache))
	for key, value := range cache {
		uid, attributes := read(value)
		out[key] = uid + "/" + attributes["team"]
	}
	return out
}

func swapFamilies() []swapFamily {
	return []swapFamily{
		{"Deployment", MetadataFromDeployment, (*WatchClient).handleDeploymentAdd, (*WatchClient).handleDeploymentUpdate, func(c *WatchClient) map[string]string {
			return swapIndex(c.Deployments, func(v *Deployment) (string, map[string]string) { return v.UID, v.Attributes })
		}},
		{"StatefulSet", MetadataFromStatefulSet, (*WatchClient).handleStatefulSetAdd, (*WatchClient).handleStatefulSetUpdate, func(c *WatchClient) map[string]string {
			return swapIndex(c.StatefulSets, func(v *StatefulSet) (string, map[string]string) { return v.UID, v.Attributes })
		}},
		{"DaemonSet", MetadataFromDaemonSet, (*WatchClient).handleDaemonSetAdd, (*WatchClient).handleDaemonSetUpdate, func(c *WatchClient) map[string]string {
			return swapIndex(c.DaemonSets, func(v *DaemonSet) (string, map[string]string) { return v.UID, v.Attributes })
		}},
		{"Job", MetadataFromJob, (*WatchClient).handleJobAdd, (*WatchClient).handleJobUpdate, func(c *WatchClient) map[string]string {
			return swapIndex(c.Jobs, func(v *Job) (string, map[string]string) { return v.UID, v.Attributes })
		}},
		{"CronJob", MetadataFromCronJob, (*WatchClient).handleCronJobAdd, (*WatchClient).handleCronJobUpdate, func(c *WatchClient) map[string]string {
			return swapIndex(c.CronJobs, func(v *CronJob) (string, map[string]string) { return v.UID, v.Attributes })
		}},
		{"HPA", MetadataFromHPA, (*WatchClient).handleHPAAdd, (*WatchClient).handleHPAUpdate, func(c *WatchClient) map[string]string {
			return swapIndex(c.HPAs, func(v *HPA) (string, map[string]string) { return v.UID, v.Attributes })
		}},
		{"ReplicaSet", MetadataFromReplicaSet, (*WatchClient).handleReplicaSetAdd, (*WatchClient).handleReplicaSetUpdate, func(c *WatchClient) map[string]string {
			return swapIndex(c.ReplicaSets, func(v *ReplicaSet) (string, map[string]string) { return v.UID, v.Attributes })
		}},
	}
}

func swapMeta(namespace, name, uid, team string) *meta_v1.PartialObjectMetadata {
	return &meta_v1.PartialObjectMetadata{
		ObjectMeta: meta_v1.ObjectMeta{Namespace: namespace, Name: name, UID: types.UID(uid), Labels: map[string]string{"team": team}},
	}
}

func TestWorkloadCachesFollowRecreatedObjects(t *testing.T) {
	for _, family := range swapFamilies() {
		t.Run(family.kind, func(t *testing.T) {
			c, _ := newTestClient(t)
			c.Rules = ExtractionRules{Labels: []FieldExtractionRule{{Name: "team", Key: "team", From: family.from}}}
			family.add(c, swapMeta("audit", "ledger", "7a01", "ops"))
			old := swapMeta("payments", "ledger", "7a02", "red")
			family.add(c, old)
			family.update(c, old, swapMeta("payments", "ledger", "7a03", "blue"))
			assert.Equal(t, map[string]string{"7a01": "7a01/ops", "7a03": "7a03/blue"}, family.entries(c), "recreate of a cached object")

			family.update(c, swapMeta("payments", "billing", "7a04", "red"), swapMeta("payments", "billing", "7a05", "green"))
			assert.Equal(t, map[string]string{"7a01": "7a01/ops", "7a03": "7a03/blue", "7a05": "7a05/green"}, family.entries(c), "recreate of an object never cached")

			family.update(c, swapMeta("audit", "ledger", "7a01", "ops"), swapMeta("audit", "ledger", "7a01", "gold"))
			assert.Equal(t, map[string]string{"7a01": "7a01/gold", "7a03": "7a03/blue", "7a05": "7a05/green"}, family.entries(c), "update that keeps the UID")
		})
	}
}

// swapClient associates pods by connection address and by the value of their revision label.
func swapClient(t *testing.T) *WatchClient {
	c, _ := newTestClient(t)
	c.Rules = ExtractionRules{
		Labels: []FieldExtractionRule{{Name: "app.revision", Key: "revision", From: MetadataFromPod}},
	}
	c.Associations = []Association{
		{Sources: []AssociationSource{{From: ConnectionSource}}},
		{Sources: []AssociationSource{{From: ResourceSource, Name: "app.revision"}}},
	}
	return c
}

func swapPod(uid, ip, revision string) *api_v1.Pod {
	start := meta_v1.NewTime(time.Unix(1700000000, 0))
	phase := api_v1.PodRunning
	if ip == "" {
		phase = api_v1.PodPending
	}
	return &api_v1.Pod{
		ObjectMeta: meta_v1.ObjectMeta{
			Name:      "ledger-0",
			Namespace: "payments",
			UID:       types.UID(uid),
			Labels:    map[string]string{"revision": revision},
		},
		Spec:   api_v1.PodSpec{NodeName: "node-b"},
		Status: api_v1.PodStatus{PodIP: ip, Phase: phase, StartTime: &start},
	}
}

// swapRows lists the cache rows a pod built by swapPod occupies, keyed to its UID.
func swapRows(rows map[PodIdentifier]string, uid, ip, revision string) map[PodIdentifier]string {
	out := make(map[PodIdentifier]string, len(rows)+4)
	for id, owner := range rows {
		out[id] = owner
	}
	out[PodIdentifier{PodIdentifierAttributeFromResourceAttribute("app.revision", revision)}] = uid
	out[PodIdentifier{PodIdentifierAttributeFromResourceAttribute("k8s.pod.uid", uid)}] = uid
	if ip != "" {
		out[PodIdentifier{PodIdentifierAttributeFromConnection(ip)}] = uid
		out[PodIdentifier{PodIdentifierAttributeFromResourceAttribute("k8s.pod.ip", ip)}] = uid
	}
	return out
}

// swapSnapshot maps every identifier in the pod cache to the UID of the pod it holds.
func swapSnapshot(c *WatchClient) map[PodIdentifier]string {
	out := make(map[PodIdentifier]string, len(c.Pods))
	for id, pod := range c.Pods {
		out[id] = pod.PodUID
	}
	return out
}

func TestPodCacheFollowsRecreatedPods(t *testing.T) {
	type pod struct{ uid, ip, revision string }
	cases := []struct {
		name          string
		seen          bool
		before, after pod
	}{
		{"address and revision change", true, pod{"5b01", "10.9.0.21", "r1"}, pod{"5b02", "10.9.0.22", "r2"}},
		{"address and revision kept", true, pod{"5b01", "10.9.0.21", "r1"}, pod{"5b02", "10.9.0.21", "r1"}},
		{"replacement has no address yet", true, pod{"5b01", "10.9.0.21", "r1"}, pod{"5b02", "", "r2"}},
		{"replaced pod never cached", false, pod{"5b01", "10.9.0.21", "r1"}, pod{"5b02", "10.9.0.22", "r2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := swapClient(t)
			before := swapPod(tc.before.uid, tc.before.ip, tc.before.revision)
			grace := map[PodIdentifier]string{}
			if tc.seen {
				c.handlePodAdd(before)
				grace = swapRows(grace, tc.before.uid, tc.before.ip, tc.before.revision)
			}
			c.handlePodUpdate(before, swapPod(tc.after.uid, tc.after.ip, tc.after.revision))
			grace = swapRows(grace, tc.after.uid, tc.after.ip, tc.after.revision)
			settled := swapRows(map[PodIdentifier]string{}, tc.after.uid, tc.after.ip, tc.after.revision)

			assert.Equal(t, grace, swapSnapshot(c), "right after the update")
			c.deleteLoopProcessing(time.Hour)
			assert.Equal(t, grace, swapSnapshot(c), "after a delete loop inside the grace period")
			c.deleteLoopProcessing(0)
			assert.Equal(t, settled, swapSnapshot(c), "after a delete loop past the grace period")
		})
	}
}

func TestPodCacheKeepsPodRefreshedUnderSameUID(t *testing.T) {
	cases := []struct{ name, beforeIP, afterIP, tier string }{
		{"labels change", "10.9.0.29", "10.9.0.29", "gold"},
		{"address change", "10.9.0.29", "10.9.0.30", ""},
		{"address assigned", "", "10.9.0.30", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := swapClient(t)
			current := swapPod("5b09", tc.beforeIP, "r9")
			c.handlePodAdd(current)
			refreshed := swapPod("5b09", tc.afterIP, "r9")
			if tc.tier != "" {
				refreshed.Labels["tier"] = tc.tier
			}
			c.handlePodUpdate(current, refreshed)
			c.deleteLoopProcessing(0)
			assert.Equal(t, swapRows(map[PodIdentifier]string{}, "5b09", tc.afterIP, "r9"), swapSnapshot(c))
		})
	}
}
