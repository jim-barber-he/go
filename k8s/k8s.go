/*
Package k8s provides common Kubernetes functions to be used by other packages.
*/
package k8s

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jim-barber-he/go/util"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// PodInfo holds some information about a pod as returned by the PodDetails function.
type PodInfo struct {
	ReadyContainers int
	TotalContainers int
	Status          string
	Restarts        string
}

var (
	errClientConfig        = errors.New("failed to create Kubernetes client configuration")
	errClientset           = errors.New("failed to create Kubernetes clientset")
	errGettingNamespace    = errors.New("error getting namespace")
	errGettingNode         = errors.New("error getting node")
	errGettingNodes        = errors.New("error getting nodes")
	errGettingPods         = errors.New("error getting pods")
	errKubeContextNotFound = errors.New("context not found in kubeconfig")
	errLoadKubeconfig      = errors.New("failed to load kubeconfig")
)

// buildConfigFromFlags creates a Kubernetes client configuration from the provided kubeconfig path and context.
// Based on clientcmd.BuildConfigFromFlags from the kubernetes go-client but with the added `context` parameter to set
// `CurrentContext`, and with the unneeded masterUrl parameter removed.
func buildConfigFromFlags(kubeconfigPath, context string) (*rest.Config, error) {
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		&clientcmd.ClientConfigLoadingRules{ExplicitPath: kubeconfigPath},
		&clientcmd.ConfigOverrides{
			CurrentContext: context,
		}).ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errClientConfig, err)
	}

	return config, nil
}

// Client returns a Kubernetes client.
func Client(kubeContext string) (*kubernetes.Clientset, error) {
	config, err := buildConfigFromFlags(KubeConfig(), kubeContext)
	if err != nil {
		return nil, err
	}

	// Create the clientset.
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errClientset, err)
	}

	return clientset, nil
}

// GetNamespace returns a namespace.
func GetNamespace(ctx context.Context, client kubernetes.Interface, name string) (*v1.Namespace, error) {
	ptr, err := client.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		err = fmt.Errorf("%w %s: %w", errGettingNamespace, name, err)

		return nil, err
	}

	return ptr, nil
}

// GetNode returns a node.
func GetNode(ctx context.Context, client kubernetes.Interface, name string) (*v1.Node, error) {
	ptr, err := client.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("%w %s: %w", errGettingNode, name, err)
	}

	return ptr, nil
}

// HasPodReadyCondition returns true if the pod has a condition type of "Ready" with a status of "True".
func HasPodReadyCondition(conditions []v1.PodCondition) bool {
	for _, condition := range conditions {
		if condition.Type == v1.PodReady && condition.Status == v1.ConditionTrue {
			return true
		}
	}

	return false
}

// IsPodInitializedConditionTrue returns true if the pod has a condition type of "Initialized" with a status of "True".
func IsPodInitializedConditionTrue(status *v1.PodStatus) bool {
	for _, condition := range status.Conditions {
		if condition.Type == v1.PodInitialized && condition.Status == v1.ConditionTrue {
			return true
		}
	}

	return false
}

// IsRestartableInitContainer returns true if an init container has its RestartPolicy set to "Always".
func IsRestartableInitContainer(initContainer *v1.Container) bool {
	if initContainer == nil || initContainer.RestartPolicy == nil {
		return false
	}

	return *initContainer.RestartPolicy == v1.ContainerRestartPolicyAlways
}

// KubeConfig returns the user's kube config file.
func KubeConfig() string {
	configAccess := clientcmd.NewDefaultPathOptions()

	return configAccess.GetDefaultFilename()
}

// ListNodes returns a list of Kubernetes nodes.
func ListNodes(ctx context.Context, client kubernetes.Interface) (*v1.NodeList, error) {
	nodes, err := client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errGettingNodes, err)
	}

	return nodes, nil
}

