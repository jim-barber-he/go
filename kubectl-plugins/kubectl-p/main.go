/*
A kubectl plugin to implement the 'kubectl p' command when placed in your PATH.

This is a bit like 'kubectl get pods -o wide' but shows columns with more detail on the node and AWS availability zone.
*/
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"runtime/pprof"
	"slices"

	"github.com/jim-barber-he/go/k8s"
	"github.com/jim-barber-he/go/texttable"
	"github.com/jim-barber-he/go/util"
	flag "github.com/spf13/pflag"
	"golang.org/x/sync/errgroup"
	v1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"
)

const tick = "\u2713"

var errNoPodsFound = errors.New("no pods found")

// filePath is a custom flag type for file paths.
type filePath string

// Implement the pflag.Value interface for filePath.
func (f *filePath) Set(s string) error {
	*f = filePath(s)

	return nil
}
func (f *filePath) String() string { return string(*f) }
func (f *filePath) Type() string   { return "filename" }

// podFilter is a regex flag and the pod field it is matched against.
// The field function returns false if the field cannot be found for the pod.
// If exclude is true, pods that match are removed instead of those that don't.
type podFilter struct {
	regex   *util.RegexValue
	field   func(pod *v1.Pod) (string, bool)
	exclude bool
}

// tableRow represents a row in the output table.
type tableRow struct {
	Namespace string `title:"NAMESPACE,omitempty"`
	Name      string `title:"NAME"`
	Ready     string `title:"READY"`
	Status    string `title:"STATUS"`
	Restarts  string `title:"RESTARTS"`
	Age       string `title:"AGE"`
	IP        string `title:"IP"`
	Node      string `title:"NODE"`
	Spot      string `title:"SPOT"`
	AZ        string `title:"AZ,omitempty"`
}

// Commandline options.
type options struct {
	allNamespaces bool
	instanceGroup util.RegexValue
	ip            util.RegexValue
	kubeContext   string
	labelSelector string
	name          util.RegexValue
	namespace     string
	node          util.RegexValue
	noHeaders     bool
	notName       util.RegexValue
	notStatus     util.RegexValue
	profileCPU    filePath
	profileMemory filePath
	status        util.RegexValue
	version       bool
}

func main() {
	var opts options

	flag.BoolVarP(
		&opts.allNamespaces,
		"all-namespaces",
		"A",
		false,
		"List the pods across all namespaces. Overrides --namespace / -n",
	)
	flag.StringVar(&opts.kubeContext, "context", "", "The name of the kubeconfig context to use")
	flag.Var(
		&opts.instanceGroup,
		"instance-group", "Limit output to pods running on nodes with an instance group matching this regex",
	)
	flag.Var(&opts.ip, "ip", "Limit output to pods with an IP address matching this regex")
	flag.StringVarP(&opts.labelSelector, "selector", "l", "", "Selector (label query) to filter on")
	flag.Var(&opts.name, "name", "Limit output to pods with names matching this regex")
	flag.StringVarP(&opts.namespace, "namespace", "n", "", "If present, the namespace scope for this CLI request")
	flag.Var(&opts.node, "node", "Limit output to pods running on nodes matching this regex")
	flag.BoolVar(&opts.noHeaders, "no-headers", false, "Do not display table headers")
	flag.Var(&opts.notName, "not-name", "Limit output to pods with names not matching this regex")
	flag.Var(&opts.notStatus, "not-status", "Limit output to pods with a status not matching this regex")
	flag.Var(&opts.profileCPU, "profile-cpu", "Produce pprof cpu profiling output in supplied file")
	flag.Var(&opts.profileMemory, "profile-mem", "Produce pprof memory profiling output in supplied file")
	flag.Var(&opts.status, "status", "Limit output to pods with a status matching this regex")
	flag.BoolVarP(&opts.version, "version", "v", false, "Print the version of this tool")
	flag.Parse()

	if opts.version {
		util.DisplayVersion(os.Stdout, "kubectl-p")

		return
	}

	// Have run() do the main work so that it can use defer statements,
	// while still giving us, the ability to use os.Exit(1) or log.Fatal*.
	err := run(opts)
	if err != nil {
		log.Fatalln(err)
	}
}

