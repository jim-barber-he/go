package cmd

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/MakeNowJust/heredoc/v2"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/jim-barber-he/go/aws"
	"github.com/spf13/cobra"
)

// Commandline options.
type putOptions struct {
	allowedPattern string
	dataType       string
	description    string
	file           string
	keyID          string
	policies       string
	root           *rootOptions
	secure         bool
	tier           string
	verbose        bool
}

// putLong is the long description for the put command.
const putLong = `
	Store a parameter and its value in the AWS SSM parameter store.

	The value to be stored can be passed directly on the command line or read from a file via the --file flag.

	The value will be encrypted if --secure is passed.
	By default it will use the alias/parameter_store_key KMS key to encrypt the value, but you can supply a key via
	--key-id.

	If the --verbose flag is used, the value stored will be shown.
`

// newPutCmd returns the put command.
func newPutCmd(root *rootOptions) *cobra.Command {
	opts := &putOptions{root: root}

	putCmd := &cobra.Command{
		Use:   "put [flags] ENVIRONMENT PARAMETER VALUE\n  ssm put [flags] ENVIRONMENT PARAMETER --file FILE",
		Short: "Store a parameter and its value in the AWS SSM parameter store",
		Long:  heredoc.Doc(putLong),
		Args:  cobra.RangeArgs(2, 3),
		PreRunE: func(_ *cobra.Command, args []string) error {
			err := validatePutOptions(opts)
			if err != nil {
				return err
			}

			return validateEnvironment(args[0])
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return doPut(cmd.Context(), cmd.OutOrStdout(), opts, args)
		},
		SilenceErrors: true,
		ValidArgsFunction: func(
			_ *cobra.Command, args []string, _ string,
		) ([]string, cobra.ShellCompDirective) {
			return putCompletionHelp(opts, args)
		},
	}

	putCmd.Flags().StringVar(
		&opts.allowedPattern, "allowed-pattern", "",
		"A regular expression used to validate the parameter value",
	)
	putCmd.Flags().StringVar(&opts.dataType, "data-type", "", "The data type for a String parameter")
	putCmd.Flags().StringVar(
		&opts.description, "description", "", "Information about the parameter that you want to add",
	)
	putCmd.Flags().StringVarP(&opts.file, "file", "f", "", "Get the value from the file contents")
	putCmd.Flags().StringVar(
		&opts.keyID, "key-id", "alias/parameter_store_key", "The ID of the KMS key to encrypt SecureStrings",
	)
	putCmd.Flags().StringVar(
		&opts.policies, "policies", "", "One or more policies to apply to a parameter in JSON array format",
	)
	putCmd.Flags().BoolVar(&opts.secure, "secure", false, "Store the value as a SecureString")
	putCmd.Flags().StringVar(
		&opts.tier, "tier", "", "The parameter tier to use: Standard, Advanced, or Intelligent-Tiering",
	)
	putCmd.Flags().BoolVarP(&opts.verbose, "verbose", "v", false, "Show the value set for the parameter")

	// Enable file completion for the file flag.
	err := putCmd.RegisterFlagCompletionFunc("file", cobra.FixedCompletions(nil, cobra.ShellCompDirectiveDefault))
	if err != nil {
		panic(err)
	}

	return putCmd
}

// putCompletionHelp provides shell completion help for the put command.
func putCompletionHelp(opts *putOptions, args []string) ([]string, cobra.ShellCompDirective) {
	var completionHelp []cobra.Completion

	switch {
	case len(args) == 0:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "dev, test*, or prod*")
	case len(args) == 1:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "The path of the SSM parameter")
	case len(args) == 2:
		if opts.file != "" {
			completionHelp = cobra.AppendActiveHelp(completionHelp, "No more arguments")
		} else {
			completionHelp = cobra.AppendActiveHelp(completionHelp, "The parameter value")
		}
	default:
		completionHelp = cobra.AppendActiveHelp(completionHelp, "No more arguments")
	}

	return completionHelp, cobra.ShellCompDirectiveNoFileComp
}

// validatePutOptions validates the command line options for the put command.
func validatePutOptions(opts *putOptions) error {
	switch opts.dataType {
	case "", "text", "aws:ec2:image", "aws:ssm:integration":
		// Valid data types, continue validation.
	default:
		return errInvalidDataType
	}

	// TODO: Validate --keyID here by checking if it exists?

	if opts.tier != "" && !slices.Contains(types.ParameterTier("").Values(), types.ParameterTier(opts.tier)) {
		return newInvalidTierError()
	}

	return nil
}

