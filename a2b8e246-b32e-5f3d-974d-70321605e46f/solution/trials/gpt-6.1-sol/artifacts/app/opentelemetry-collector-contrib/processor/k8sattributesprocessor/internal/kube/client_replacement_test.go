// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package kube

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/stretchr/testify/require"
	api_v1 "k8s.io/api/core/v1"
	meta_v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// These tests deliberately compare observable values, not pointer identity or
// deletion bookkeeping. In particular, deleting a pod does not remove it until
// a sweep, and a queued deletion need not still own its identifier at that time.
func replacementCaches(c *WatchClient) []any {
	return []any{c.Pods, c.Deployments, c.StatefulSets, c.DaemonSets,
		c.Jobs, c.CronJobs, c.ReplicaSets, c.HPAs, c.Namespaces, c.Nodes}
}

func requireReplacementValue(t *testing.T, want, got any, context string) {
	t.Helper()
	// Implementations may add private bookkeeping even to cached values. Only
	// their exported fields participate in the observable result.
	option := cmpopts.IgnoreUnexported(Pod{}, PodContainers{}, Container{}, ContainerStatus{},
		Namespace{}, Node{}, Deployment{}, StatefulSet{}, DaemonSet{}, Job{}, CronJob{}, ReplicaSet{}, HPA{})
	if diff := cmp.Diff(want, got, option); diff != "" {
		t.Fatalf("%s differs (-reference +actual):\n%s", context, diff)
	}
}

func requireReplacementEqual(t *testing.T, want, got *WatchClient, podProbes ...PodIdentifier) {
	t.Helper()
	requireReplacementValue(t, replacementCaches(want), replacementCaches(got), "exported caches")
	for _, id := range podProbes {
		wp, wok := want.GetPod(id)
		gp, gok := got.GetPod(id)
		require.Equal(t, wok, gok, "GetPod(%v) presence", id)
		if wok {
			requireReplacementValue(t, wp, gp, fmt.Sprintf("GetPod(%v) value", id))
		}
	}
	for id := range want.Pods {
		wp, wok := want.GetPod(id)
		gp, gok := got.GetPod(id)
		require.Equal(t, wok, gok, "GetPod(%v) presence", id)
		if wok {
			requireReplacementValue(t, wp, gp, fmt.Sprintf("GetPod(%v) value", id))
		}
	}
	for _, kind := range replacementUIDKinds() {
		for _, uid := range []string{"old", "new", "third", "other", "missing"} {
			wv, wok := kind.get(want, uid)
			gv, gok := kind.get(got, uid)
			require.Equal(t, wok, gok, "%s.Get(%s) presence", kind.name, uid)
			if wok {
				requireReplacementValue(t, wv, gv, fmt.Sprintf("%s.Get(%s) value", kind.name, uid))
			}
		}
	}
}

type replacementUIDKind struct {
	name   string
	from   string
	add    func(*WatchClient, any)
	update func(*WatchClient, any, any)
	del    func(*WatchClient, any)
	get    func(*WatchClient, string) (any, bool)
}

func replacementLookup[T any](get func(*WatchClient, string) (*T, bool)) func(*WatchClient, string) (any, bool) {
	return func(c *WatchClient, uid string) (any, bool) { return get(c, uid) }
}

