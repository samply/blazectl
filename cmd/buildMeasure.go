package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

var buildMeasureUrl string
var buildLibraryUrl string

var buildMeasureCmd = &cobra.Command{
	Use:   "build-measure measure-file",
	Short: "Builds the FHIR resources of a Measure",
	Long: `Given a measure in YAML form, builds a transaction bundle with the Library
and Measure resources and writes it to stdout. No server is contacted.

The bundle is the same that evaluate-measure creates on servers without inline
Measure support or with --force-create. It can be uploaded to any FHIR server,
after which the Measure can be evaluated by its canonical URL with
evaluate-measure --measure-url.

The canonical URLs of the Measure and Library are random urn:uuid: values,
unless given with --measure-url and --library-url.

Examples:
  blazectl build-measure stratifier-condition-code.yml > bundle.json

  blazectl build-measure --measure-url "https://example.com/Measure/example" \
    stratifier-condition-code.yml > bundle.json`,
	Args: func(cmd *cobra.Command, args []string) error {
		if err := cobra.ExactArgs(1)(cmd, args); err != nil {
			return err
		}
		return validateMeasureFile(args[0])
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		// All inputs are validated here, so printing the usage would only
		// distract from errors.
		cmd.SilenceUsage = true

		bundle, err := buildMeasureBundle(args[0], buildMeasureUrl, buildLibraryUrl)
		if err != nil {
			return err
		}

		bundleBytes, err := json.MarshalIndent(bundle, "", "  ")
		if err != nil {
			return err
		}

		_, err = fmt.Fprintln(cmd.OutOrStdout(), string(bundleBytes))
		return err
	},
}

func init() {
	rootCmd.AddCommand(buildMeasureCmd)

	buildMeasureCmd.Flags().StringVar(&buildMeasureUrl, "measure-url", "",
		"the canonical URL of the Measure (default a random urn:uuid: value)")
	buildMeasureCmd.Flags().StringVar(&buildLibraryUrl, "library-url", "",
		"the canonical URL of the Library (default a random urn:uuid: value)")
}
