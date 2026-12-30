package k8s_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jim-barber-he/go/k8s"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const (
	// TestNamespace is the namespace used for testing.
	TestNamespace = "test"

	// TestNodeName is the name of the node used for testing.
	TestNodeName = "test-node"

	// TestPodName is the name of the pod used for testing.
	TestPodName = "test-pod"
)

func TestGetNamespace(t *testing.T) {
	t.Parallel()

	// Create a fake client.
	client := fake.NewClientset()

	// Create a fake namespace.
	ns := &v1.Namespace{
		Name: TestNamespace,
	}

	_, err := client.CoreV1().Namespaces().Create(context.Background(), ns, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("error creating namespace: %v", err)
	}

	// Get the namespace.
	ptr, err := k8s.GetNamespace(context.Background(), client, TestNamespace)
	if err != nil {
		t.Fatalf("error getting namespace: %v", err)
	}

	// Verify the namespace.
	if ptr.Name != TestNamespace {
		t.Fatalf("expected namespace name to be 'test', got '%s'", ptr.Name)
	}
}

func TestGetNode(t *testing.T) {
	t.Parallel()

	// Create a fake client.
	client := fake.NewClientset()

	// Create a fake node.
	node := &v1.Node{
		Name: TestNodeName,
	}

	_, err := client.CoreV1().Nodes().Create(context.Background(), node, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("error creating node: %v", err)
	}

	// Get the node.
	ptr, err := k8s.GetNode(context.Background(), client, TestNodeName)
	if err != nil {
		t.Fatalf("error getting node: %v", err)
	}

	// Verify the node.
	if ptr.Name != TestNodeName {
		t.Fatalf("expected node name to be '%s', got '%s'", TestNodeName, ptr.Name)
	}
}

func TestHasPodReadyCondition(t *testing.T) {
	t.Parallel()

	// Create a fake pod with a ready condition.
	podReady := &v1.Pod{
		Status: v1.PodStatus{
			Conditions: []v1.PodCondition{
				{
					Type:   v1.PodReady,
					Status: v1.ConditionTrue,
				},
			},
		},
	}

	// Create a fake pod with a not ready condition.
	podNotReady := &v1.Pod{
		Status: v1.PodStatus{
			Conditions: []v1.PodCondition{
				{
					Type:   v1.PodReady,
					Status: v1.ConditionFalse,
				},
			},
		},
	}

	// Verify the pod has a ready condition.
	if !k8s.HasPodReadyCondition(podReady.Status.Conditions) {
		t.Fatalf("expected pod to have a ready condition")
	}

	// Verify the pod does not have a ready condition.
	if k8s.HasPodReadyCondition(podNotReady.Status.Conditions) {
		t.Fatalf("expected pod to have a not ready condition")
	}
}

func TestIsPodInitializedConditionTrue(t *testing.T) {
	t.Parallel()

	// Create a fake pod with an initialized condition.
	podInitialized := &v1.Pod{
		Status: v1.PodStatus{
			Conditions: []v1.PodCondition{
				{
					Type:   v1.PodInitialized,
					Status: v1.ConditionTrue,
				},
			},
		},
	}

	// Create a fake pod with a not initialized condition.
	podNotInitialized := &v1.Pod{
		Status: v1.PodStatus{
			Conditions: []v1.PodCondition{
				{
					Type:   v1.PodInitialized,
					Status: v1.ConditionFalse,
				},
			},
		},
	}

	// Verify the pod has an initialized condition.
	if !k8s.IsPodInitializedConditionTrue(&podInitialized.Status) {
		t.Fatalf("expected pod to have an initialized condition")
	}

	// Verify the pod does not have an initialized condition.
	if k8s.IsPodInitializedConditionTrue(&podNotInitialized.Status) {
		t.Fatalf("expected pod to have a not initialized condition")
	}
}

func TestIsRestartableInitContainer(t *testing.T) {
	t.Parallel()

	// Create a fake pod with a restartable init container.
	containerRestartPolicyAlways := v1.ContainerRestartPolicyAlways

	podRestartable := &v1.Pod{
		Spec: v1.PodSpec{
			InitContainers: []v1.Container{
				{
					Name:          "init",
					Image:         "busybox",
					RestartPolicy: &containerRestartPolicyAlways,
				},
			},
		},
	}

	// Create a fake pod with a non-restartable init container.
	podNonRestartable := &v1.Pod{
		Spec: v1.PodSpec{
			InitContainers: []v1.Container{
				{
					Name:  "init",
					Image: "busybox",
				},
			},
		},
	}

	// Verify the pod has a restartable init container.

	if !k8s.IsRestartableInitContainer(&podRestartable.Spec.InitContainers[0]) {
		t.Fatalf("expected pod to have a restartable init container")
	}

	// Verify the pod does not have a restartable init container.
	if k8s.IsRestartableInitContainer(&podNonRestartable.Spec.InitContainers[0]) {
		t.Fatalf("expected pod to have a non-restartable init container")
	}
}