func replacementUIDKinds() []replacementUIDKind {
	return []replacementUIDKind{
		{"Deployment", MetadataFromDeployment, (*WatchClient).handleDeploymentAdd, (*WatchClient).handleDeploymentUpdate, (*WatchClient).handleDeploymentDelete, replacementLookup((*WatchClient).GetDeployment)},
		{"StatefulSet", MetadataFromStatefulSet, (*WatchClient).handleStatefulSetAdd, (*WatchClient).handleStatefulSetUpdate, (*WatchClient).handleStatefulSetDelete, replacementLookup((*WatchClient).GetStatefulSet)},
		{"DaemonSet", MetadataFromDaemonSet, (*WatchClient).handleDaemonSetAdd, (*WatchClient).handleDaemonSetUpdate, (*WatchClient).handleDaemonSetDelete, replacementLookup((*WatchClient).GetDaemonSet)},
		{"Job", MetadataFromJob, (*WatchClient).handleJobAdd, (*WatchClient).handleJobUpdate, (*WatchClient).handleJobDelete, replacementLookup((*WatchClient).GetJob)},
		{"CronJob", MetadataFromCronJob, (*WatchClient).handleCronJobAdd, (*WatchClient).handleCronJobUpdate, (*WatchClient).handleCronJobDelete, replacementLookup((*WatchClient).GetCronJob)},
		{"ReplicaSet", MetadataFromReplicaSet, (*WatchClient).handleReplicaSetAdd, (*WatchClient).handleReplicaSetUpdate, (*WatchClient).handleReplicaSetDelete, replacementLookup((*WatchClient).GetReplicaSet)},
		{"HPA", MetadataFromHPA, (*WatchClient).handleHPAAdd, (*WatchClient).handleHPAUpdate, (*WatchClient).handleHPADelete, replacementLookup((*WatchClient).GetHPA)},
	}
}

func replacementMetadata(uid, value string) *meta_v1.PartialObjectMetadata {
	controller := true
	return &meta_v1.PartialObjectMetadata{ObjectMeta: meta_v1.ObjectMeta{
		UID: types.UID(uid), Namespace: "test-ns", Name: "same-name",
		Labels: map[string]string{"revision": value}, Annotations: map[string]string{"note": value},
		OwnerReferences: []meta_v1.OwnerReference{
			{Kind: "Deployment", Name: "deployment-" + value, UID: types.UID("deployment-" + value), Controller: &controller},
			{Kind: "CronJob", Name: "cronjob-" + value, UID: types.UID("cronjob-" + value), Controller: &controller},
		},
	}}
}

func replacementClient(t *testing.T) *WatchClient {
	t.Helper()
	c, _ := newTestClient(t)
	c.Rules = ExtractionRules{
		PodName: true, PodUID: true, PodIP: true, Namespace: true, Node: true,
		PodHostName: true, StartTime: true, ContainerID: true, ContainerName: true,
		ContainerImageName: true, ContainerImageTag: true,
		DeploymentName: true, DeploymentUID: true, ReplicaSetID: true, ReplicaSetName: true,
		StatefulSetName: true, StatefulSetUID: true, DaemonSetName: true, DaemonSetUID: true,
		JobName: true, JobUID: true, CronJobName: true, CronJobUID: true,
		Labels:      []FieldExtractionRule{{Name: "route", Key: "route", From: MetadataFromPod}},
		Annotations: []FieldExtractionRule{{Name: "tenant", Key: "tenant", From: MetadataFromPod}},
	}
	for _, kind := range replacementUIDKinds() {
		c.Rules.Labels = append(c.Rules.Labels, FieldExtractionRule{Name: kind.name + ".revision", Key: "revision", From: kind.from})
		c.Rules.Annotations = append(c.Rules.Annotations, FieldExtractionRule{Name: kind.name + ".note", Key: "note", From: kind.from})
	}
	for _, sources := range [][]AssociationSource{
		{{From: ConnectionSource}},
		{{From: ResourceSource, Name: "route"}},
		{{From: ResourceSource, Name: "tenant"}},
		{{From: ResourceSource, Name: "container.id"}},
		{{From: ResourceSource, Name: "host.name"}},
		{{From: ResourceSource, Name: "k8s.pod.ip"}},
		{{From: ResourceSource, Name: "k8s.namespace.name"}, {From: ResourceSource, Name: "k8s.pod.name"}},
		{{From: ResourceSource, Name: "k8s.namespace.name"}, {From: ResourceSource, Name: "k8s.pod.name"}, {From: ResourceSource, Name: "route"}, {From: ResourceSource, Name: "container.id"}},
		{{From: ConnectionSource}, {From: ResourceSource, Name: "tenant"}},
	} {
		c.Associations = append(c.Associations, Association{Sources: sources})
	}
	replacementSeedNamed(c)
	return c
}

