package k8s_test

import (
	"context"
	"testing"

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

			node := &v1.Node{ObjectMeta: metav1.ObjectMeta{Labels: tt.labels}}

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

/* TODO: Need to set up the status on the mocked pod.
func TestPodDetails(t *testing.T) {
	t.Parallel()

	// Create a fake client.
	client := fake.NewClientset()

	// Create a fake pod.
	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      TestPodName,
			Namespace: "default",
		},
	}
	_, err := client.CoreV1().Pods("default").Create(context.Background(), pod, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("error creating pod: %v", err)
	}

	// Get the pod details.
	details := PodDetails(pod)
	t.Fatalf("[%d] [%d] [%s] [%s]",
		details.ReadyContainers, details.TotalContainers, details.Status, detauls.Restarts)
}
*/
