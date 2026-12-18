[![Build](https://github.com/samply/blazectl/actions/workflows/build.yml/badge.svg)](https://github.com/samply/blazectl/actions/workflows/build.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/samply/blazectl)](https://goreportcard.com/report/github.com/samply/blazectl)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/samply/blazectl/badge)](https://scorecard.dev/viewer/?uri=github.com/samply/blazectl)
[![SLSA 2](https://slsa.dev/images/gh-badge-level2.svg)](https://slsa.dev)

# blazectl

blazectl is a command line tool to control your FHIR® server. blazectl also works with [Blaze][4].

Currently, you can do the following:

* upload transaction bundles from a directory
* download resources in NDJSON format
* count all resources by type
* evaluate a measure

## Installation

blazectl is available as binary for Linux, macOS and Windows.

For Linux and macOS an `install.sh` script is provided. It will download a tar file, extract it, and verify GitHub attestations using the [GitHub CLI][10] tool.  

```sh
curl -sSfL https://raw.githubusercontent.com/samply/blazectl/main/install.sh | sh
```

If you prefer a manual installation or need the Windows variant, please download the latest release [here][3]. The attestation verification is described below.

## Usage

```
blazectl is a command line tool to control your FHIR® server.

All commands print their results to STDOUT and meta output, like progress,
stats and error messages, to STDERR. Like in curl, the --silent flag
suppresses the meta output, while the exit code still signals failures. Use
--show-error together with --silent to still show error messages.

Usage:
  blazectl [command]

Available Commands:
  build-measure    Builds the FHIR resources of a Measure
  compact          Compact a Database Column Family
  completion       Generate the autocompletion script for the specified shell
  count-resources  Counts all resources by type
  disk-perf        Measure Disk Performance
  download         Download resources in NDJSON format
  download-history Download history in NDJSON format
  evaluate-measure Evaluates a Measure
  help             Help about any command
  render-report    Renders a MeasureReport
  upload           Upload transaction bundles

Flags:
      --certificate-authority string   path to a cert file for the certificate authority
  -h, --help                           help for blazectl
  -k, --insecure                       allow insecure server connections when using SSL
      --no-progress                    don't show progress (same as --progress=none)
      --password string                password information for basic authentication (env: BLAZECTL_PASSWORD)
      --progress mode                  progress output: auto, bar, log or none (auto shows a bar on a terminal, else log lines) (default auto)
      --progress-interval duration     interval of the progress log lines (only if the progress output is log) (default 15s)
  -S, --show-error                     show error messages even with --silent
  -s, --silent                         don't show meta output like progress, stats and error messages
      --token string                   bearer token for authentication (env: BLAZECTL_TOKEN)
      --user string                    user information for basic authentication (env: BLAZECTL_USER)
  -v, --version                        version for blazectl

Use "blazectl [command] --help" for more information about a command.
```

### Environment Variables

Other users on the same host can see command line arguments, for example with `ps`. Thus you can give the credentials in environment variables instead of flags:

* `BLAZECTL_USER` for `--user`
* `BLAZECTL_PASSWORD` for `--password`
* `BLAZECTL_TOKEN` for `--token`

If a flag is set, it has priority over its environment variable.

```sh
export BLAZECTL_USER="myuser"
export BLAZECTL_PASSWORD="myS3cr3T"
blazectl upload --server http://localhost:8080/fhir my/bundles
```

### Output and Silent Mode

All commands print their results, like downloaded resources, measure reports or resource counts, to STDOUT. Meta output, like progress bars, statistics and error messages, goes to STDERR. So you can always redirect the results of a command without mixing them with meta output.

Like in curl, the -s/--silent flag suppresses all meta output, while the exit code still signals failures. Use -S/--show-error together with --silent to still show error messages:

```sh
blazectl download --server http://localhost:8080/fhir Patient -sS > Patients.ndjson
```

### Upload

You can use the upload command to upload transaction bundles to your server. Currently, JSON (*.json), [gzip compressed][7] JSON (*.json.gz), [bzip2 compressed][8] JSON (*.json.bz2), NDJSON (*.ndjson), [gzip compressed][7] NDJSON (*.ndjson.gz) and [bzip2 compressed][8] NDJSON (*.ndjson.bz2) files are supported. If you don't have any transaction bundles, you can generate some with [SyntheaTM][5].

Assuming the URL of your FHIR server is `http://localhost:8080/fhir`, in order to upload run:

```sh
blazectl upload --server http://localhost:8080/fhir my/bundles
```

During the upload, you will see the progress with an estimated ETA. In a terminal, blazectl shows a progress bar, else log lines (see [Progress Output](#progress-output)). After the upload, a statistic inspired by [vegeta][6] will be printed to STDERR:

```
Starting Upload to http://localhost:8080/fhir ...
Uploads          [total, concurrency]     362, 4
Success          [ratio]                  100 %
Duration         [total]                  1m42s
Requ. Latencies  [mean, 50, 95, 99, max]  826ms, 534ms, 2.71s, 3.85s 6.467s
Proc. Latencies  [mean, 50, 95, 99, max]  710ms, 526ms, 2.041s, 2.739s 4.133s
Bytes In         [total, mean]            5.10 MiB, 14.59 KiB
Bytes Out        [total, mean]            61.74 MiB, 176.59 KiB
Status Codes     [code:count]             200:362
```

The statistics have the following meaning:

* Uploads — the total number of files uploaded with the given concurrency
* Success — the success rate (possible errors will be printed under the statistics)
* Duration – the total duration of the upload
* Requ. Latencies – mean, max and percentiles of the duration of whole requests including network transfers 
* Proc. Latencies – mean, max and percentiles of the duration of the server processing time excluding networks transfers 
* Bytes In – total and mean number of bytes returned by the server
* Bytes Out – total and mean number of bytes send by blazectl
* Status Codes – a list of status code frequencies. Will show non-200 status codes if they happen.

#### Progress Output

The `--progress` flag selects the progress output:

* `auto` (default): a progress bar if STDERR is a terminal, else log lines.
* `bar`: always a progress bar.
* `log`: always log lines.
* `none`: no progress output. `--no-progress` has the same effect.

Log lines are made for non-interactive shells, like Kubernetes jobs, CI pipelines or redirected output. They contain no terminal control characters. blazectl writes one log line each 15 seconds and one log line at the end. The `--progress-interval` flag sets a different interval:

```
upload: 120/875 files (13.7 %), elapsed 12m3s, ETA 1h15m49s
upload: 875/875 files (100.0 %), elapsed 1h12m3s
```

The ETA uses the mean time per uploaded file. If the files have very different sizes, the ETA is not accurate.

### Download

You can use the download command to download bundles from the server. Downloaded bundles are stored within an NDJSON file. This operation is non-destructive on your site, i.e., if the specified NDJSON file already exists, then it won't be overwritten.

Use the download command as follows:

```sh
blazectl download --server http://localhost:8080/fhir Patient \
         --query "gender=female" \
         --output-file ~/Downloads/Patients.ndjson
```

If the optional resource-type is given, the corresponding type-level search will be used. Otherwise, the system-level search will be used and all resources of the whole system will be downloaded.

The --query flag will take an optional FHIR search query that will be used to constrain the resources to download. If the query starts with an `@`, the rest is interpreted as filename to read the query from. Using this filename syntax, it's possible to supply very large query strings.

With the flag --use-post, you can ensure that the FHIR search query specified with --query is send as POST request in the body.

Using POST can have two benefits, first if the query string is too large for URL's, it will still fine in the body. Second if the query string contains sensitive information like IDAT's it will be less likely end up in log files, because URL's are often logged but bodies not.

The next links are still traversed with GET. The FHIR server is supposed to not expose any sensitive query params in the URL and also keep the URL short enough.

The --count flag sets the number of resources per page using the FHIR search parameter `_count`. It can't be used if the query specified with --query already contains `_count`.

Resources will be either streamed to STDOUT, delimited by newline, or stored in a file if the --output-file flag is given.

As soon as the download has finished, you will be shown a download statistics overview on STDERR that looks something like this:

```
Pages           [total]                 184
Resources       [total]                 1835
Resources/Page  [min, mean, max]        5, 9, 10
Duration        [total]                 371ms
Requ. Latencies	[mean, 50, 95, 99, max]	1ms, 1ms, 2ms, 2ms, 3ms
Proc. Latencies	[mean, 50, 95, 99, max]	1ms, 1ms, 1ms, 2ms, 3ms
Bytes In        [total, mean]           1.22 MiB, 6.82 KiB
```

The statistics have the following meaning:

* Pages - total number of pages requested from the server to retrieve resources
* Resources - total number of downloaded resources
* Resources/Page - minimum, mean and maximum number of resources over all pages 
* Duration - total duration of the download
* Requ. Latencies - mean, max and percentiles of the duration of whole requests including networks transfers
* Proc. Latencies - mean, max and percentiles of the duration of the server processing time excluding network transfers
* Bytes In - total and mean number of bytes returned by the server

The statistics can be suppressed with the --silent flag described in [Output and Silent Mode](#output-and-silent-mode).

### Count Resources

The count-resources command is useful to see how many resources a FHIR server stores by resource type. The resource counting is done by first fetching the capability statement of the server. After that blazectl will perform a search-type interaction with query parameter `_summary` set to `count` on every resource type which supports that interaction using one batch request. Bundle.total will be used as resource count.

You can run:
 
```sh
blazectl count-resources --server http://localhost:8080/fhir
```

It will return:

```
Count all resources on http://localhost:8080/fhir ...

AllergyIntolerance       :    7297
CarePlan                 :   49818
Claim                    :  689111
Condition                :  116688
DiagnosticReport         :  193141
Encounter                :  540542
ExplanationOfBenefit     :  540542
Goal                     :   39857
ImagingStudy             :   11212
Immunization             :  187987
MedicationAdministration :    6400
MedicationRequest        :  148569
Observation              : 2689215
Organization             :   52645
Patient                  :   16875
Practitioner             :   52647
Procedure                :  418310
```

### Evaluate Measure

Given a measure in YAML form, evaluates that measure and returns the measure report.

You can run:

```sh
blazectl evaluate-measure --server "http://localhost:8080/fhir" query.yml
```

On Blaze v1.15.0-alpha.2 or later, the Measure is sent inline in the `measure` input parameter, with its Library as a contained resource, so that no resources are created on the server. On other servers and older Blaze versions, the Library and Measure resources are created first and the Measure is evaluated by its canonical URL. The `--force-create` flag creates the resources on Blaze as well:

```sh
blazectl evaluate-measure --server "http://localhost:8080/fhir" --force-create query.yml
```

If the CQL library declares parameters, you can pass values for them with the repeatable `--parameter` (`-p`) flag in the form `name=value`:

```sh
blazectl evaluate-measure --server "http://localhost:8080/fhir" --parameter MinAge=21 query.yml
```

The type is taken from the command line when given in the form `name:type=value`, otherwise it defaults to `string`:

```sh
blazectl evaluate-measure --server "http://localhost:8080/fhir" \
  --parameter Gender=male --parameter MinAge:integer=18 query.yml
```

The supported types are `string`, `code`, `date`, `dateTime`, `boolean`, `integer` and `decimal`. Repeating the same name supplies a list, which is mapped to a CQL list:

```sh
blazectl evaluate-measure --server "http://localhost:8080/fhir" \
  --parameter Codes:code=38341003 --parameter Codes:code=73211009 query.yml
```

When at least one parameter is given or the Measure is sent inline, the operation is invoked via `POST` with a FHIR `Parameters` body, because neither the `parameters` input nor an inline `measure` of `$evaluate-measure` can be transmitted as a GET query parameter.

Instead of a measure file, an existing Measure on the server can be evaluated. In that case no resources are created. The Measure is referenced either by its canonical URL with the `--measure-url` flag:

```sh
blazectl evaluate-measure --server "http://localhost:8080/fhir" \
  --measure-url "https://example.com/fhir/Measure/example"
```

or by its resource ID with the `--measure-id` flag:

```sh
blazectl evaluate-measure --server "http://localhost:8080/fhir" \
  --measure-id DACG22F3LKPU7ZZ5
```

The measure file argument and the `--measure-url` and `--measure-id` flags are mutually exclusive. The `--parameter` flag works the same for existing measures.

More comprehensive documentation can be found in the [Blaze CQL Queries Documentation][9].

### Build Measure

Given a measure in YAML form, builds a transaction bundle with the Library and Measure resources and writes it to STDOUT, without contacting a server. The bundle is the same one `evaluate-measure` creates on servers without inline Measure support or with `--force-create`, so it can be used to inspect the generated resources or to upload them to any FHIR server.

```sh
blazectl build-measure query.yml > bundle.json
```

The canonical URLs of the Measure and Library are random `urn:uuid:` values by default. Use the `--measure-url` and `--library-url` flags to set fixed ones, so that the Measure can be evaluated by its canonical URL after the bundle was uploaded:

```sh
blazectl build-measure --measure-url "https://example.com/fhir/Measure/example" query.yml > bundle.json
blazectl evaluate-measure --server "http://localhost:8080/fhir" \
  --measure-url "https://example.com/fhir/Measure/example"
```

### Render Report

Renders a FHIR MeasureReport resource as simple, standalone HTML file. The idea is to combine two `blazectl` calls, first the `evaluate-measure` call and second the `render-report` call. 

```sh
blazectl evaluate-measure --server "http://localhost:8080/fhir" query.yml | blazectl render-report > query.html
```

### Disk Performance

The `disk-perf` command runs the [$disk-perf][13] operation that measures the performance of the disk underlying one of Blaze's database directory volumes: `index` (default), `transaction` or `resource`. The benchmark parameters can be tuned with the `--file-size`, `--phase-duration` and `--max-concurrency` flags. The random read phase is a sweep that doubles the number of concurrent reader threads from 1 up to `--max-concurrency` (default 32), with each run taking `--phase-duration` seconds (default 30). Parameters not given on the command line are left to their server-side defaults.

The command first checks the CapabilityStatement of the server to verify that the server software is Blaze and that the `$disk-perf` operation is available, so it fails with a helpful error message instead of an obscure HTTP error otherwise. The operation is available from Blaze version 1.11.0 on and only if the admin API is enabled by setting the environment variable `ENABLE_ADMIN_API` to `true`.

```sh
blazectl disk-perf index --server "http://localhost:8080/fhir"
```

```text
Seq. Write Throughput  828.00 MiB/s
Fsync Rate             520/s
Fsync Latency (p50)    1100 µs
Fsync Latency (p95)    1500 µs
Fsync Latency (p99)    1900 µs
Direct I/O             yes
Score                  87.5
Rating                 good
Processing Duration    195.2 s

Random Reads
Concurrency     IOPS    Throughput  Latency (p50)  Latency (p95)  Latency (p99)  Latency (max)
          1   5000/s   78.12 MiB/s         190 µs         250 µs         300 µs         900 µs
          2   9800/s  153.12 MiB/s         195 µs         260 µs         320 µs         950 µs
          4  19000/s  296.88 MiB/s         200 µs         280 µs         350 µs        1000 µs
          8  36000/s  562.50 MiB/s         210 µs         300 µs         400 µs        1100 µs
         16  62000/s  968.75 MiB/s         250 µs         380 µs         480 µs        1150 µs
         32  85000/s    1.30 GiB/s         370 µs         550 µs         700 µs        1200 µs
```

With `-o json` the raw FHIR Parameters resource returned by the server is printed instead. It contains all outputs returned by the server, including ones not known to this version of blazectl:

```sh
blazectl disk-perf index --server "http://localhost:8080/fhir" -o json
```

## GitHub Attestations

To ensure trust and security in the software supply chain, GitHub [attestations][11] are available for all `blazectl` binaries. To verify the attestations, please install the [GitHub CLI][10] tool and run:

```sh
gh attestation verify --repo samply/blazectl blazectl
```

The `install.sh` script already verifies the attestations.

### SBOM Viewer

The SBOM can be generated by the GitHub CLI:

```sh
gh attestation verify --repo samply/blazectl blazectl --predicate-type "https://spdx.dev/Document/v2.3" --format json  --jq '.[].verificationResult.statement.predicate' > blazectl-sbom.json
```

The resulting SBOM can be viewed at a [Web Viewer provided by SUSE][12].

## Similar Software

* [VonkLoader][1] - can also upload transaction bundles but needs .NET SDK
* [Synthea Uploader][2] - no parallel uploads

## License

Copyright 2019 - 2025 The Samply Community

Licensed under the Apache License, Version 2.0 (the "License"); you may not use this file except in compliance with the License. You may obtain a copy of the License at

http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software distributed under the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the License for the specific language governing permissions and limitations under the License.

[1]: <http://docs.simplifier.net/vonkloader/>
[2]: <https://github.com/synthetichealth/uploader>
[3]: <https://github.com/samply/blazectl/releases/latest>
[4]: <https://github.com/samply/blaze>
[5]: <https://github.com/synthetichealth/synthea>
[6]: <https://github.com/tsenart/vegeta>
[7]: <https://en.wikipedia.org/wiki/Gzip>
[8]: <https://en.wikipedia.org/wiki/Bzip2>
[9]: <https://blaze-server.org/cql-queries/blazectl.html>
[10]: <https://github.com/cli/cli>
[11]: <https://docs.github.com/en/actions/concepts/security/artifact-attestations>
[12]: <https://apps.rancher.io/sbom-viewer>
[13]: <https://github.com/samply/blaze/blob/main/docs/api/operation/disk-perf.md>
