/*
Package cmd implements the commands for the `ssm` tool.
*/
package cmd

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/MakeNowJust/heredoc/v2"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/jim-barber-he/go/aws"
	"github.com/jim-barber-he/go/util"
	"github.com/spf13/cobra"
)

// Commandline options.
type rootOptions struct {
	profile string
	region  string
}

// rootLong is the long description for the root command.
const rootLong = `
	A tool for manipulating parameters in the AWS SSM Parameter Store.

	The tool is somewhat tailored to the environment at my workplace.

	Each of the 'delete', 'get', 'list', and 'put' commands accepts an environment name as the first argument.
	This is one of 'dev', 'test*', or 'prod*'.
	The command maps these to the 'hetest', 'hetest', or 'heaws' AWS profile respectively.

	The environments also influence where the SSM parameters are looked for if not fully qualified by starting with
	a slash (/).
	Non-qualified parameters will be prefixed with '/helm/minikube/', '/helm/test*/', or '/helm/prod*/'.
	The 'minikube' in the path is a legacy path for the development environments at my work place.
	The '/helm/' prefix for all of them is a strange naming convention where the name of the product using these
	parameters was used for the initial path.
`

// newRootCmd returns the base command with all of the child commands added.
func newRootCmd() *cobra.Command {
	opts := &rootOptions{}

	rootCmd := &cobra.Command{
		Use:   "ssm",
		Short: "Manipulate SSM parameter store entries",
		Long:  heredoc.Doc(rootLong),
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			cmd.SilenceUsage = true
		},
	}

	// Get the terminal width for use with my templates below.
	cols := getTerminalWidth()

	// Determine the default region for when one isn't passed in.
	defaultRegion := getDefaultRegion()

	// Add my own template function to Cobra to handle printing the long description in a way that it wraps with
	// the terminal width properly.
	cobra.AddTemplateFunc("wrapTextToWidth", util.WrapTextToWidth)

	// Retrieve the help template and replace trimTrailingWhitespaces with my own wrapTextToWidth template function.
	helpTemplate := strings.ReplaceAll(
		rootCmd.HelpTemplate(), "trimTrailingWhitespaces", fmt.Sprintf("wrapTextToWidth %d", cols),
	)
	rootCmd.SetHelpTemplate(helpTemplate)

	// Change the usage template to use the new wrapFlags template function.
	usageTemplate := strings.ReplaceAll(
		rootCmd.UsageTemplate(), "FlagUsages", fmt.Sprintf("FlagUsagesWrapped %d", cols),
	)
	rootCmd.SetUsageTemplate(usageTemplate)

	rootCmd.PersistentFlags().StringVar(&opts.profile, "profile", "", "AWS profile to use")
	rootCmd.PersistentFlags().StringVar(&opts.region, "region", defaultRegion, "AWS region to use")

	// Disable the default completion that expands filenames.
	rootCmd.CompletionOptions.SetDefaultShellCompDirective(cobra.ShellCompDirectiveNoFileComp)

	rootCmd.AddCommand(newDeleteCmd(opts), newGetCmd(opts), newListCmd(opts), newPutCmd(opts), newVersionCmd())

	return rootCmd
}

// Execute builds the commands and runs the one selected by the command line arguments.
// This is called by main.main().
func Execute(ctx context.Context) error {
	rootCmd := newRootCmd() //nolint:contextcheck // The commands get ctx from cmd.Context() when executed.

	return rootCmd.ExecuteContext(ctx) //nolint:wrapcheck // main adds the context.
}

// getAWSProfile takes an environment name and returns an AWS Profile based on what is used at my workplace.
// Note that if --profile was passed, then that will take precedence.
func getAWSProfile(opts *rootOptions, environment string) string {
	// The --profile command line option takes precedence.
	if opts.profile != "" {
		return opts.profile
	}

	// Determine the AWS profile based on the environment.
	switch {
	case environment == "dev":
		return "hetest"
	case strings.HasPrefix(environment, "prod"):
		return "heaws"
	case strings.HasPrefix(environment, "test"):
		return "hetest"
	default:
		// For anything else set the AWS profile to the name of the environment.
		return environment
	}
}

// getDefaultRegion determines the default AWS region based on environment variables.
func getDefaultRegion() string {
	switch {
	case os.Getenv("AWS_REGION") != "":
		return os.Getenv("AWS_REGION")
	case os.Getenv("AWS_DEFAULT_REGION") != "":
		return os.Getenv("AWS_DEFAULT_REGION")
	default:
		return "ap-southeast-2"
	}
}

// getSSMClient returns an SSM client based on the provided environment name and the --profile and --region flags.
func getSSMClient(ctx context.Context, opts *rootOptions, environment string) (*ssm.Client, error) {
	profile := getAWSProfile(opts, environment)

	cfg, err := aws.Login(ctx, &aws.LoginSessionDetails{Profile: profile, Region: opts.region}, "ssm")
	if err != nil {
		return nil, err //nolint:wrapcheck // Login errors already have context.
	}

	return aws.SSMClient(cfg), nil
}

// getSSMPath takes an environment name and a path to a location in the SSM parameter store
// and then returns a potentially modified SSM parameter store path.
// The results of these are based on rules used at my workplace.
func getSSMPath(environment, path string) string {
	// Return fully qualified paths unmodified.
	if strings.HasPrefix(path, "/") {
		return path
	}

	// dev parameters at my workplace are under the /helm/minikube/ SSM parameter store path.
	if environment == "dev" {
		environment = "minikube"
	}
	// Absolute SSM paths are returned exactly as passed in.
	// Otherwise SSM paths are formatted to suit my workplace,
	// where they are converted to be lowercase, and have a path prefix added based on the environment.
	if path == "" {
		path = "/helm/" + environment
	} else {
		path = fmt.Sprintf("/helm/%s/%s", environment, strings.ToLower(path))
	}

	return path
}

// getTerminalWidth retrieves the terminal width, defaulting to 80 if an error occurs.
// The width is reduced by one since words that bump to the hard right of the terminal look uncomfortable.
func getTerminalWidth() int {
	cols, _, err := util.TerminalSize()
	if err != nil {
		cols = 80
	}
	// Reduce it by one since words that bump to the hard right of the terminal look uncomfortable.
	return cols - 1
}

// validateEnvironment checks that the environment name has valid syntax.
// It uses the same rules as an AWS profile name.
func validateEnvironment(environment string) error {
	// Check that the environment name contains only lowercase letters, numbers, and hyphens.
	if !regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(environment) {
		return newInvalidEnvError(environment)
	}

	// Check that the environment name doesn't contain more than one consecutive hyphen.
	if strings.Contains(environment, "--") {
		return newInvalidEnvError(environment)
	}

	// Check that the environment name doesn't start or end with a hyphen.
	if strings.HasPrefix(environment, "-") || strings.HasSuffix(environment, "-") {
		return newInvalidEnvError(environment)
	}

	// Check that the environment name isn't a 12 digit number.
	if regexp.MustCompile(`^\d{12}$`).MatchString(environment) {
		return newInvalidEnvError(environment)
	}

	return nil
}
