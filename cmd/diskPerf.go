// Copyright 2019 - 2026 The Samply Community
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/samply/blazectl/fhir"
	"github.com/samply/blazectl/util"
	fm "github.com/samply/golang-fhir-models/fhir-models/fhir"
	"github.com/spf13/cobra"
	"golang.org/x/mod/semver"
)

// diskPerfMinBlazeVersion is the first Blaze version supporting the $disk-perf
// operation.
const diskPerfMinBlazeVersion = "1.11.0"

// The bounds of the max-concurrency input parameter of the $disk-perf
// operation.
const diskPerfMinMaxConcurrency = 1
const diskPerfMaxMaxConcurrency = 1024

var diskPerfFileSize float64
var diskPerfPhaseDuration float64
var diskPerfMaxConcurrency int
var diskPerfOutputFormat string

// diskPerfOutputLabels maps the output parameter names of the $disk-perf
// operation to human-readable labels in rendering order.
var diskPerfOutputLabels = []struct{ name, label string }{
	{"seq-write-throughput", "Seq. Write Throughput"},
	{"fsync-rate", "Fsync Rate"},
	{"fsync-latency-p50", "Fsync Latency (p50)"},
	{"fsync-latency-p95", "Fsync Latency (p95)"},
	{"fsync-latency-p99", "Fsync Latency (p99)"},
	{"direct-io", "Direct I/O"},
	{"score", "Score"},
	{"rating", "Rating"},
	{"processing-duration", "Processing Duration"},
}

// diskPerfRandReadColumns maps the part names of the rand-read output
// parameter of the $disk-perf operation to column headers in rendering order.
var diskPerfRandReadColumns = []struct{ name, label string }{
	{"concurrency", "Concurrency"},
	{"iops", "IOPS"},
	{"throughput", "Throughput"},
	{"latency-p50", "Latency (p50)"},
	{"latency-p95", "Latency (p95)"},
	{"latency-p99", "Latency (p99)"},
	{"latency-max", "Latency (max)"},
}

var diskPerfCmd = &cobra.Command{
	Use:   "disk-perf [database]",
	Short: "Measure Disk Performance",
	Long: `Runs the $disk-perf operation that measures the performance of the disk
underlying a database directory volume.

The database can be one of index (default), transaction or resource. The
benchmark parameters can be tuned with the --file-size, --phase-duration and
--max-concurrency flags. Parameters not given on the command line are left to
their server-side defaults.

The results are printed in human-readable form by default or as the FHIR
Parameters resource returned by the server if -o json is given. Use -o json to
see all outputs returned by the server, including ones not known to this
version of blazectl.`,
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return databases, cobra.ShellCompDirectiveNoFileComp
		}
		return []string{}, cobra.ShellCompDirectiveNoFileComp
	},
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) > 1 {
			return fmt.Errorf("accepts at most 1 argument: database")
		}
		if len(args) == 1 && !slices.Contains(databases, args[0]) {
			return fmt.Errorf("invalid database. Must be one of: %s", strings.Join(databases, ", "))
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		if diskPerfOutputFormat != "" && diskPerfOutputFormat != "json" {
			return fmt.Errorf("invalid output format `%s`. Must be: json", diskPerfOutputFormat)
		}
		if diskPerfMaxConcurrency < diskPerfMinMaxConcurrency || diskPerfMaxConcurrency > diskPerfMaxMaxConcurrency {
			return fmt.Errorf("invalid max-concurrency `%d`. Must be between %d and %d",
				diskPerfMaxConcurrency, diskPerfMinMaxConcurrency, diskPerfMaxMaxConcurrency)
		}

		err := createClient()
		if err != nil {
			return err
		}

		// All inputs are validated here, so errors from now on are server
		// related and printing the usage would only distract from them.
		cmd.SilenceUsage = true

		capabilityStatement, err := fetchCapabilityStatement(client)
		if err != nil {
			return err
		}
		if !isBlazeServer(capabilityStatement) {
			return fmt.Errorf("the server at %s isn't a Blaze server. The $disk-perf operation is only supported by Blaze", server)
		}
		if !fhir.DoesSupportSystemOperation(capabilityStatement, "disk-perf") {
			if isBlazeVersionOlderThan(capabilityStatement, diskPerfMinBlazeVersion) {
				return fmt.Errorf("the Blaze server at %s doesn't support the $disk-perf operation because its version %s is too old. Please update to Blaze version %s or later",
					server, *capabilityStatement.Software.Version, diskPerfMinBlazeVersion)
			}
			return fmt.Errorf("the Blaze server at %s doesn't support the $disk-perf operation. Please ensure that it is started with the environment variable ENABLE_ADMIN_API set to true", server)
		}

		var database *string
		if len(args) == 1 {
			database = &args[0]
		}
		var fileSize, phaseDuration *float64
		if cmd.Flags().Changed("file-size") {
			fileSize = &diskPerfFileSize
		}
		if cmd.Flags().Changed("phase-duration") {
			phaseDuration = &diskPerfPhaseDuration
		}
		var maxConcurrency *int
		if cmd.Flags().Changed("max-concurrency") {
			maxConcurrency = &diskPerfMaxConcurrency
		}

		fmt.Fprintln(metaOut(cmd), "Start disk performance measurement...")
		req, err := client.NewPostSystemOperationRequest("disk-perf", true,
			createDiskPerfParameters(database, fileSize, phaseDuration, maxConcurrency))
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		if resp.StatusCode != 202 {
			return fmt.Errorf("expected status 202 (Accepted) while starting the disk performance measurement but was: %d", resp.StatusCode)
		}

		contentLocation := resp.Header.Get("Content-Location")
		if err := fhir.DiscardAndClose(resp.Body); err != nil {
			return err
		}
		interruptChan := make(chan os.Signal, 1)
		signal.Notify(interruptChan, os.Interrupt)
		resource, err := client.PollAsyncStatus(contentLocation, interruptChan, metaOut(cmd))
		if err != nil {
			return err
		}

		if diskPerfOutputFormat == "json" {
			var buf bytes.Buffer
			if err := json.Indent(&buf, resource, "", "  "); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), buf.String())
			return nil
		}

		parameters, err := fm.UnmarshalParameters(resource)
		if err != nil {
			return fmt.Errorf("error while reading the disk performance measurement result: %w", err)
		}
		fmt.Fprint(cmd.OutOrStdout(), renderDiskPerfReport(parameters))
		return nil
	},
}

