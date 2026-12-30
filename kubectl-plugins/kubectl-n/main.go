/*
A kubectl plugin to implement the 'kubectl n' command when placed in your PATH.

This is like 'kubectl get nodes' but shows some additional columns.
It also summarises any warnings/errors for the nodes at the end of the list.
*/
package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/jim-barber-he/go/k8s"
	"github.com/jim-barber-he/go/texttable"
	"github.com/jim-barber-he/go/util"
	flag "github.com/spf13/pflag"
	v1 "k8s.io/api/core/v1"
)

const tick = "\u2713"

// nodeFilter is a regex flag and the node field it is matched against.
type nodeFilter struct {
	regex *util.RegexValue
	field func(node *v1.Node) string
}

// tableRow represents a row in the output table.
type tableRow struct {
	Name          string `title:"NAME"`
	Ok            string `title:"OK"`
	Age           string `title:"AGE"`
	Version       string `title:"VERSION"`
	Runtime       string `title:"RUNTIME"`
	Type          string `title:"TYPE,omitempty"`
	Spot          string `title:"SPOT,omitempty"`
	AZ            string `title:"AZ,omitempty"`
	InstanceID    string `title:"INSTANCE-ID,omitempty"`
	IP            string `title:"IP-ADDRESS,omitempty"`
	InstanceGroup string `title:"INSTANCE-GROUP,omitempty"`
	KernelVersion string `title:"KERNEL-VERSION,omitempty"`
	OSImage       string `title:"OS-IMAGE,omitempty"`
	Architecture  string `title:"ARCH,omitempty"`
}

func main() {
	var (
		arch          util.RegexValue
		instanceGroup util.RegexValue
		instanceType  util.RegexValue
		ip            util.RegexValue
		name          util.RegexValue
	)

	flag.Var(&arch, "arch", "Filter nodes by architecture regex")
	flag.Var(&instanceGroup, "instance-group", "Filter nodes by instance group regex")
	flag.Var(&instanceType, "instance-type", "Filter nodes by instance type regex")
	flag.Var(&ip, "ip", "Filter nodes by IP address regex")
	flag.Var(&name, "name", "Filter nodes by name regex")

	kubeContext := flag.String("context", "", "The name of the kubeconfig context to use")
	noHeaders := flag.Bool("no-headers", false, "Do not display table headers")
	unhealthy := flag.Bool("unhealthy", false, "Only show nodes where the status is not OK")
	version := flag.BoolP("version", "v", false, "Display the version of this tool")
	wide := flag.BoolP("wide", "w", false, "Add KernelVersion, OSImage, and Architecture columns")

	flag.Parse()

	if *version {
		util.DisplayVersion(os.Stdout, "kubectl-n")

		return
	}

	ctx := context.Background()

	clientset, err := k8s.Client(*kubeContext)
	if err != nil {
		log.Fatal(err)
	}

	nodes, err := k8s.ListNodes(ctx, clientset)
	if err != nil {
		log.Fatalf("Error listing nodes: %v", err)
	}

	// Remove nodes that don't match the various filtering options.
	nodes.Items = filterNodes(nodes.Items, []nodeFilter{
		{&arch, func(node *v1.Node) string { return node.Status.NodeInfo.Architecture }},
		{&instanceGroup, k8s.NodeInstanceGroup},
		{&instanceType, func(node *v1.Node) string { return node.Labels["node.kubernetes.io/instance-type"] }},
		{&ip, func(node *v1.Node) string { return node.Annotations["alpha.kubernetes.io/provided-node-ip"] }},
		{&name, func(node *v1.Node) string { return node.Name }},
	})

	if len(nodes.Items) == 0 {
		log.Fatal("No nodes found")
	}

	displayNodes(nodes.Items, *wide, *unhealthy, *noHeaders)
}

// displayNodes displays the nodes in a table sorted by instance group, AZ and name, followed by any warning messages
// for them.
// If unhealthy is true, nodes that are OK are left out of the table.
func displayNodes(nodes []v1.Node, wide, unhealthy, noHeaders bool) {
	var tbl texttable.Table[*tableRow]

	warnings := make(map[string][]string)

	for _, node := range nodes {
		row := createTableRow(&node, wide)

		// Keep track of any warning messages for the node and a status to reflect if there are problems.
		status, messages := getNodeStatus(node.Status.Conditions)
		warnings[node.Name] = messages

		// If the --unhealthy flag is set don't include nodes that are OK.
		if unhealthy && status == tick {
			continue
		}

		if node.Spec.Unschedulable {
			status += " *"

			warnings[node.Name] = append(warnings[node.Name], "Scheduling Disabled")
		}

		row.Ok = status

		tbl.Append(&row)
	}

	// Sort function to sort the rows slice by InstanceGroup, then AZ, then Name when iterating through it.
	slices.SortFunc(tbl.Rows, func(a, b *tableRow) int {
		return cmp.Or(
			cmp.Compare(a.InstanceGroup, b.InstanceGroup),
			cmp.Compare(a.AZ, b.AZ),
			cmp.Compare(a.Name, b.Name),
		)
	})

	// Display the table.
	if noHeaders {
		tbl.WriteNoHeaders()
	} else {
		tbl.Write()
	}

	// Display any warning messages for the nodes.
	printWarnings(os.Stdout, warnings)
}