func replacementSeedNamed(c *WatchClient) {
	c.handleNamespaceAdd(&meta_v1.PartialObjectMetadata{ObjectMeta: meta_v1.ObjectMeta{Name: "test-ns", UID: "old", Labels: map[string]string{"keep": "namespace"}}})
	c.handleNodeAdd(&meta_v1.PartialObjectMetadata{ObjectMeta: meta_v1.ObjectMeta{Name: "same-name", UID: "old", Labels: map[string]string{"keep": "node"}}})
}

func TestUIDMetadataReplacementMatchesDeleteAdd(t *testing.T) {
	for _, kind := range replacementUIDKinds() {
		for _, initial := range []string{"cached", "uncached", "new-already-cached", "unchanged-metadata", "removed-metadata"} {
			for _, sameUID := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/sameUID=%t", kind.name, initial, sameUID), func(t *testing.T) {
					got, want := replacementClient(t), replacementClient(t)
					old, next := replacementMetadata("old", "before"), replacementMetadata("new", "after")
					if sameUID {
						next.UID = old.UID
					}
					if initial == "unchanged-metadata" {
						uid := next.UID
						next = old.DeepCopy()
						next.UID = uid
					}
					if initial == "removed-metadata" {
						next.Labels = nil
						next.Annotations = nil
						next.OwnerReferences = nil
					}
					for _, c := range []*WatchClient{got, want} {
						c.handlePodAdd(replacementPod("old", "untouched", "10.9.0.1", 1))
						// Identical UIDs in other kinds, and identical names in other
						// namespaces, must not be mistaken for the replaced entry.
						for _, otherKind := range replacementUIDKinds() {
							otherKind.add(c, replacementMetadata("old", "unrelated-kind"))
						}
						kind.del(c, old.DeepCopy())
						other := replacementMetadata("other", "unrelated-object")
						other.Namespace = "other-ns"
						kind.add(c, other)
						if initial != "uncached" {
							kind.add(c, old.DeepCopy())
						}
						if initial == "new-already-cached" {
							kind.add(c, replacementMetadata(string(next.UID), "previous-cache-value"))
						}
					}
					kind.update(got, old.DeepCopy(), next.DeepCopy())
					if !sameUID {
						kind.del(want, old.DeepCopy())
					}
					// In the original client, a same-UID update has exactly add's
					// cache semantics. Keep that behavior as a separate oracle.
					kind.add(want, next.DeepCopy())
					requireReplacementEqual(t, want, got)

					refreshed := next.DeepCopy()
					refreshed.Labels = nil
					refreshed.Annotations = nil
					refreshed.OwnerReferences = nil
					kind.update(got, next.DeepCopy(), refreshed.DeepCopy())
					kind.add(want, refreshed.DeepCopy())
					requireReplacementEqual(t, want, got)
					for _, c := range []*WatchClient{got, want} {
						kind.del(c, old.DeepCopy())
						c.deleteLoopProcessing(0)
					}
					requireReplacementEqual(t, want, got)
					for _, c := range []*WatchClient{got, want} {
						kind.add(c, old.DeepCopy()) // UID reuse must not hit a hidden tombstone.
					}
					requireReplacementEqual(t, want, got)
					third := replacementMetadata("third", "third-revision")
					kind.update(got, refreshed.DeepCopy(), third.DeepCopy())
					kind.del(want, refreshed.DeepCopy())
					kind.add(want, third.DeepCopy())
					requireReplacementEqual(t, want, got)
					for _, c := range []*WatchClient{got, want} {
						kind.del(c, third.DeepCopy())
						c.deleteLoopProcessing(0)
					}
					requireReplacementEqual(t, want, got)
				})
			}
		}
	}
}