// run is the main part of the program.
func run(opts options) error {
	// CPU profiling.
	if opts.profileCPU != "" {
		stopCPUProfile, err := startCPUProfile(string(opts.profileCPU))
		if err != nil {
			return err
		}

		defer stopCPUProfile()
	}

	ctx := context.Background()

	clientset, err := k8s.Client(opts.kubeContext)
	if err != nil {
		return err //nolint:wrapcheck // k8s errors already have context.
	}

	// Select the namespace to look at based on the command line options passed.
	namespace, err := selectNamespace(ctx, clientset, opts)
	if err != nil {
		return err
	}

	// Fetch the list of nodes and pods in parallel.
	nodes, pods, err := fetchNodesAndPods(ctx, clientset, namespace, opts.labelSelector)
	if err != nil {
		return err
	}

	// Remove pods that don't match the various filtering options.
	pods.Items = filterPods(pods.Items, podFilters(&opts, nodes))

	if len(pods.Items) == 0 {
		return fmt.Errorf("%w: No pods found matching the options passed", errNoPodsFound)
	}

	// Build and display the table for each pod.
	buildAndDisplayTable(pods, nodes, opts.allNamespaces, opts.noHeaders)

	// Memory profiling.
	if opts.profileMemory != "" {
		return writeMemoryProfile(string(opts.profileMemory))
	}

	return nil
}

// startCPUProfile starts writing a CPU profile to the named file.
// It returns a function that stops the profile and closes the file.
func startCPUProfile(path string) (func(), error) {
	file, err := os.Create(path) //nolint:gosec // The user chooses the file with a --profile-* flag.
	if err != nil {
		return nil, fmt.Errorf("failed to create CPU profile file: %w", err)
	}

	err = pprof.StartCPUProfile(file)
	if err != nil {
		closeFile(file)

		return nil, fmt.Errorf("failed to start CPU profile: %w", err)
	}

	return func() {
		pprof.StopCPUProfile()
		closeFile(file)
	}, nil
}

// writeMemoryProfile writes a heap profile to the named file.
func writeMemoryProfile(path string) error {
	file, err := os.Create(path) //nolint:gosec // The user chooses the file with a --profile-* flag.
	if err != nil {
		return fmt.Errorf("failed to create memory profile file: %w", err)
	}

	defer closeFile(file)

	// Get up-to-date statistics.
	runtime.GC()

	err = pprof.WriteHeapProfile(file)
	if err != nil {
		return fmt.Errorf("failed to write memory profile: %w", err)
	}

	return nil
}

// closeFile closes a file, logging any error.
func closeFile(file *os.File) {
	err := file.Close()
	if err != nil {
		log.Println(err)
	}
}

// buildAndDisplayTable builds the table from the pods (with some node details for the pod) and displays it.
func buildAndDisplayTable(pods *v1.PodList, nodes map[string]*v1.Node, allNamespaces, noHeaders bool) {
	var tbl texttable.Table[*tableRow]

	for i := range pods.Items {
		row := createTableRow(&pods.Items[i], nodes, allNamespaces)
		tbl.Append(&row)
	}

	// Sort function to sort the rows slice by Namespace and then Name when iterating through it.
	slices.SortFunc(tbl.Rows, func(a, b *tableRow) int {
		return cmp.Or(
			cmp.Compare(a.Namespace, b.Namespace),
			cmp.Compare(a.Name, b.Name),
		)
	})

	// Display the table.
	if noHeaders {
		tbl.WriteNoHeaders()
	} else {
		tbl.Write()
	}
}

// createTableRow creates a tableRow from a pod and node information.
func createTableRow(pod *v1.Pod, nodes map[string]*v1.Node, allNamespaces bool) tableRow {
	var row tableRow

	// Get details about the containers in the pod.
	details := k8s.PodDetails(pod)

	// Build up the table contents.
	if allNamespaces {
		row.Namespace = pod.Namespace
	}

	row.Name = pod.Name
	row.Ready = fmt.Sprintf("%d/%d", details.ReadyContainers, details.TotalContainers)
	row.Status = details.Status
	row.Restarts = details.Restarts
	row.Age = util.FormatAge(pod.CreationTimestamp.Time)
	row.IP = pod.Status.PodIP

	if row.IP == "" {
		row.IP = "?"
	}

	nodeName := pod.Spec.NodeName
	nodeInfo, nodeKnown := nodes[nodeName]

	switch {
	case nodeName == "":
		// The pod has not been scheduled to a node yet.
	case !nodeKnown:
		row.Node = nodeName + " (gone)"
	default:
		row.Node = nodeName
		row.AZ = k8s.NodeAZ(nodeInfo)

		row.Spot = "x"
		if k8s.NodeIsSpot(nodeInfo) {
			row.Spot = tick
		}
	}

	return row
}