// createTableRow creates a tableRow struct from a v1.Node struct.
func createTableRow(node *v1.Node, wide bool) tableRow {
	var row tableRow

	// Just keep the hostname and strip off any domain name.
	row.Name = strings.Split(node.Name, ".")[0]

	row.Age = util.FormatAge(node.CreationTimestamp.Time)
	row.Version = node.Status.NodeInfo.KubeletVersion

	if wide {
		row.Runtime = node.Status.NodeInfo.ContainerRuntimeVersion
		row.KernelVersion = node.Status.NodeInfo.KernelVersion
		row.OSImage = node.Status.NodeInfo.OSImage
		row.Architecture = node.Status.NodeInfo.Architecture
	} else {
		row.Runtime = util.LastSplitItem(node.Status.NodeInfo.ContainerRuntimeVersion, "/")
	}

	// Additional columns for AWS EC2 instances are from this point on.

	row.Type = node.Labels["node.kubernetes.io/instance-type"]

	if k8s.NodeIsSpot(node) {
		row.Spot = tick
	} else {
		row.Spot = "x"
	}

	row.AZ = k8s.NodeAZ(node)

	// The external AWS controller manager sets the node names to the Instance ID,
	// while the old AWS code in k8s sets it to the DNS name that contains the IP address.
	// Depending on which one is used will determine if the InstanceID or IP value is set.
	if strings.HasPrefix(node.Name, "ip-") {
		row.InstanceID = util.LastSplitItem(node.Spec.ProviderID, "/")
	} else {
		row.IP = node.Annotations["alpha.kubernetes.io/provided-node-ip"]
	}

	row.InstanceGroup = k8s.NodeInstanceGroup(node)

	return row
}

// filterNodes removes the nodes that don't match the regexes of the flags that were set.
func filterNodes(nodes []v1.Node, filters []nodeFilter) []v1.Node {
	for _, filter := range filters {
		if re := filter.regex.Regexp(); re != nil {
			nodes = slices.DeleteFunc(nodes, func(node v1.Node) bool {
				return !re.MatchString(filter.field(&node))
			})
		}
	}

	return nodes
}

// getNodeStatus looks at the conditions of a node and returns the node's status and any associated warning messages.
func getNodeStatus(conditions []v1.NodeCondition) (string, []string) {
	const (
		conditionFalse v1.ConditionStatus = "False"
		conditionTrue  v1.ConditionStatus = "True"
	)

	var (
		goodStatuses = map[v1.NodeConditionType]v1.ConditionStatus{
			"ContainerRuntimeReady":       conditionTrue,
			"ContainerRuntimeUnhealthy":   conditionFalse,
			"CorruptDockerOverlay2":       conditionFalse,
			"CPUPressure":                 conditionFalse,
			"DiskPressure":                conditionFalse,
			"FrequentContainerdRestart":   conditionFalse,
			"FrequentDockerRestart":       conditionFalse,
			"FrequentKubeletRestart":      conditionFalse,
			"FrequentUnregisterNetDevice": conditionFalse,
			"KernelDeadlock":              conditionFalse,
			"KernelReady":                 conditionTrue,
			"KubeletUnhealthy":            conditionFalse,
			"MemoryPressure":              conditionFalse,
			"NetworkingReady":             conditionTrue,
			"NetworkUnavailable":          conditionFalse,
			"OutOfDisk":                   conditionFalse,
			"PIDPressure":                 conditionFalse,
			"ReadonlyFilesystem":          conditionFalse,
			"Ready":                       conditionTrue,
			"StorageReady":                conditionTrue,
		}
		messages []string
	)

	status := tick

	for _, condition := range conditions {
		expectedStatus, ok := goodStatuses[condition.Type]
		if !ok {
			log.Printf(
				"Warning, we haven't covered all conditions - Please add %s to goodStatuses",
				condition.Type,
			)

			continue
		}

		if condition.Status != expectedStatus {
			messages = append(messages, fmt.Sprintf(
				"Node condition %s is now: %s, message: \"%s\"",
				condition.Type, condition.Status, condition.Message,
			))
		}
	}

	if len(messages) > 0 {
		status = "x"
	}

	return status, messages
}

// printWarnings writes any warning messages that were collected for the nodes to out.
func printWarnings(out io.Writer, warnings map[string][]string) {
	for _, nodeName := range slices.Sorted(maps.Keys(warnings)) {
		messages := warnings[nodeName]
		if len(messages) > 0 {
			fmt.Fprintln(out)

			for _, message := range messages {
				fmt.Fprintf(out, "%s: %s\n", nodeName, message)
			}
		}
	}
}