func replacementPod(uid, revision, ip string, start int64) *api_v1.Pod {
	p := kubeletTestPod(uid, "same-name", "test-ns", "node-"+revision, ip, map[string]string{"route": revision})
	p.Annotations = map[string]string{"tenant": "tenant-" + revision}
	p.Spec.Hostname = "hostname-" + revision
	p.CreationTimestamp = meta_v1.NewTime(time.Unix(start, 0))
	ts := p.CreationTimestamp
	p.Status.StartTime = &ts
	p.Spec.Containers = []api_v1.Container{{Name: "main", Image: "example/main:" + revision}}
	p.Spec.InitContainers = []api_v1.Container{{Name: "init", Image: "example/init:" + revision}}
	p.Status.ContainerStatuses = []api_v1.ContainerStatus{
		{Name: "main", Image: "example/main:" + revision, ContainerID: "containerd://main-" + revision, RestartCount: 1},
		{Name: "sidecar", Image: "example/sidecar:" + revision, ContainerID: "containerd://sidecar-" + revision},
	}
	p.Status.InitContainerStatuses = []api_v1.ContainerStatus{
		{Name: "init", Image: "example/init:" + revision, ContainerID: "containerd://init-" + revision},
	}
	return &p
}

type replacementPodAction struct {
	name string
	run  func(*WatchClient)
}

func replacementPodAdd(p *api_v1.Pod) replacementPodAction {
	return replacementPodAction{"add " + string(p.UID), func(c *WatchClient) { c.handlePodAdd(p.DeepCopy()) }}
}

func replacementPodDelete(p *api_v1.Pod) replacementPodAction {
	return replacementPodAction{"delete " + string(p.UID), func(c *WatchClient) { c.handlePodDelete(p.DeepCopy()) }}
}

type replacementPodCase struct {
	name string
	old  *api_v1.Pod
	next *api_v1.Pod
	pre  []replacementPodAction
}