// isBlazeServer returns true if the capability statement identifies the server
// software as Blaze.
func isBlazeServer(capabilityStatement fm.CapabilityStatement) bool {
	return capabilityStatement.Software != nil && capabilityStatement.Software.Name == "Blaze"
}

// isBlazeVersionOlderThan returns true if the capability statement contains a
// valid software version that is older than the given version. Missing or
// invalid versions return false because they allow no conclusion.
func isBlazeVersionOlderThan(capabilityStatement fm.CapabilityStatement, version string) bool {
	serverVersion, ok := softwareSemver(capabilityStatement)
	return ok && semver.Compare(serverVersion, "v"+version) < 0
}

// isBlazeVersionAtLeast returns true if the capability statement contains a
// valid software version that is the given version or newer. Missing or
// invalid versions return false because they allow no conclusion.
func isBlazeVersionAtLeast(capabilityStatement fm.CapabilityStatement, version string) bool {
	serverVersion, ok := softwareSemver(capabilityStatement)
	return ok && semver.Compare(serverVersion, "v"+version) >= 0
}

// softwareSemver returns the software version of the capability statement in
// the "v"-prefixed form of the semver package and whether it is present and
// valid.
func softwareSemver(capabilityStatement fm.CapabilityStatement) (string, bool) {
	if capabilityStatement.Software == nil || capabilityStatement.Software.Version == nil {
		return "", false
	}
	serverVersion := "v" + *capabilityStatement.Software.Version
	return serverVersion, semver.IsValid(serverVersion)
}

// createDiskPerfParameters creates the input Parameters resource of the
// $disk-perf operation. Nil inputs are omitted so that the server-side
// defaults apply.
func createDiskPerfParameters(database *string, fileSize *float64, phaseDuration *float64,
	maxConcurrency *int) fm.Parameters {
	var parameters []fm.ParametersParameter
	if database != nil {
		parameters = append(parameters, fm.ParametersParameter{Name: "database", ValueCode: database})
	}
	if fileSize != nil {
		parameters = append(parameters, fm.ParametersParameter{Name: "file-size", ValueDecimal: decimal(*fileSize)})
	}
	if phaseDuration != nil {
		parameters = append(parameters, fm.ParametersParameter{Name: "phase-duration", ValueDecimal: decimal(*phaseDuration)})
	}
	if maxConcurrency != nil {
		parameters = append(parameters, fm.ParametersParameter{Name: "max-concurrency", ValuePositiveInt: maxConcurrency})
	}
	return fm.Parameters{Parameter: parameters}
}

func decimal(value float64) *json.Number {
	number := json.Number(strconv.FormatFloat(value, 'f', -1, 64))
	return &number
}