func TestListNodes(t *testing.T) {
	t.Parallel()

	// Create a fake client.
	client := fake.NewClientset()

	// Create a fake node.
	node := &v1.Node{
		Name: TestNodeName,
	}

	_, err := client.CoreV1().Nodes().Create(context.Background(), node, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("error creating node: %v", err)
	}

	// List the nodes.
	nodes, err := k8s.ListNodes(t.Context(), client)
	if err != nil {
		t.Fatalf("error listing nodes: %v", err)
	}

	// Verify the node.
	if len(nodes.Items) != 1 {
		t.Fatalf("expected 1 node, got %d", len(nodes.Items))
	}

	if nodes.Items[0].Name != TestNodeName {
		t.Fatalf("expected node name to be 'test', got '%s'", nodes.Items[0].Name)
	}
}

func TestListPods(t *testing.T) {
	t.Parallel()

	// Create a fake client.
	client := fake.NewClientset()

	// Create a fake pod.
	pod := &v1.Pod{
		Name:      TestPodName,
		Namespace: "default",
	}

	_, err := client.CoreV1().Pods("default").Create(context.Background(), pod, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("error creating pod: %v", err)
	}

	// List the pods.
	pods, err := k8s.ListPods(t.Context(), client, "default", "")
	if err != nil {
		t.Fatalf("error listing pods: %v", err)
	}

	// Verify the pod.
	if len(pods.Items) != 1 {
		t.Fatalf("expected 1 pod, got %d", len(pods.Items))
	}

	if pods.Items[0].Name != TestPodName {
		t.Fatalf("expected pod name to be 'test', got '%s'", pods.Items[0].Name)
	}
}

func TestNodeLabels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                  string
		labels                map[string]string
		expectedAZ            string
		expectedInstanceGroup string
		expectedSpot          bool
	}{
		{
			name: "kOps spot node",
			labels: map[string]string{
				"kops.k8s.io/instancegroup":           "nodes-spot",
				"node-role.kubernetes.io/spot-worker": "true",
				"topology.kubernetes.io/zone":         "ap-southeast-2a",
			},
			expectedAZ:            "a",
			expectedInstanceGroup: "nodes-spot",
			expectedSpot:          true,
		},
		{
			name: "EKS on-demand node",
			labels: map[string]string{
				"eks.amazonaws.com/nodegroup": "workers",
				"topology.kubernetes.io/zone": "ap-southeast-2b",
			},
			expectedAZ:            "b",
			expectedInstanceGroup: "workers",
			expectedSpot:          false,
		},
		{
			name:                  "no labels",
			labels:                nil,
			expectedAZ:            "",
			expectedInstanceGroup: "",
			expectedSpot:          false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			node := &v1.Node{Labels: tt.labels}

			if got := k8s.NodeAZ(node); got != tt.expectedAZ {
				t.Errorf("expected AZ %q, got %q", tt.expectedAZ, got)
			}

			if got := k8s.NodeInstanceGroup(node); got != tt.expectedInstanceGroup {
				t.Errorf("expected instance group %q, got %q", tt.expectedInstanceGroup, got)
			}

			if got := k8s.NodeIsSpot(node); got != tt.expectedSpot {
				t.Errorf("expected spot %v, got %v", tt.expectedSpot, got)
			}
		})
	}
}

// podWith returns a pod with the given phase, containers and init containers.
// Each container is named after its position in the slices so that statuses can be matched up with them.
func podWith(phase v1.PodPhase, containers, initContainers []v1.ContainerStatus, sidecar bool) *v1.Pod {
	pod := &v1.Pod{Status: v1.PodStatus{Phase: phase}}

	for i := range containers {
		containers[i].Name = fmt.Sprintf("c%d", i)
		pod.Spec.Containers = append(pod.Spec.Containers, v1.Container{Name: containers[i].Name})
	}

	for i := range initContainers {
		initContainers[i].Name = fmt.Sprintf("i%d", i)

		container := v1.Container{Name: initContainers[i].Name}
		if sidecar {
			container.RestartPolicy = new(v1.ContainerRestartPolicyAlways)
		}

		pod.Spec.InitContainers = append(pod.Spec.InitContainers, container)
	}

	pod.Status.ContainerStatuses = containers
	pod.Status.InitContainerStatuses = initContainers

	return pod
}

