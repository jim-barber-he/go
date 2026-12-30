package main

import (
	"slices"
	"testing"

	v1 "k8s.io/api/core/v1"
)

// testPod returns a pod with the given name, node and phase.
func testPod(name, nodeName string, phase v1.PodPhase) v1.Pod {
	return v1.Pod{
		Name:   name,
		Spec:   v1.PodSpec{NodeName: nodeName},
		Status: v1.PodStatus{Phase: phase, PodIP: "10.0.0.1"},
	}
}

func TestFilterPods(t *testing.T) {
	t.Parallel()

	nodes := map[string]*v1.Node{
		"node-a": {Labels: map[string]string{"kops.k8s.io/instancegroup": "spot"}},
		"node-b": {Labels: map[string]string{"kops.k8s.io/instancegroup": "nodes"}},
	}
	pods := []v1.Pod{
		testPod("web-1", "node-a", v1.PodRunning),
		testPod("web-2", "node-b", v1.PodPending),
		testPod("db-1", "node-a", v1.PodRunning),
		testPod("orphan", "gone", v1.PodRunning),
	}
	pods[1].Status.PodIP = "10.0.0.2"

	tests := []struct {
		name     string
		flags    map[string]string
		expected []string
	}{
		{name: "no flags set", expected: []string{"web-1", "web-2", "db-1", "orphan"}},
		{name: "name", flags: map[string]string{"name": "^web-"}, expected: []string{"web-1", "web-2"}},
		{name: "not name", flags: map[string]string{"not-name": "^web-"}, expected: []string{"db-1", "orphan"}},
		{name: "status", flags: map[string]string{"status": "^Pending$"}, expected: []string{"web-2"}},
		{
			name:     "not status",
			flags:    map[string]string{"not-status": "^Pending$"},
			expected: []string{"web-1", "db-1", "orphan"},
		},
		{name: "node", flags: map[string]string{"node": "^node-a$"}, expected: []string{"web-1", "db-1"}},
		{
			name:     "instance group drops pods on unknown nodes",
			flags:    map[string]string{"instance-group": ".*"},
			expected: []string{"web-1", "web-2", "db-1"},
		},
		{name: "ip", flags: map[string]string{"ip": "\\.2$"}, expected: []string{"web-2"}},
		{name: "no match", flags: map[string]string{"name": "^missing$"}, expected: []string{}},
		{
			name:     "combined",
			flags:    map[string]string{"instance-group": "^spot$", "not-name": "^db-"},
			expected: []string{"web-1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var opts options

			flags := map[string]interface{ Set(s string) error }{
				"instance-group": &opts.instanceGroup,
				"ip":             &opts.ip,
				"name":           &opts.name,
				"node":           &opts.node,
				"not-name":       &opts.notName,
				"not-status":     &opts.notStatus,
				"status":         &opts.status,
			}

			for flag, re := range tt.flags {
				err := flags[flag].Set(re)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}

			got := filterPods(slices.Clone(pods), podFilters(&opts, nodes))

			names := make([]string, 0, len(got))
			for _, pod := range got {
				names = append(names, pod.Name)
			}

			if !slices.Equal(names, tt.expected) {
				t.Errorf("expected %v, got %v", tt.expected, names)
			}
		})
	}
}

func TestCreateTableRowNode(t *testing.T) {
	t.Parallel()

	nodes := map[string]*v1.Node{
		"node-a": {Labels: map[string]string{"topology.kubernetes.io/zone": "ap-southeast-2a"}},
		"node-b": {Labels: map[string]string{
			"node-role.kubernetes.io/spot-worker": "true",
			"topology.kubernetes.io/zone":         "ap-southeast-2b",
		}},
	}

	tests := []struct {
		name     string
		nodeName string
		node     string
		spot     string
		az       string
	}{
		{name: "not scheduled", nodeName: "", node: "", spot: "", az: ""},
		{name: "node gone", nodeName: "node-z", node: "node-z (gone)", spot: "", az: ""},
		{name: "on-demand node", nodeName: "node-a", node: "node-a", spot: "x", az: "a"},
		{name: "spot node", nodeName: "node-b", node: "node-b", spot: tick, az: "b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pod := testPod("web-1", tt.nodeName, v1.PodRunning)
			row := createTableRow(&pod, nodes, false)

			if row.Node != tt.node || row.Spot != tt.spot || row.AZ != tt.az {
				t.Errorf("expected node %q, spot %q, AZ %q, got node %q, spot %q, AZ %q",
					tt.node, tt.spot, tt.az, row.Node, row.Spot, row.AZ)
			}
		})
	}
}