func replacementPodCases() []replacementPodCase {
	old := replacementPod("old", "old", "10.0.0.1", 10)
	next := replacementPod("new", "new", "10.0.0.2", 20)
	base := func(name string, p *api_v1.Pod) replacementPodCase {
		return replacementPodCase{name, old.DeepCopy(), p, []replacementPodAction{replacementPodAdd(old)}}
	}
	cases := []replacementPodCase{base("different-identifiers", next.DeepCopy())}
	shared := old.DeepCopy()
	shared.UID = next.UID
	shared.Status.StartTime = next.Status.StartTime.DeepCopy()
	cases = append(cases, base("shared-identifiers", shared.DeepCopy()))
	for _, start := range []int64{5, 10} {
		p := shared.DeepCopy()
		ts := meta_v1.NewTime(time.Unix(start, 0))
		p.Status.StartTime = &ts
		cases = append(cases, base(fmt.Sprintf("shared-start-%d", start), p))
	}
	for _, change := range []struct {
		name string
		edit func(*api_v1.Pod, *api_v1.Pod)
	}{
		{"nil-start-times", func(a, b *api_v1.Pod) { a.Status.StartTime = nil; b.Status.StartTime = nil }},
		{"old-nil-start", func(a, _ *api_v1.Pod) { a.Status.StartTime = nil }},
		{"new-nil-start", func(_, b *api_v1.Pod) { b.Status.StartTime = nil }},
		{"old-host-network", func(a, _ *api_v1.Pod) { a.Spec.HostNetwork = true }},
		{"new-host-network", func(_, b *api_v1.Pod) { b.Spec.HostNetwork = true }},
		{"both-host-network", func(a, b *api_v1.Pod) { a.Spec.HostNetwork = true; b.Spec.HostNetwork = true }},
		{"old-no-ip", func(a, _ *api_v1.Pod) { a.Status.PodIP = "" }},
		{"new-no-ip", func(_, b *api_v1.Pod) { b.Status.PodIP = "" }},
		{"new-no-custom-identifiers", func(_, b *api_v1.Pod) {
			b.Labels = nil
			b.Annotations = nil
			b.Status.ContainerStatuses = nil
			b.Status.InitContainerStatuses = nil
		}},
	} {
		a, b := old.DeepCopy(), shared.DeepCopy()
		change.edit(a, b)
		cases = append(cases, replacementPodCase{change.name, a, b, []replacementPodAction{replacementPodAdd(a)}})
	}
	// Deletion uses the cached version, even if the old event has lost its
	// status and metadata or describes an earlier revision of the same UID.
	minimal := &api_v1.Pod{ObjectMeta: meta_v1.ObjectMeta{UID: old.UID, Name: old.Name, Namespace: old.Namespace}}
	cases = append(cases, replacementPodCase{"minimal-old-event", minimal, next.DeepCopy(), []replacementPodAction{replacementPodAdd(old)}})
	latest := replacementPod("old", "latest", "10.0.0.3", 15)
	cases = append(cases, replacementPodCase{"outdated-old-event", old.DeepCopy(), next.DeepCopy(), []replacementPodAction{replacementPodAdd(old), replacementPodAdd(latest)}})
	cases = append(cases, replacementPodCase{"uncached-old", old.DeepCopy(), next.DeepCopy(), nil})
	other := old.DeepCopy()
	other.UID = "other"
	other.Name = "other-name"
	ts := meta_v1.NewTime(time.Unix(30, 0))
	other.Status.StartTime = &ts
	cases = append(cases,
		replacementPodCase{"uncached-old-aliases-owned-by-other", old.DeepCopy(), shared.DeepCopy(), []replacementPodAction{replacementPodAdd(other)}},
		replacementPodCase{"cached-old-aliases-owned-by-other", old.DeepCopy(), shared.DeepCopy(), []replacementPodAction{replacementPodAdd(old), replacementPodAdd(other)}},
	)
	priorNew := replacementPod("new", "prior-new", "10.0.0.4", 40)
	cases = append(cases, replacementPodCase{"new-uid-already-cached", old.DeepCopy(), next.DeepCopy(), []replacementPodAction{replacementPodAdd(old), replacementPodAdd(priorNew)}})
	ownedOld, ownedNew := old.DeepCopy(), next.DeepCopy()
	ownedOld.OwnerReferences = []meta_v1.OwnerReference{{Kind: "ReplicaSet", Name: "old-rs", UID: "old"}}
	ownedNew.OwnerReferences = []meta_v1.OwnerReference{{Kind: "Job", Name: "new-job", UID: "new"}}
	seedOwners := replacementPodAction{"seed owner metadata", func(c *WatchClient) {
		c.handleReplicaSetAdd(replacementMetadata("old", "old-owner"))
		c.handleJobAdd(replacementMetadata("new", "new-owner"))
	}}
	cases = append(cases,
		replacementPodCase{"changed-owners", ownedOld.DeepCopy(), ownedNew, []replacementPodAction{seedOwners, replacementPodAdd(ownedOld)}},
		replacementPodCase{"cleared-owners", ownedOld.DeepCopy(), next.DeepCopy(), []replacementPodAction{seedOwners, replacementPodAdd(ownedOld)}},
	)
	queued := replacementPod("other", "queued", "10.0.0.5", 1)
	cases = append(cases,
		replacementPodCase{"unrelated-pending-delete", old.DeepCopy(), next.DeepCopy(), []replacementPodAction{replacementPodAdd(queued), replacementPodDelete(queued), replacementPodAdd(old)}},
		replacementPodCase{"old-pending-delete", old.DeepCopy(), shared.DeepCopy(), []replacementPodAction{replacementPodAdd(old), replacementPodDelete(old)}},
		replacementPodCase{"old-reactivated", old.DeepCopy(), next.DeepCopy(), []replacementPodAction{replacementPodAdd(old), replacementPodDelete(old), replacementPodAdd(old)}},
		replacementPodCase{"old-identifiers-reactivated", old.DeepCopy(), next.DeepCopy(), []replacementPodAction{replacementPodAdd(old), replacementPodAdd(latest), replacementPodAdd(old)}},
	)
	// Re-adding the older version refreshes its disjoint aliases while its UID
	// write loses to latest's start time. Deleting latest then leaves reachable
	// orphan aliases, without editing either cache or deletion bookkeeping.
	// Fallback deletion uses the event's identifiers, not an exhaustive UID scan.
	fallbackPre := []replacementPodAction{
		replacementPodAdd(old), replacementPodAdd(latest), replacementPodAdd(old),
		replacementPodDelete(latest),
		{"sweep latest", func(c *WatchClient) { c.deleteLoopProcessing(0) }},
	}
	cases = append(cases,
		replacementPodCase{"fallback-with-aliases", old.DeepCopy(), next.DeepCopy(), fallbackPre},
		replacementPodCase{"fallback-incomplete-event", minimal.DeepCopy(), next.DeepCopy(), fallbackPre},
	)
	return cases
}