// doPut stores a parameter and its value into the SSM parameter store.
// args[0] is the name of the AWS Profile to use when accessing the SSM parameter store.
// args[1] is the path of the SSM parameter to put.
// args[2] is the value to put, but is only valid to use if --file is not used.
func doPut(ctx context.Context, out io.Writer, opts *putOptions, args []string) error {
	ssmClient, err := getSSMClient(ctx, opts.root, args[0])
	if err != nil {
		return err
	}

	param := getSSMPath(args[0], args[1])

	value, err := getPutValue(opts, args)
	if err != nil {
		return err
	}

	ssmParam := createPutSSMParameter(opts, param, value)

	// Return if the parameter is already set to the same value and type.
	unchanged, err := isPutValueUnchanged(ctx, ssmClient, param, ssmParam)
	if err == nil && unchanged {
		fmt.Fprintln(out, "Value unchanged.")

		return nil
	}

	version, err := aws.SSMPut(ctx, ssmClient, &ssmParam)
	if err != nil {
		return fmt.Errorf("%w: %w", errPutSSMParameter, err)
	}

	if opts.verbose {
		fmt.Fprintf(out, "Setting %s = %s\n", param, value)
	}

	fmt.Fprintf(out, "Parameter %s updated to version %d\n", param, version)

	return nil
}

// createPutSSMParameter creates an SSMParameter struct based on the provided values.
func createPutSSMParameter(opts *putOptions, name, value string) aws.SSMParameter {
	ssmParam := aws.SSMParameter{
		Name:  name,
		Value: value,
	}

	if opts.allowedPattern != "" {
		ssmParam.AllowedPattern = opts.allowedPattern
	}

	if opts.dataType != "" {
		ssmParam.DataType = opts.dataType
	}

	if opts.description != "" {
		ssmParam.Description = opts.description
	}

	if opts.policies != "" {
		ssmParam.Policies = opts.policies
	}

	if opts.tier != "" {
		ssmParam.Tier = types.ParameterTier(opts.tier)
	}

	if opts.secure {
		ssmParam.KeyID = opts.keyID
		ssmParam.Type = "SecureString"
	} else {
		ssmParam.Type = "String"
	}

	return ssmParam
}

// getPutValue retrieves the value to put into the SSM parameter store.
func getPutValue(opts *putOptions, args []string) (string, error) {
	if opts.file != "" {
		if len(args) > 2 {
			return "", errValueWithFile
		}

		bytes, err := os.ReadFile(opts.file)
		if err != nil {
			return "", fmt.Errorf("%w: %w", errReadFile, err)
		}

		return string(bytes), nil
	}

	if len(args) == 2 {
		return "", errValueRequired
	}

	return args[2], nil
}

// isPutValueUnchanged checks if the parameter has no changes.
func isPutValueUnchanged(
	ctx context.Context, ssmClient *ssm.Client, param string, ssmParam aws.SSMParameter,
) (bool, error) {
	par, err := aws.SSMGet(ctx, ssmClient, param, true)
	if err != nil {
		return false, fmt.Errorf("%w: %w", errGetSSMParameter, err)
	}

	return paramUnchanged(par, ssmParam), nil
}

// paramUnchanged reports whether putting the requested parameter over the current one would change nothing.
// Attributes not supplied in the request are not changed in the SSM parameter store, so they always match.
func paramUnchanged(current, requested aws.SSMParameter) bool {
	return unchangedOrUnset(current.AllowedPattern, requested.AllowedPattern) &&
		current.DataType == cmp.Or(requested.DataType, "text") &&
		unchangedOrUnset(current.Description, requested.Description) &&
		unchangedOrUnset(current.KeyID, requested.KeyID) &&
		unchangedOrUnset(current.Policies, requested.Policies) &&
		unchangedOrUnset(string(current.Tier), string(requested.Tier)) &&
		current.Type == requested.Type &&
		current.Value == requested.Value
}

// unchangedOrUnset reports whether a requested attribute is unset or matches the current value.
func unchangedOrUnset(current, requested string) bool {
	return requested == "" || current == requested
}
