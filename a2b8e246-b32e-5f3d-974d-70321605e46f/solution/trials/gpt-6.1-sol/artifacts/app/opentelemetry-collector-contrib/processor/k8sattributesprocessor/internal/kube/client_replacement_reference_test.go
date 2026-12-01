// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package kube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	api_v1 "k8s.io/api/core/v1"
)

// Keep concrete expectations as well as the differential tests. In particular,
// changing a helper used by BOTH update and delete/add must not redefine the
// reference's grace period, ownership checks, or same-UID behavior.
func replacementSimpleValue(p *api_v1.Pod) *Pod {
	return &Pod{
		Name: p.Name, Namespace: p.Namespace, NodeName: p.Spec.NodeName,
		Address: p.Status.PodIP, PodUID: string(p.UID), StartTime: p.Status.StartTime,
		HostNetwork: p.Spec.HostNetwork, Attributes: map[string]string{},
	}
}

func replacementSimpleEntries(p *api_v1.Pod, uid, address bool) map[PodIdentifier]*Pod {
	entries := map[PodIdentifier]*Pod{}
	v := replacementSimpleValue(p)
	if uid {
		entries[newPodIdentifier(ResourceSource, "k8s.pod.uid", string(p.UID))] = v
	}
	if address && p.Status.PodIP != "" && !p.Spec.HostNetwork {
		entries[newPodIdentifier(ConnectionSource, "", p.Status.PodIP)] = v
		entries[newPodIdentifier(ResourceSource, "k8s.pod.ip", p.Status.PodIP)] = v
	}
	return entries
}

func replacementSimpleUnion(parts ...map[PodIdentifier]*Pod) map[PodIdentifier]*Pod {
	all := map[PodIdentifier]*Pod{}
	for _, part := range parts {
		for id, p := range part {
			all[id] = p
		}
	}
	return all
}

func requireReplacementSimpleCache(t *testing.T, c *WatchClient, want map[PodIdentifier]*Pod) {
	t.Helper()
	requireReplacementNamedCaches(t, c)
	requireReplacementValue(t, want, c.Pods, "pod cache")
	for id, p := range want {
		actual, ok := c.GetPod(id)
		require.True(t, ok, "GetPod(%v)", id)
		requireReplacementValue(t, p, actual, "GetPod value")
	}
	for _, uid := range []string{"old", "new", "other", "missing"} {
		id := newPodIdentifier(ResourceSource, "k8s.pod.uid", uid)
		_, expected := want[id]
		_, actual := c.GetPod(id)
		require.Equal(t, expected, actual, "GetPod UID %s", uid)
	}
}

func requireReplacementNamedCaches(t *testing.T, c *WatchClient) {
	t.Helper()
	requireReplacementValue(t, map[string]*Namespace{
		"test-ns": {Name: "test-ns", NamespaceUID: "old", Attributes: map[string]string{}},
	}, c.Namespaces, "unrelated namespace cache")
	requireReplacementValue(t, map[string]*Node{
		"same-name": {Name: "same-name", NodeUID: "old", Attributes: map[string]string{}},
	}, c.Nodes, "unrelated node cache")
}