// running returns a running container status.
func running(ready bool) v1.ContainerStatus {
	return v1.ContainerStatus{
		Ready:   ready,
		Started: new(true),
		State:   v1.ContainerState{Running: &v1.ContainerStateRunning{}},
	}
}

// terminated returns a terminated container status.
func terminated(reason string, signal, exitCode int32) v1.ContainerStatus {
	return v1.ContainerStatus{
		State: v1.ContainerState{
			Terminated: &v1.ContainerStateTerminated{Reason: reason, Signal: signal, ExitCode: exitCode},
		},
	}
}

// waiting returns a waiting container status.
func waiting(reason string) v1.ContainerStatus {
	return v1.ContainerStatus{State: v1.ContainerState{Waiting: &v1.ContainerStateWaiting{Reason: reason}}}
}

// restarted returns the container status with restarts added, the last of which was 2 weeks and 3 days ago.
func restarted(status v1.ContainerStatus, count int32) v1.ContainerStatus {
	status.RestartCount = count
	status.LastTerminationState.Terminated = &v1.ContainerStateTerminated{
		FinishedAt: metav1.NewTime(time.Now().Add(-17 * 24 * time.Hour)),
	}

	return status
}

// withConditions returns the pod with the given conditions.
func withConditions(pod *v1.Pod, conditions ...v1.PodCondition) *v1.Pod {
	pod.Status.Conditions = conditions

	return pod
}

// deleted returns the pod marked for deletion, with the given status reason.
func deleted(pod *v1.Pod, reason string) *v1.Pod {
	pod.DeletionTimestamp = new(metav1.Now())
	pod.Status.Reason = reason

	return pod
}

