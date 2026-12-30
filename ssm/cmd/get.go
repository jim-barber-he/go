package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/MakeNowJust/heredoc/v2"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/jim-barber-he/go/aws"
	"github.com/jim-barber-he/go/util"
	"github.com/spf13/cobra"
)

// Commandline options.
type getOptions struct {
	brief bool
	full  bool
	json  bool
	root  *rootOptions
}

// getLong is the long description for the get command.
const getLong = `
	Retrieve a parameter from the AWS SSM parameter store for a given environment.

	By default it will retrieve and show just the parameter's value.
	Passing the --brief flag will show the parameter name and value.
	Passing the --full flag will show all sorts of details about the parameter including its value.
	Passing the --json flag will output the result in JSON format.

	It doesn't make sense to pass both the --brief and --full flags together.

	You can also add a :$VERSION_NUMBER suffix to the parameter name to retrieve a specific version of a parameter.
`

// newGetCmd returns the get command.
func newGetCmd(root *rootOptions) *cobra.Command {
	opts := &getOptions{root: root}

	getCmd := &cobra.Command{
		Use:   "get [flags] ENVIRONMENT PARAMETER[:VERSION_NUMBER]",
		Short: "Retrieve a parameter from the AWS SSM parameter store",
		Long:  heredoc.Doc(getLong),
		Args:  cobra.ExactArgs(2),
		PreRunE: func(_ *cobra.Command, args []string) error {
			err := validateGetOptions(opts)
			if err != nil {
				return err
			}

			return validateEnvironment(args[0])
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return doGet(cmd.Context(), cmd.OutOrStdout(), opts, args)
		},
		SilenceErrors: true,
		ValidArgsFunction: func(
			_ *cobra.Command, args []string, _ string,
		) ([]string, cobra.ShellCompDirective) {
			return getCompletionHelp(args)
		},
	}

	getCmd.Flags().BoolVar(&opts.brief, "brief", false, "Show the parameter name and value")
	getCmd.Flags().BoolVarP(&opts.full, "full", "f", false, "Show all details for the parameter")
	getCmd.Flags().BoolVar(&opts.json, "json", false, "Output the parameter in JSON format")

	return getCmd
}

// getCompletionHelp provides shell completion help for the get command.
func getCompletionHelp(args []string) ([]string, cobra.ShellCompDirective) {
	var completionHelp []cobra.Completion

	switch {
	case len(args) == 0:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "dev, test*, or prod*")
	case len(args) == 1:
		completionHelp = cobra.AppendActiveHelp(
			completionHelp,
			"The path of the SSM parameter, optionally followed by a colon and version number",
		)
	default:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "No more arguments")
	}

	return completionHelp, cobra.ShellCompDirectiveNoFileComp
}

// validateGetOptions validates the get command options.
func validateGetOptions(opts *getOptions) error {
	if opts.brief && opts.full {
		return newBriefAndFullError()
	}

	return nil
}

// doGet fetches a parameter from the SSM parameter store.
// args[0] is the name of the AWS Profile to use when accessing the SSM parameter store.
// args[1] is the path of the SSM parameter to get.
func doGet(ctx context.Context, out io.Writer, opts *getOptions, args []string) error {
	ssmClient, err := getSSMClient(ctx, opts.root, args[0])
	if err != nil {
		return err
	}

	param := getSSMPath(args[0], args[1])

	par, err := aws.SSMGet(ctx, ssmClient, param, opts.full)
	if err != nil {
		if _, ok := errors.AsType[*types.ParameterNotFound](err); ok {
			fmt.Fprintf(out, "Parameter %s is not found.\n", args[1])

			return nil
		}

		return fmt.Errorf("%w: %w", errGetSSMParameter, err)
	}

	return displayGetParameter(out, opts, &par)
}

// displayGetParameter writes a parameter to out formatted according to the command line flags.
func displayGetParameter(out io.Writer, opts *getOptions, par *aws.SSMParameter) error {
	switch {
	case opts.brief && opts.json:
		b, err := util.MarshalWithFields(par, "name", "value")
		if err != nil {
			return fmt.Errorf("failed to marshal parameter to JSON: %w", err)
		}

		fmt.Fprintln(out, string(b))

	case opts.brief:
		fmt.Fprintf(out, "%s = %s\n", par.Name, par.Value)

	case opts.full:
		par.Print(out, false, opts.json)

	case opts.json:
		b, err := util.MarshalWithFields(par, "value")
		if err != nil {
			return fmt.Errorf("failed to marshal parameter to JSON: %w", err)
		}

		fmt.Fprintln(out, string(b))

	default:
		fmt.Fprintln(out, par.Value)
	}

	return nil
}