// ListPods returns a list of Kubernetes pods.
// If namespace is an empty string then pods from all namespaces are returned.
func ListPods(
	ctx context.Context, client kubernetes.Interface, namespace, labelSelector string,
) (*v1.PodList, error) {
	listOptions := metav1.ListOptions{}
	if labelSelector != "" {
		listOptions.LabelSelector = labelSelector
	}

	pods, err := client.CoreV1().Pods(namespace).List(ctx, listOptions)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errGettingPods, err)
	}

	return pods, nil
}

// Namespace returns the namespace name that is selected (or "default" if it is not set) for a context in kubeconfig.
// If the context that is passed in is an empty string, fall back to the selected context in kubeconfig.
// If that's not set either, then just return the "default" namespace.
func Namespace(kubeContext string) (string, error) {
	config, err := clientcmd.LoadFromFile(KubeConfig())
	if err != nil {
		return "", fmt.Errorf("%w: %w", errLoadKubeconfig, err)
	}

	if kubeContext == "" {
		if config.CurrentContext == "" {
			return "default", nil
		}

		kubeContext = config.CurrentContext
	}

	context, exists := config.Contexts[kubeContext]
	if !exists {
		return "", fmt.Errorf("%w: %s", errKubeContextNotFound, kubeContext)
	}

	ns := context.Namespace
	if ns == "" {
		ns = "default"
	}

	return ns, nil
}

// NodeAZ returns the letter of the AWS availability zone that a node is in, such as "a" for ap-southeast-2a.
func NodeAZ(node *v1.Node) string {
	return util.LastSplitItem(node.Labels["topology.kubernetes.io/zone"], "")
}

// NodeInstanceGroup returns the kOps instance group or EKS node group that a node belongs to.
func NodeInstanceGroup(node *v1.Node) string {
	return cmp.Or(
		node.Labels["kops.k8s.io/instancegroup"],
		node.Labels["eks.amazonaws.com/nodegroup"],
	)
}

// NodeIsSpot reports whether a node is an AWS spot instance.
func NodeIsSpot(node *v1.Node) bool {
	return node.Labels["node-role.kubernetes.io/spot-worker"] != ""
}

// podState holds the READY, STATUS and RESTARTS values for a pod as they are worked out from its containers.
type podState struct {
	initializing    bool
	ready           int
	restarts        restartInfo
	sidecarRestarts restartInfo
	status          string
}

// restartInfo holds the number of times containers have restarted, and when the most recent restart was.
type restartInfo struct {
	count int
	last  time.Time
}

// String returns the restarts as shown in the RESTARTS column of kubectl output, such as "3 (2d4h ago)".
func (r *restartInfo) String() string {
	restarts := strconv.Itoa(r.count)
	if r.count != 0 && !r.last.IsZero() {
		restarts += fmt.Sprintf(" (%s ago)", util.FormatAge(r.last))
	}

	return restarts
}

// add includes a container's restarts.
func (r *restartInfo) add(status *v1.ContainerStatus) {
	r.count += int(status.RestartCount)

	terminated := status.LastTerminationState.Terminated
	if terminated != nil && r.last.Before(terminated.FinishedAt.Time) {
		r.last = terminated.FinishedAt.Time
	}
}

// PodDetails returns details on pods as you would see in the READY, STATUS, and RESTARTS columns of kubectl output.
// The READY would be built up via "readyContainers/totalContainers".
// Based on: printPod() function in pkg/printers/internalversion/printers.go of the kubernetes source code.
func PodDetails(pod *v1.Pod) PodInfo {
	totalContainers := len(pod.Spec.Containers)

	initContainers := make(map[string]*v1.Container, len(pod.Spec.InitContainers))
	for i := range pod.Spec.InitContainers {
		initContainers[pod.Spec.InitContainers[i].Name] = &pod.Spec.InitContainers[i]
		if IsRestartableInitContainer(&pod.Spec.InitContainers[i]) {
			totalContainers++
		}
	}

	state := podState{status: initialPodStatus(pod)}
	state.addInitContainers(pod, initContainers)

	if !state.initializing || IsPodInitializedConditionTrue(&pod.Status) {
		state.restarts = state.sidecarRestarts
		state.addContainers(pod)
	}

	if pod.DeletionTimestamp != nil {
		switch {
		case pod.Status.Reason == "NodeLost":
			state.status = "Unknown"
		case pod.Status.Phase != v1.PodFailed && pod.Status.Phase != v1.PodSucceeded:
			state.status = "Terminating"
		}
	}

	return PodInfo{
		ReadyContainers: state.ready,
		TotalContainers: totalContainers,
		Status:          state.status,
		Restarts:        state.restarts.String(),
	}
}