func TestPodDetails(t *testing.T) {
	t.Parallel()

	const statusRunning = "Running"

	ready := v1.PodCondition{Type: v1.PodReady, Status: v1.ConditionTrue}
	initialized := v1.PodCondition{Type: v1.PodInitialized, Status: v1.ConditionTrue}
	gated := v1.PodCondition{Type: v1.PodScheduled, Reason: "SchedulingGated"}

	tests := []struct {
		name     string
		pod      *v1.Pod
		expected k8s.PodInfo
	}{
		{
			name: "running",
			pod: podWith(
				v1.PodRunning, []v1.ContainerStatus{running(true), running(true)}, nil, false,
			),
			expected: k8s.PodInfo{
				ReadyContainers: 2, TotalContainers: 2, Status: statusRunning, Restarts: "0",
			},
		},
		{
			name: "one container not ready",
			pod: podWith(
				v1.PodRunning, []v1.ContainerStatus{running(true), running(false)}, nil, false,
			),
			expected: k8s.PodInfo{
				ReadyContainers: 1, TotalContainers: 2, Status: statusRunning, Restarts: "0",
			},
		},
		{
			name: "pod reason",
			pod: func() *v1.Pod {
				pod := podWith(v1.PodFailed, []v1.ContainerStatus{{}}, nil, false)
				pod.Status.Reason = "Evicted"

				return pod
			}(),
			expected: k8s.PodInfo{TotalContainers: 1, Status: "Evicted", Restarts: "0"},
		},
		{
			name:     "scheduling gated",
			pod:      withConditions(podWith(v1.PodPending, nil, nil, false), gated),
			expected: k8s.PodInfo{Status: "SchedulingGated", Restarts: "0"},
		},
		{
			name: "container waiting with restarts",
			pod: podWith(
				v1.PodRunning,
				[]v1.ContainerStatus{restarted(waiting("CrashLoopBackOff"), 3)}, nil, false,
			),
			expected: k8s.PodInfo{TotalContainers: 1, Status: "CrashLoopBackOff", Restarts: "3 (2w3d ago)"},
		},
		{
			name: "container terminated with reason",
			pod: podWith(
				v1.PodFailed, []v1.ContainerStatus{terminated("OOMKilled", 0, 137)}, nil, false,
			),
			expected: k8s.PodInfo{TotalContainers: 1, Status: "OOMKilled", Restarts: "0"},
		},
		{
			name:     "container terminated by signal",
			pod:      podWith(v1.PodFailed, []v1.ContainerStatus{terminated("", 15, 0)}, nil, false),
			expected: k8s.PodInfo{TotalContainers: 1, Status: "Signal:15", Restarts: "0"},
		},
		{
			name:     "container terminated with exit code",
			pod:      podWith(v1.PodFailed, []v1.ContainerStatus{terminated("", 0, 1)}, nil, false),
			expected: k8s.PodInfo{TotalContainers: 1, Status: "ExitCode:1", Restarts: "0"},
		},
		{
			name: "completed with a running ready container",
			pod: withConditions(podWith(v1.PodRunning,
				[]v1.ContainerStatus{running(true), terminated("Completed", 0, 0)}, nil, false), ready),
			expected: k8s.PodInfo{
				ReadyContainers: 1, TotalContainers: 2, Status: statusRunning, Restarts: "0",
			},
		},
		{
			name: "completed with a running container but pod not ready",
			pod: podWith(v1.PodRunning,
				[]v1.ContainerStatus{running(true), terminated("Completed", 0, 0)}, nil, false),
			expected: k8s.PodInfo{
				ReadyContainers: 1, TotalContainers: 2, Status: "NotReady", Restarts: "0",
			},
		},
		{
			name: "init container running",
			pod: podWith(v1.PodPending, []v1.ContainerStatus{waiting("PodInitializing")},
				[]v1.ContainerStatus{terminated("Completed", 0, 0), running(false)}, false),
			expected: k8s.PodInfo{TotalContainers: 1, Status: "Init:1/2", Restarts: "0"},
		},
		{
			name: "init container waiting",
			pod: podWith(v1.PodPending, []v1.ContainerStatus{waiting("PodInitializing")},
				[]v1.ContainerStatus{restarted(waiting("CrashLoopBackOff"), 2)}, false),
			expected: k8s.PodInfo{
				TotalContainers: 1, Status: "Init:CrashLoopBackOff", Restarts: "2 (2w3d ago)",
			},
		},
		{
			name: "init container failed with reason",
			pod: podWith(v1.PodPending, []v1.ContainerStatus{waiting("PodInitializing")},
				[]v1.ContainerStatus{terminated("Error", 0, 1)}, false),
			expected: k8s.PodInfo{TotalContainers: 1, Status: "Init:Error", Restarts: "0"},
		},
		{
			name: "init container killed by signal",
			pod: podWith(v1.PodPending, []v1.ContainerStatus{waiting("PodInitializing")},
				[]v1.ContainerStatus{terminated("", 9, 137)}, false),
			expected: k8s.PodInfo{TotalContainers: 1, Status: "Init:Signal:9", Restarts: "0"},
		},
		{
			name: "init container failed with exit code",
			pod: podWith(v1.PodPending, []v1.ContainerStatus{waiting("PodInitializing")},
				[]v1.ContainerStatus{terminated("", 0, 2)}, false),
			expected: k8s.PodInfo{TotalContainers: 1, Status: "Init:ExitCode:2", Restarts: "0"},
		},
		{
			name: "init container failed but pod initialized",
			pod: withConditions(podWith(v1.PodRunning, []v1.ContainerStatus{running(true)},
				[]v1.ContainerStatus{terminated("Error", 0, 1)}, false), initialized),
			expected: k8s.PodInfo{
				ReadyContainers: 1, TotalContainers: 1, Status: "Init:Error", Restarts: "0",
			},
		},
		{
			name: "init containers done, restarts not counted",
			pod: podWith(v1.PodRunning, []v1.ContainerStatus{running(true)},
				[]v1.ContainerStatus{restarted(terminated("Completed", 0, 0), 4)}, false),
			expected: k8s.PodInfo{
				ReadyContainers: 1, TotalContainers: 1, Status: statusRunning, Restarts: "0",
			},
		},
		{
			name: "sidecar running, restarts counted",
			pod: podWith(v1.PodRunning, []v1.ContainerStatus{running(true)},
				[]v1.ContainerStatus{restarted(running(true), 1)}, true),
			expected: k8s.PodInfo{
				ReadyContainers: 2, TotalContainers: 2, Status: statusRunning, Restarts: "1 (2w3d ago)",
			},
		},
		{
			name: "terminating",
			pod:  deleted(podWith(v1.PodRunning, []v1.ContainerStatus{running(true)}, nil, false), ""),
			expected: k8s.PodInfo{
				ReadyContainers: 1, TotalContainers: 1, Status: "Terminating", Restarts: "0",
			},
		},
		{
			name:     "deleted after succeeding",
			pod:      deleted(podWith(v1.PodSucceeded, []v1.ContainerStatus{{}}, nil, false), ""),
			expected: k8s.PodInfo{TotalContainers: 1, Status: "Succeeded", Restarts: "0"},
		},
		{
			name: "node lost",
			pod: deleted(
				podWith(v1.PodRunning, []v1.ContainerStatus{running(true)}, nil, false), "NodeLost",
			),
			expected: k8s.PodInfo{ReadyContainers: 1, TotalContainers: 1, Status: "Unknown", Restarts: "0"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := k8s.PodDetails(tt.pod); got != tt.expected {
				t.Errorf("expected %+v, got %+v", tt.expected, got)
			}
		})
	}
}