func prepareReplacementPods(t *testing.T, tc replacementPodCase, sameUID bool) (got, want *WatchClient, old, next *api_v1.Pod) {
	t.Helper()
	got, want = replacementClient(t), replacementClient(t)
	old, next = tc.old.DeepCopy(), tc.next.DeepCopy()
	if sameUID {
		next.UID = old.UID
	}
	for _, c := range []*WatchClient{got, want} {
		for _, kind := range replacementUIDKinds() {
			kind.add(c, replacementMetadata("other", "untouched"))
		}
		for _, action := range tc.pre {
			action.run(c)
		}
	}
	got.handlePodUpdate(old.DeepCopy(), next.DeepCopy())
	if !sameUID {
		want.handlePodDelete(old.DeepCopy())
	}
	want.handlePodAdd(next.DeepCopy())
	return got, want, old, next
}

func TestPodReplacementMatchesDeleteAdd(t *testing.T) {
	for _, tc := range replacementPodCases() {
		for _, sameUID := range []bool{false, true} {
			for _, continuation := range []string{"sweep", "reactivate-old", "refresh-new", "delete-new", "reuse-old-aliases", "replace-again", "late-old-delete"} {
				t.Run(fmt.Sprintf("%s/sameUID=%t/%s", tc.name, sameUID, continuation), func(t *testing.T) {
					got, want, old, next := prepareReplacementPods(t, tc, sameUID)
					check := func() {
						requireReplacementEqual(t, want, got,
							newPodIdentifier(ResourceSource, "k8s.pod.uid", "old"),
							newPodIdentifier(ResourceSource, "k8s.pod.uid", "new"),
							newPodIdentifier(ResourceSource, "k8s.pod.uid", "missing"))
					}
					check()
					for _, c := range []*WatchClient{got, want} {
						// Use distant cutoffs so wall-clock speed cannot decide expiry.
						c.deleteLoopProcessing(time.Duration(1 << 62))
					}
					check()
					switch continuation {
					case "reactivate-old":
						for _, c := range []*WatchClient{got, want} {
							c.handlePodAdd(old.DeepCopy())
							c.handlePodAdd(next.DeepCopy())
							c.handlePodAdd(old.DeepCopy())
						}
					case "refresh-new":
						refresh := next.DeepCopy()
						refresh.Annotations = nil
						refresh.Status.ContainerStatuses = nil
						refresh.Status.InitContainerStatuses = nil
						got.handlePodUpdate(next.DeepCopy(), refresh.DeepCopy())
						want.handlePodAdd(refresh.DeepCopy())
					case "delete-new":
						for _, c := range []*WatchClient{got, want} {
							c.handlePodDelete(next.DeepCopy())
						}
					case "reuse-old-aliases":
						third := old.DeepCopy()
						third.UID = "third"
						ts := meta_v1.NewTime(time.Unix(100, 0))
						third.Status.StartTime = &ts
						for _, c := range []*WatchClient{got, want} {
							c.handlePodAdd(third.DeepCopy())
						}
					case "replace-again":
						third := replacementPod("third", "third", "10.0.0.6", 50)
						got.handlePodUpdate(next.DeepCopy(), third.DeepCopy())
						want.handlePodDelete(next.DeepCopy())
						want.handlePodAdd(third.DeepCopy())
					case "late-old-delete":
						for _, c := range []*WatchClient{got, want} {
							c.handlePodDelete(old.DeepCopy())
						}
					}
					check()
					for _, grace := range []time.Duration{0, -time.Hour} {
						for _, c := range []*WatchClient{got, want} {
							c.deleteLoopProcessing(grace)
						}
						check()
					}
					// A completed sweep must not install permanent UID tombstones.
					for _, c := range []*WatchClient{got, want} {
						c.handlePodAdd(old.DeepCopy())
						c.handlePodAdd(next.DeepCopy())
						c.deleteLoopProcessing(-time.Hour)
					}
					check()
				})
			}
		}
	}
}