func TestPodReplacementConcreteReference(t *testing.T) {
	old := replacementPod("old", "old", "10.0.0.1", 10)
	next := replacementPod("new", "new", "10.0.0.2", 20)
	oldAll := replacementSimpleEntries(old, true, true)
	newAll := replacementSimpleEntries(next, true, true)
	for _, mode := range []string{
		"different-address", "same-address", "older-new-object", "equal-start-time",
		"missing-old-event-data", "reactivate-old", "refresh-new", "unrelated-deletion",
		"shared-address-owned-by-other", "fallback", "fallback-without-address",
		"same-uid-older-update", "same-uid-update",
	} {
		t.Run(mode, func(t *testing.T) {
			c, _ := newTestClient(t) // No extraction rules; expected Pod values are explicit above.
			replacementSeedNamed(c)
			c.handlePodAdd(old.DeepCopy())
			event, incoming := old.DeepCopy(), next.DeepCopy()
			immediate := replacementSimpleUnion(oldAll, newAll)
			swept := replacementSimpleUnion(newAll)
			sameUID := false
			switch mode {
			case "same-address", "older-new-object", "equal-start-time":
				incoming.Status.PodIP = old.Status.PodIP
				if mode == "older-new-object" {
					incoming.Status.StartTime = replacementPod("new", "new", "", 5).Status.StartTime
				} else if mode == "equal-start-time" {
					incoming.Status.StartTime = old.Status.StartTime.DeepCopy()
				}
				immediate = replacementSimpleUnion(oldAll, replacementSimpleEntries(incoming, true, mode != "older-new-object"))
				swept = replacementSimpleEntries(incoming, true, mode != "older-new-object")
			case "missing-old-event-data":
				event.Status = api_v1.PodStatus{}
				event.Labels = nil
				event.Annotations = nil
			case "unrelated-deletion":
				other := replacementPod("other", "other", "10.0.0.3", 1)
				c.handlePodAdd(other.DeepCopy())
				c.handlePodDelete(other.DeepCopy())
				immediate = replacementSimpleUnion(immediate, replacementSimpleEntries(other, true, true))
			case "shared-address-owned-by-other":
				other := replacementPod("other", "other", old.Status.PodIP, 30)
				c.handlePodAdd(other.DeepCopy())
				immediate = replacementSimpleUnion(immediate, replacementSimpleEntries(other, true, true))
				swept = replacementSimpleUnion(swept, replacementSimpleEntries(other, true, true))
			case "fallback", "fallback-without-address":
				latest := replacementPod("old", "latest", "10.0.0.9", 30)
				c.handlePodAdd(latest.DeepCopy())
				c.handlePodAdd(old.DeepCopy())
				c.handlePodDelete(latest.DeepCopy())
				c.deleteLoopProcessing(0)
				requireReplacementSimpleCache(t, c, replacementSimpleEntries(old, false, true))
				immediate = replacementSimpleUnion(replacementSimpleEntries(old, false, true), newAll)
				if mode == "fallback-without-address" {
					event.Status = api_v1.PodStatus{}
					swept = immediate // The reference cannot discover these orphan aliases.
				}
			case "same-uid-older-update", "same-uid-update":
				sameUID = true
				incoming.UID = old.UID
				if mode == "same-uid-older-update" {
					incoming = old.DeepCopy()
					incoming.Status.StartTime = replacementPod("old", "new", "", 5).Status.StartTime
					immediate, swept = oldAll, oldAll
				} else {
					immediate = replacementSimpleUnion(oldAll, replacementSimpleEntries(incoming, true, true))
					swept = replacementSimpleEntries(incoming, true, true)
				}
			}
			if sameUID {
				require.Equal(t, event.UID, incoming.UID)
			}
			c.handlePodUpdate(event, incoming.DeepCopy())
			requireReplacementSimpleCache(t, c, immediate)
			c.deleteLoopProcessing(time.Duration(1 << 62))
			requireReplacementSimpleCache(t, c, immediate)
			if mode == "reactivate-old" {
				c.handlePodAdd(old.DeepCopy())
				swept = immediate // Old queued requests must not delete this re-add.
			}
			if mode == "refresh-new" {
				c.handlePodUpdate(incoming.DeepCopy(), incoming.DeepCopy())
			}
			c.deleteLoopProcessing(0)
			requireReplacementSimpleCache(t, c, swept)
			c.deleteLoopProcessing(-time.Hour)
			requireReplacementSimpleCache(t, c, swept)
		})
	}
}

func TestPodReplacementDoesNotSweepUnreferencedAliases(t *testing.T) {
	c, _ := newTestClient(t)
	replacementSeedNamed(c)
	first := replacementPod("old", "first", "10.0.0.1", 10)
	latest := replacementPod("old", "latest", "10.0.0.2", 20)
	next := replacementPod("new", "new", "10.0.0.3", 30)
	c.handlePodAdd(first.DeepCopy())
	c.handlePodAdd(latest.DeepCopy())
	// The UID entry keeps latest, but first's address entries receive fresh
	// values. Previously queued deletions no longer own those address entries.
	c.handlePodAdd(first.DeepCopy())
	c.handlePodUpdate(latest.DeepCopy(), next.DeepCopy())
	c.deleteLoopProcessing(0)
	requireReplacementSimpleCache(t, c, replacementSimpleUnion(
		replacementSimpleEntries(first, false, true),
		replacementSimpleEntries(next, true, true),
	))
	// Once the old UID is gone, the fallback only deletes identifiers that the
	// actual old event describes. It must still be possible to delete the alias.
	c.handlePodDelete(first.DeepCopy())
	c.deleteLoopProcessing(0)
	requireReplacementSimpleCache(t, c, replacementSimpleEntries(next, true, true))
}

