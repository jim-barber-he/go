package cmd

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/MakeNowJust/heredoc/v2"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/jim-barber-he/go/aws"
	"github.com/jim-barber-he/go/util"
	"github.com/spf13/cobra"
)

// Commandline options.
type listOptions struct {
	env         bool
	full        bool
	json        bool
	noValue     bool
	recursive   bool
	root        *rootOptions
	safeDecrypt bool
	verbose     bool
}

// listLong is the long description for the list command.
const listLong = `
	List variables from the SSM parameter store below the supplied path.

	By default it will only list the parameters directly below the supplied path.

	The default output will be one line per parameter of the form:
	'ssm_parameter_name = value'.

	If the --recursive flag is used then it will also show all parameters in the paths below the specified path.

	If the --env flag is specified the output will be formatted as environment variables,
	with the parameter names converted to uppercase and values quoted.
	This option cannot be used with the --full, --json, or --verbose flags.

	If the --full flag is specified, then more details about each parameter will be shown.
	This option cannot be used with the --verbose flag.

	If the --json flag is specified, then the output will be formatted as JSON.

	If the --no-value flag is specified, then the parameter values will not be shown.

	The --safe-decrypt flag is slower, but can handle if you have SecureStrings in your SSM parameter store that
	can't be decrypted due to their KMS key being inaccessible or deleted.

	If the --verbose flag is specified, then each parameter will be listed over multiple lines against the
	'Name', 'Value', and 'Type' fields.

	If no PATH is passed at all, then for the 'dev', 'test*', and 'prod*' environments it will look in
	'/helm/minikube/', '/helm/test*/', or '/helm/prod*/' respectively.
`

// newListCmd returns the list command.
func newListCmd(root *rootOptions) *cobra.Command {
	opts := &listOptions{root: root}

	listCmd := &cobra.Command{
		Use:   "list [flags] ENVIRONMENT [PATH]",
		Short: "List parameters from the SSM parameter store below a supplied path",
		Long:  heredoc.Doc(listLong),
		Args:  cobra.RangeArgs(1, 2),
		PreRunE: func(_ *cobra.Command, args []string) error {
			err := validateListOptions(opts)
			if err != nil {
				return err
			}

			return validateEnvironment(args[0])
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return doList(cmd.Context(), cmd.OutOrStdout(), opts, args)
		},
		SilenceErrors: true,
		ValidArgsFunction: func(
			_ *cobra.Command, args []string, _ string,
		) ([]string, cobra.ShellCompDirective) {
			return listCompletionHelp(args)
		},
	}

	listCmd.Flags().BoolVar(&opts.env, "env", false, "Display the output formatted as environment variables")
	listCmd.Flags().BoolVarP(&opts.full, "full", "f", false, "Show additional details for each parameter")
	listCmd.Flags().BoolVar(&opts.json, "json", false, "Display the output as JSON")
	listCmd.Flags().BoolVarP(&opts.noValue, "no-value", "n", false, "Do not show the parameter value")
	listCmd.Flags().BoolVarP(
		&opts.recursive, "recursive", "r", false,
		"Recursively list parameters below the parameter store path",
	)
	listCmd.Flags().BoolVarP(
		&opts.safeDecrypt, "safe-decrypt", "s", false, "Slower decrypt that can handle errors",
	)
	listCmd.Flags().BoolVarP(
		&opts.verbose, "verbose", "v", false, "Show Name, Value, and Type fields for each parameter",
	)

	return listCmd
}

// listCompletionHelp provides shell completion help for the list command.
func listCompletionHelp(args []string) ([]string, cobra.ShellCompDirective) {
	var completionHelp []cobra.Completion

	switch {
	case len(args) == 0:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "dev, test*, or prod*")
	case len(args) == 1:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "The path in the SSM parameter store to list")
	default:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "No more arguments")
	}

	return completionHelp, cobra.ShellCompDirectiveNoFileComp
}

// validateListOptions validates the list command options.
func validateListOptions(opts *listOptions) error {
	if opts.env && (opts.full || opts.json || opts.verbose) {
		return newEnvUsageError()
	}

	if opts.full && opts.verbose {
		return newFullAndVerboseError()
	}

	return nil
}

