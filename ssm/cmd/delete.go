package cmd

import (
	"context"
	"fmt"
	"io"

	"github.com/MakeNowJust/heredoc/v2"
	"github.com/jim-barber-he/go/aws"
	"github.com/spf13/cobra"
)

// Commandline options.
type deleteOptions struct {
	root    *rootOptions
	verbose bool
}

// deleteLong is the long description for the delete command.
const deleteLong = `
	Delete a parameter from the SSM parameter store.

	There is no confirmation, and once deleted you cannot recover.
`

// newDeleteCmd returns the delete command.
func newDeleteCmd(root *rootOptions) *cobra.Command {
	opts := &deleteOptions{root: root}

	deleteCmd := &cobra.Command{
		Use:   "delete [flags] ENVIRONMENT PARAMETER",
		Short: "Delete a parameter from the SSM parameter store",
		Long:  heredoc.Doc(deleteLong),
		Args:  cobra.ExactArgs(2),
		PreRunE: func(_ *cobra.Command, args []string) error {
			return validateEnvironment(args[0])
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return doDelete(cmd.Context(), cmd.OutOrStdout(), opts, args)
		},
		SilenceErrors: true,
		ValidArgsFunction: func(
			_ *cobra.Command, args []string, _ string,
		) ([]string, cobra.ShellCompDirective) {
			return deleteCompletionHelp(args)
		},
	}

	deleteCmd.Flags().BoolVarP(&opts.verbose, "verbose", "v", false, "Enable verbose output")

	return deleteCmd
}

// deleteCompletionHelp provides shell completion help for the delete command.
func deleteCompletionHelp(args []string) ([]string, cobra.ShellCompDirective) {
	var completionHelp []cobra.Completion

	switch {
	case len(args) == 0:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "dev, test*, or prod*")
	case len(args) == 1:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "The path of the SSM parameter")
	default:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "No more arguments")
	}

	return completionHelp, cobra.ShellCompDirectiveNoFileComp
}

// doDelete deletes a parameter from the SSM parameter store.
// args[0] is the name of the AWS Profile to use when accessing the SSM parameter store.
// args[1] is the path of the SSM parameter to delete.
func doDelete(ctx context.Context, out io.Writer, opts *deleteOptions, args []string) error {
	ssmClient, err := getSSMClient(ctx, opts.root, args[0])
	if err != nil {
		return err
	}

	param := getSSMPath(args[0], args[1])

	if opts.verbose {
		fmt.Fprintf(out, "Deleting parameter: %s\n", param)
	}

	return aws.SSMDelete(ctx, ssmClient, param) //nolint:wrapcheck // Error already names the parameter.
}