func replacementCustomEntries(p *api_v1.Pod) map[PodIdentifier]*Pod {
	v := replacementSimpleValue(p)
	route, tenant := p.Labels["route"], p.Annotations["tenant"]
	v.Attributes = map[string]string{"route": route, "tenant": tenant}
	v.Containers = PodContainers{ByID: map[string]*Container{}, ByName: map[string]*Container{}}
	entries := replacementSimpleEntries(p, true, true)
	entries[newPodIdentifier(ResourceSource, "route", route)] = v
	entries[newPodIdentifier(ResourceSource, "tenant", tenant)] = v
	entries[PodIdentifier{
		{Source: AssociationSource{From: ConnectionSource}, Value: p.Status.PodIP},
		{Source: AssociationSource{From: ResourceSource, Name: "tenant"}, Value: tenant},
	}] = v
	for _, name := range []string{"main", "sidecar", "init"} {
		id := name + "-" + route
		restarts := 0
		if name == "main" {
			restarts = 1
		}
		container := &Container{Statuses: map[int]ContainerStatus{restarts: {ContainerID: id}}}
		v.Containers.ByID[id] = container
		v.Containers.ByName[name] = container
		entries[newPodIdentifier(ResourceSource, "container.id", id)] = v
		entries[PodIdentifier{
			{Source: AssociationSource{From: ResourceSource, Name: "k8s.namespace.name"}, Value: p.Namespace},
			{Source: AssociationSource{From: ResourceSource, Name: "k8s.pod.name"}, Value: p.Name},
			{Source: AssociationSource{From: ResourceSource, Name: "route"}, Value: route},
			{Source: AssociationSource{From: ResourceSource, Name: "container.id"}, Value: id},
		}] = v
	}
	for id := range entries {
		entries[id] = v
	}
	return entries
}

func TestPodReplacementCustomAssociationsReference(t *testing.T) {
	c, _ := newTestClient(t)
	replacementSeedNamed(c)
	c.Rules = ExtractionRules{
		ContainerID: true,
		Labels:      []FieldExtractionRule{{Name: "route", Key: "route", From: MetadataFromPod}},
		Annotations: []FieldExtractionRule{{Name: "tenant", Key: "tenant", From: MetadataFromPod}},
	}
	for _, sources := range [][]AssociationSource{
		{{From: ResourceSource, Name: "route"}},
		{{From: ResourceSource, Name: "tenant"}},
		{{From: ResourceSource, Name: "container.id"}},
		{{From: ConnectionSource}, {From: ResourceSource, Name: "tenant"}},
		{{From: ResourceSource, Name: "k8s.namespace.name"}, {From: ResourceSource, Name: "k8s.pod.name"}, {From: ResourceSource, Name: "route"}, {From: ResourceSource, Name: "container.id"}},
	} {
		c.Associations = append(c.Associations, Association{Sources: sources})
	}
	old := replacementPod("old", "old", "10.0.0.1", 10)
	next := replacementPod("new", "new", "10.0.0.2", 20)
	oldEntries, newEntries := replacementCustomEntries(old), replacementCustomEntries(next)
	c.handlePodAdd(old.DeepCopy())
	requireReplacementSimpleCache(t, c, oldEntries)
	minimalOld := old.DeepCopy()
	minimalOld.Labels = nil
	minimalOld.Annotations = nil
	minimalOld.Status = api_v1.PodStatus{}
	c.handlePodUpdate(minimalOld, next.DeepCopy())
	requireReplacementSimpleCache(t, c, replacementSimpleUnion(oldEntries, newEntries))
	c.deleteLoopProcessing(time.Duration(1 << 62))
	requireReplacementSimpleCache(t, c, replacementSimpleUnion(oldEntries, newEntries))
	c.handlePodUpdate(next.DeepCopy(), next.DeepCopy())
	c.deleteLoopProcessing(0)
	requireReplacementSimpleCache(t, c, newEntries)
}