// renderDiskPerfReport renders the output Parameters resource of the
// $disk-perf operation in human-readable form. Known output parameters are
// rendered in a fixed order with human-readable labels. The runs of the
// rand-read sweep are rendered as table at the end. Unknown output parameters
// are ignored.
func renderDiskPerfReport(parameters fm.Parameters) string {
	type line struct{ label, value string }
	var lines []line

	for _, output := range diskPerfOutputLabels {
		if i := slices.IndexFunc(parameters.Parameter, func(parameter fm.ParametersParameter) bool {
			return parameter.Name == output.name
		}); i >= 0 {
			lines = append(lines, line{output.label, fmtParameterValue(parameters.Parameter[i])})
		}
	}
	randReads := slices.DeleteFunc(slices.Clone(parameters.Parameter), func(parameter fm.ParametersParameter) bool {
		return parameter.Name != "rand-read"
	})

	var labelWidth int
	for _, l := range lines {
		if len(l.label) > labelWidth {
			labelWidth = len(l.label)
		}
	}

	builder := strings.Builder{}
	for _, l := range lines {
		fmt.Fprintf(&builder, "%-*s  %s\n", labelWidth, l.label, l.value)
	}
	if len(randReads) > 0 {
		builder.WriteString("\nRandom Reads\n")
		builder.WriteString(renderDiskPerfRandReadTable(randReads))
	}
	return builder.String()
}

// renderDiskPerfRandReadTable renders the runs of the rand-read sweep as table
// with one right-aligned row per run. Unknown output parameters are ignored.
func renderDiskPerfRandReadTable(randReads []fm.ParametersParameter) string {
	header := make([]string, len(diskPerfRandReadColumns))
	for i, column := range diskPerfRandReadColumns {
		header[i] = column.label
	}
	rows := [][]string{header}
	for _, randRead := range randReads {
		row := make([]string, len(diskPerfRandReadColumns))
		for i, column := range diskPerfRandReadColumns {
			if j := slices.IndexFunc(randRead.Part, func(part fm.ParametersParameter) bool {
				return part.Name == column.name
			}); j >= 0 {
				row[i] = fmtParameterValue(randRead.Part[j])
			}
		}
		rows = append(rows, row)
	}

	widths := make([]int, len(diskPerfRandReadColumns))
	for _, row := range rows {
		for i, cell := range row {
			if width := utf8.RuneCountInString(cell); width > widths[i] {
				widths[i] = width
			}
		}
	}

	builder := strings.Builder{}
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = fmt.Sprintf("%*s", widths[i], cell)
		}
		builder.WriteString(strings.Join(cells, "  ") + "\n")
	}
	return builder.String()
}

func fmtParameterValue(parameter fm.ParametersParameter) string {
	switch {
	case parameter.ValueQuantity != nil:
		return fmtQuantity(*parameter.ValueQuantity)
	case parameter.ValueBoolean != nil:
		if *parameter.ValueBoolean {
			return "yes"
		}
		return "no"
	case parameter.ValueDecimal != nil:
		return parameter.ValueDecimal.String()
	case parameter.ValuePositiveInt != nil:
		return strconv.Itoa(*parameter.ValuePositiveInt)
	case parameter.ValueCode != nil:
		return *parameter.ValueCode
	case parameter.ValueString != nil:
		return *parameter.ValueString
	default:
		return "<unknown>"
	}
}

func fmtQuantity(quantity fm.Quantity) string {
	var value string
	if quantity.Value != nil {
		value = quantity.Value.String()
	}
	var unit string
	if quantity.Code != nil {
		unit = *quantity.Code
	} else if quantity.Unit != nil {
		unit = *quantity.Unit
	}
	switch unit {
	case "By/s":
		if quantity.Value != nil {
			if bytesPerSecond, err := quantity.Value.Float64(); err == nil {
				return util.FmtBytesHumanReadable(float32(bytesPerSecond)) + "/s"
			}
		}
		return value + " B/s"
	case "us":
		return value + " µs"
	case "":
		return value
	default:
		if strings.HasPrefix(unit, "/") {
			return value + unit
		}
		return value + " " + unit
	}
}

func init() {
	rootCmd.AddCommand(diskPerfCmd)

	diskPerfCmd.Flags().StringVar(&server, "server", "", "the base URL of the server to use")
	diskPerfCmd.Flags().Float64Var(&diskPerfFileSize, "file-size", 4, "the size of the test file in GiB")
	diskPerfCmd.Flags().Float64Var(&diskPerfPhaseDuration, "phase-duration", 30, "the duration of each run of the rand-read sweep and the fsync phase in seconds")
	diskPerfCmd.Flags().IntVar(&diskPerfMaxConcurrency, "max-concurrency", 32, "the maximum number of concurrent reader threads of the rand-read sweep, between 1 and 1024")
	diskPerfCmd.Flags().StringVarP(&diskPerfOutputFormat, "output", "o", "", "output format. One of: json")

	_ = diskPerfCmd.RegisterFlagCompletionFunc("output",
		func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return []string{"json"}, cobra.ShellCompDirectiveNoFileComp
		})

	_ = diskPerfCmd.MarkFlagRequired("server")
}