func TestUIDMetadataReplacementConcurrentContinuations(t *testing.T) {
	for _, kind := range replacementUIDKinds() {
		t.Run(kind.name, func(t *testing.T) {
			got, want := replacementClient(t), replacementClient(t)
			old, next := replacementMetadata("old", "before"), replacementMetadata("new", "after")
			for _, c := range []*WatchClient{got, want} {
				kind.add(c, old.DeepCopy())
			}
			kind.update(got, old.DeepCopy(), next.DeepCopy())
			kind.del(want, old.DeepCopy())
			kind.add(want, next.DeepCopy())
			requireReplacementEqual(t, want, got)
			refresh := replacementMetadata("new", "refreshed")
			start := make(chan struct{})
			var wg sync.WaitGroup
			// Different UID entries are independent, and pod sweeping cannot
			// delete UID-keyed metadata. Every ordering has the same outcome.
			for _, action := range []func(){
				func() { kind.add(got, old.DeepCopy()) },
				func() { kind.update(got, next.DeepCopy(), refresh.DeepCopy()) },
				func() { got.deleteLoopProcessing(0) },
			} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					action()
				}()
			}
			close(start)
			wg.Wait()
			kind.add(want, old.DeepCopy())
			kind.add(want, refresh.DeepCopy())
			want.deleteLoopProcessing(0)
			requireReplacementEqual(t, want, got)
			for _, c := range []*WatchClient{got, want} {
				kind.del(c, old.DeepCopy())
				kind.del(c, next.DeepCopy())
				c.deleteLoopProcessing(0)
			}
			requireReplacementEqual(t, want, got)
		})
	}
}

// No assertions inspect an in-flight handler. These operations commute under
// delete/add semantics: refreshing an entry defeats an older queued deletion
// in either order, and a final sweep consumes requests appended by either call.
func TestPodReplacementConcurrentContinuations(t *testing.T) {
	for _, tc := range replacementPodCases() {
		for _, reviveOld := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reviveOld=%t", tc.name, reviveOld), func(t *testing.T) {
				got, want, old, next := prepareReplacementPods(t, tc, false)
				requireReplacementEqual(t, want, got)
				refresh := next.DeepCopy()
				if reviveOld {
					refresh = old.DeepCopy()
				}
				// Make refresh win every timestamp comparison. An older refresh
				// could legitimately lose to an entry just before it is swept.
				ts := meta_v1.NewTime(time.Unix(1000, 0))
				refresh.Status.StartTime = &ts
				// A fresh pointer with the same UID and aliases must survive the
				// queued deletion even when it races the sweeper.
				start := make(chan struct{})
				var wg sync.WaitGroup
				wg.Add(3)
				go func() {
					defer wg.Done()
					<-start
					got.handlePodUpdate(refresh.DeepCopy(), refresh.DeepCopy())
				}()
				for range 2 {
					go func() {
						defer wg.Done()
						<-start
						got.deleteLoopProcessing(0)
					}()
				}
				close(start)
				wg.Wait()
				got.deleteLoopProcessing(0)
				want.handlePodAdd(refresh.DeepCopy())
				want.deleteLoopProcessing(0)
				requireReplacementEqual(t, want, got)
				for _, c := range []*WatchClient{got, want} {
					c.handlePodDelete(refresh.DeepCopy())
					c.deleteLoopProcessing(-time.Hour)
				}
				requireReplacementEqual(t, want, got)
			})
		}
	}
}