func replacementExpectedMetadata(kind replacementUIDKind, uid, value string) any {
	attrs := map[string]string{kind.name + ".revision": value, kind.name + ".note": value}
	switch kind.name {
	case "Deployment":
		return &Deployment{Name: "same-name", UID: uid, Attributes: attrs}
	case "StatefulSet":
		return &StatefulSet{Name: "same-name", UID: uid, Attributes: attrs}
	case "DaemonSet":
		return &DaemonSet{Name: "same-name", UID: uid, Attributes: attrs}
	case "Job":
		return &Job{Name: "same-name", UID: uid, Attributes: attrs, CronJob: CronJob{Name: "cronjob-" + value, UID: "cronjob-" + value}}
	case "CronJob":
		return &CronJob{Name: "same-name", UID: uid, Attributes: attrs}
	case "ReplicaSet":
		return &ReplicaSet{Name: "same-name", Namespace: "test-ns", UID: uid, Attributes: attrs, Deployment: Deployment{Name: "deployment-" + value, UID: "deployment-" + value}}
	case "HPA":
		return &HPA{Name: "same-name", UID: uid, Attributes: attrs}
	default:
		panic("unknown UID-keyed kind")
	}
}

func replacementUIDValues[T any](entries map[string]*T) map[string]any {
	values := make(map[string]any, len(entries))
	for uid, value := range entries {
		values[uid] = value
	}
	return values
}

func replacementUIDCache(c *WatchClient, kind replacementUIDKind) map[string]any {
	switch kind.name {
	case "Deployment":
		return replacementUIDValues(c.Deployments)
	case "StatefulSet":
		return replacementUIDValues(c.StatefulSets)
	case "DaemonSet":
		return replacementUIDValues(c.DaemonSets)
	case "Job":
		return replacementUIDValues(c.Jobs)
	case "CronJob":
		return replacementUIDValues(c.CronJobs)
	case "ReplicaSet":
		return replacementUIDValues(c.ReplicaSets)
	case "HPA":
		return replacementUIDValues(c.HPAs)
	default:
		panic("unknown UID-keyed kind")
	}
}

func TestUIDMetadataReplacementConcreteReference(t *testing.T) {
	for _, kind := range replacementUIDKinds() {
		t.Run(kind.name, func(t *testing.T) {
			c := replacementClient(t)
			for _, otherKind := range replacementUIDKinds() {
				if otherKind.name != kind.name {
					otherKind.add(c, replacementMetadata("old", "untouched"))
				}
			}
			checkUnrelated := func() {
				requireReplacementNamedCaches(t, c)
				for _, otherKind := range replacementUIDKinds() {
					if otherKind.name != kind.name {
						requireReplacementValue(t, map[string]any{"old": replacementExpectedMetadata(otherKind, "old", "untouched")},
							replacementUIDCache(c, otherKind), "unrelated "+otherKind.name+" cache")
					}
				}
			}
			old, next := replacementMetadata("old", "before"), replacementMetadata("new", "after")
			kind.add(c, old.DeepCopy())
			kind.update(c, old.DeepCopy(), next.DeepCopy())
			expected := map[string]any{"new": replacementExpectedMetadata(kind, "new", "after")}
			requireReplacementValue(t, expected, replacementUIDCache(c, kind), "metadata cache after replacement")
			checkUnrelated()
			_, ok := kind.get(c, "old")
			require.False(t, ok, "metadata deletion is immediate")
			value, ok := kind.get(c, "new")
			require.True(t, ok)
			requireReplacementValue(t, replacementExpectedMetadata(kind, "new", "after"), value, "new metadata")
			// Sweeps and a late delete for the old UID cannot touch the new UID.
			kind.del(c, old.DeepCopy())
			c.deleteLoopProcessing(0)
			requireReplacementValue(t, expected, replacementUIDCache(c, kind), "metadata cache after late delete")
			value, ok = kind.get(c, "new")
			require.True(t, ok)
			requireReplacementValue(t, replacementExpectedMetadata(kind, "new", "after"), value, "new metadata after late delete")
			kind.add(c, old.DeepCopy())
			expected["old"] = replacementExpectedMetadata(kind, "old", "before")
			requireReplacementValue(t, expected, replacementUIDCache(c, kind), "metadata cache after re-add")
			value, ok = kind.get(c, "old")
			require.True(t, ok)
			requireReplacementValue(t, replacementExpectedMetadata(kind, "old", "before"), value, "re-added old metadata")
			kind.del(c, next.DeepCopy())
			delete(expected, "new")
			requireReplacementValue(t, expected, replacementUIDCache(c, kind), "metadata cache after new deletion")
			checkUnrelated()
			_, ok = kind.get(c, "new")
			require.False(t, ok)
		})
	}
}