// filterPods removes the pods that don't match the regexes of the flags that were set, or that do match for exclude
// filters.
// Pods are also removed if a filter's field cannot be found for them.
func filterPods(pods []v1.Pod, filters []podFilter) []v1.Pod {
	for _, filter := range filters {
		if re := filter.regex.Regexp(); re != nil {
			pods = slices.DeleteFunc(pods, func(pod v1.Pod) bool {
				value, ok := filter.field(&pod)

				return !ok || re.MatchString(value) == filter.exclude
			})
		}
	}

	return pods
}

// podField adapts a function that returns a pod field for use in a podFilter, where the field is always found.
func podField(field func(pod *v1.Pod) string) func(pod *v1.Pod) (string, bool) {
	return func(pod *v1.Pod) (string, bool) {
		return field(pod), true
	}
}

// podFilters returns the filters for the pod filtering flags.
// The instance group filter removes pods whose node is not in nodes.
func podFilters(opts *options, nodes map[string]*v1.Node) []podFilter {
	instanceGroup := func(pod *v1.Pod) (string, bool) {
		node, ok := nodes[pod.Spec.NodeName]
		if !ok {
			return "", false
		}

		return k8s.NodeInstanceGroup(node), true
	}
	name := podField(func(pod *v1.Pod) string { return pod.Name })
	status := podField(func(pod *v1.Pod) string { return k8s.PodDetails(pod).Status })

	return []podFilter{
		{regex: &opts.instanceGroup, field: instanceGroup},
		{regex: &opts.ip, field: podField(func(pod *v1.Pod) string { return pod.Status.PodIP })},
		{regex: &opts.name, field: name},
		{regex: &opts.node, field: podField(func(pod *v1.Pod) string { return pod.Spec.NodeName })},
		{regex: &opts.notName, field: name, exclude: true},
		{regex: &opts.notStatus, field: status, exclude: true},
		{regex: &opts.status, field: status},
	}
}

// fetchNodesAndPods fetches the list of nodes and pods in parallel.
func fetchNodesAndPods(
	ctx context.Context, clientset *kubernetes.Clientset, namespace string, labelSelector string,
) (map[string]*v1.Node, *v1.PodList, error) {
	grp := new(errgroup.Group)

	nodes := make(map[string]*v1.Node)

	grp.Go(func() error {
		nodeList, err := k8s.ListNodes(ctx, clientset)
		if err != nil {
			return fmt.Errorf("failed to list nodes: %w", err)
		}

		for i, node := range nodeList.Items {
			nodes[node.Name] = &nodeList.Items[i]
		}

		return nil
	})

	pods := &v1.PodList{}

	grp.Go(func() error {
		listPods, err := k8s.ListPods(ctx, clientset, namespace, labelSelector)
		if err != nil {
			return fmt.Errorf("failed to list pods: %w", err)
		}

		if len(listPods.Items) == 0 {
			return errNoPodsFound
		}

		*pods = *listPods

		return nil
	})

	err := grp.Wait()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to fetch nodes and/or pods: %w", err)
	}

	return nodes, pods, nil
}

// selectNamespace returns the namespace to use based on the command line options.
// An empty string means all namespaces.
func selectNamespace(ctx context.Context, clientset *kubernetes.Clientset, opts options) (string, error) {
	if opts.allNamespaces {
		return "", nil
	}

	if opts.namespace != "" {
		// Verify that the supplied namespace is valid.
		_, err := k8s.GetNamespace(ctx, clientset, opts.namespace)
		if err != nil {
			return "", fmt.Errorf("invalid namespace: %w", err)
		}

		return opts.namespace, nil
	}

	return k8s.Namespace(opts.kubeContext) //nolint:wrapcheck // k8s errors already have context.
}