// doList will list the SSM Parameter Store parameters below the specified path.
// args[0] is the name of the AWS Profile to use when accessing the SSM parameter store.
// args[1] is the path of the SSM parameter to list.
func doList(ctx context.Context, out io.Writer, opts *listOptions, args []string) error {
	ssmClient, err := getSSMClient(ctx, opts.root, args[0])
	if err != nil {
		return err
	}

	var path string
	if len(args) > 1 {
		path = getSSMPath(args[0], args[1])
	} else {
		path = getSSMPath(args[0], "")
	}

	params, err := listParameters(ctx, opts, ssmClient, path)
	if err != nil {
		return err
	}

	displayListParameters(out, opts, params)

	return nil
}

// displayListParameters writes the list of SSM parameters formatted according to the command line flags.
func displayListParameters(out io.Writer, opts *listOptions, params []aws.SSMParameter) {
	if len(params) == 0 {
		return
	}

	// Sort function to sort the parameters by Name when iterating through them.
	slices.SortFunc(params, func(a, b aws.SSMParameter) int {
		return cmp.Compare(a.Name, b.Name)
	})

	numParams := len(params) - 1
	for idx, param := range params {
		displayListParameter(out, opts, param)

		if idx < numParams && !opts.json && (opts.full || opts.verbose) {
			fmt.Fprintln(out)
		}
	}
}

// displayListParameter writes one parameter in the format chosen by the command line flags.
func displayListParameter(out io.Writer, opts *listOptions, param aws.SSMParameter) {
	switch {
	case opts.full:
		param.Print(out, opts.noValue, opts.json)
	case opts.json:
		displayJSON(out, opts, param)
	case opts.verbose:
		displayVerbose(out, opts, param)
	default:
		displayDefault(out, opts, param)
	}
}

// displayDefault is a helper function to display a parameter in a one line format.
func displayDefault(out io.Writer, opts *listOptions, param aws.SSMParameter) {
	varLine := fmt.Sprintf("%s = %s", param.Name, param.Value)
	varName := param.Name

	if opts.env {
		varName = strings.ToUpper(path.Base(param.Name))
		varLine = fmt.Sprintf("%s=%q", varName, param.Value)
	}

	if opts.noValue {
		fmt.Fprintln(out, varName)
	} else {
		fmt.Fprintf(out, "%s\n", varLine)
	}
}

// displayJSON is a helper function to display a parameter in JSON format.
func displayJSON(out io.Writer, opts *listOptions, param aws.SSMParameter) {
	fields := []string{"name"}
	if opts.verbose {
		fields = append(fields, "type")
	}

	if !opts.noValue {
		fields = append(fields, "value")
	}

	jsonData, err := util.MarshalWithFields(param, fields...)
	if err != nil {
		fmt.Fprintf(out, "Error: failed to marshal parameter to JSON: %v\n", err)
	}

	fmt.Fprintln(out, string(jsonData))
}

// displayVerbose is a helper function to display a parameter showing its value and type on separate lines.
func displayVerbose(out io.Writer, opts *listOptions, param aws.SSMParameter) {
	fmt.Fprintf(out, "Name: %s\n", param.Name)

	if !opts.noValue {
		fmt.Fprintf(out, "Value: %s\n", param.Value)
	}

	fmt.Fprintf(out, "Type: %s\n", param.Type)

	if param.Error != "" {
		fmt.Fprintf(out, "Error: %s\n", param.Error)
	}
}

// listParameters fetches the SSM parameters handling how decryption is performed based on the safeDecrypt flag.
func listParameters(
	ctx context.Context, opts *listOptions, ssmClient *ssm.Client, path string,
) ([]aws.SSMParameter, error) {
	var (
		params []aws.SSMParameter
		err    error
	)

	if opts.safeDecrypt {
		params, err = aws.SSMListSafeDecrypt(ctx, ssmClient, path, opts.recursive, opts.full)
	} else {
		params, err = aws.SSMList(ctx, ssmClient, path, opts.recursive, opts.full)
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errListSSMParameters, path, err)
	}

	return params, nil
}