// initialPodStatus returns the status of a pod before its containers are looked at.
func initialPodStatus(pod *v1.Pod) string {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == v1.PodScheduled && condition.Reason == "SchedulingGated" {
			return "SchedulingGated"
		}
	}

	return cmp.Or(pod.Status.Reason, string(pod.Status.Phase))
}

// addInitContainers works through the init containers until it finds one that has not finished, and sets the status
// from it.
// Restartable init containers (sidecars) that have started count towards the ready containers instead.
func (s *podState) addInitContainers(pod *v1.Pod, initContainers map[string]*v1.Container) {
	for idx := range pod.Status.InitContainerStatuses {
		icStatus := &pod.Status.InitContainerStatuses[idx]
		restartable := IsRestartableInitContainer(initContainers[icStatus.Name])

		s.restarts.add(icStatus)

		if restartable {
			s.sidecarRestarts.add(icStatus)
		}

		switch {
		case icStatus.State.Terminated != nil && icStatus.State.Terminated.ExitCode == 0:
			continue
		case restartable && icStatus.Started != nil && *icStatus.Started:
			if icStatus.Ready {
				s.ready++
			}

			continue
		}

		s.status = initContainerStatus(icStatus, idx, len(pod.Spec.InitContainers))
		s.initializing = true

		return
	}
}

// initContainerStatus returns the pod status for an init container that has not finished, where idx is its position
// in the list of init containers.
func initContainerStatus(icStatus *v1.ContainerStatus, idx, total int) string {
	switch {
	case icStatus.State.Terminated != nil:
		// Initialization has failed.
		return "Init:" + terminatedStatus(icStatus.State.Terminated)
	case icStatus.State.Waiting != nil &&
		icStatus.State.Waiting.Reason != "" &&
		icStatus.State.Waiting.Reason != "PodInitializing":
		return "Init:" + icStatus.State.Waiting.Reason
	default:
		return fmt.Sprintf("Init:%d/%d", idx, total)
	}
}

// addContainers sets the status from the pod's containers and counts the ready ones.
func (s *podState) addContainers(pod *v1.Pod) {
	hasRunning := false

	for _, cStatus := range slices.Backward(pod.Status.ContainerStatuses) {
		s.restarts.add(&cStatus)

		switch {
		case cStatus.State.Waiting != nil && cStatus.State.Waiting.Reason != "":
			s.status = cStatus.State.Waiting.Reason
		case cStatus.State.Terminated != nil:
			s.status = terminatedStatus(cStatus.State.Terminated)
		case cStatus.Ready && cStatus.State.Running != nil:
			hasRunning = true
			s.ready++
		}
	}

	// Change pod status back to "Running" if there is at least one container still reporting as "Running"
	// status.
	if s.status == "Completed" && hasRunning {
		if HasPodReadyCondition(pod.Status.Conditions) {
			s.status = "Running"
		} else {
			s.status = "NotReady"
		}
	}
}

// terminatedStatus returns the reason a container terminated, or its signal or exit code if there is no reason.
func terminatedStatus(terminated *v1.ContainerStateTerminated) string {
	switch {
	case terminated.Reason != "":
		return terminated.Reason
	case terminated.Signal != 0:
		return fmt.Sprintf("Signal:%d", terminated.Signal)
	default:
		return fmt.Sprintf("ExitCode:%d", terminated.ExitCode)
	}
}
