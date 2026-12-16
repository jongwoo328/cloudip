# cloudip

[English](./README.md) | [한국어](./docs/README_ko.md)

`cloudip` is a CLI tool that identifies which cloud provider manages the given IP address. You can input a single or multiple IPs, and the results can be displayed in various formats, such as table, json.

**🚨 Warning 🚨**

This project is currently under development, and features and options may change without notice until the official release. 

## Table of Contents
- [Features](#features)
- [Currently Supported Cloud Providers](#currently-supported-cloud-providers)
- [Installation](#installation)
  - [Arch Linux](#arch-linux)
  - [Binary Download](#binary-download)
- [Usage](#usage)
  - [Basic Usage](#basic-usage)
  - [Output Options](#output-options)
    - [Custom Delimiters](#custom-delimiters)
    - [Output Formats](#output-formats)
  - [Other Options](#other-options)
  - [Downloads and Cache Behavior](#downloads-and-cache-behavior)
  - [Error Handling](#error-handling)
- [Build from Source](#build-from-source)
- [License](#license)

## Features
- **Single IP Check**: Identify which cloud provider owns a specific IP.
- **Multiple IP Check**: Check multiple IP addresses at once.
- **IPv4 and IPv6 Support**: Supports both IPv4 and IPv6 addresses.
- **Format Output**: Display results in various formats using the `--format` option.
- **Provider Cache**: `cloudip` caches update checks for 24 hours by default and automatically tries to recover corrupt IP range files.

### Currently Supported Cloud Providers
- **AWS**: Amazon Web Services
- **GCP**: Google Cloud Platform
- **Azure**: Microsoft Azure
- **Cloudflare**: Cloudflare, Inc.
- **OCI**: Oracle Cloud Infrastructure
- **Vultr**: The Constant Company
- **DigitalOcean**: DigitalOcean, LLC

## Installation
### Homebrew (macOS only)
```shell
brew tap jongwoo328/cloudip
brew trust --tap jongwoo328/cloudip
brew install cloudip
```

### Arch Linux
> **Note**: The AUR package is no longer maintained.

[cloudip](https://aur.archlinux.org/packages/cloudip) is available as a package on the AUR.
You can install it using an AUR helper (e.g., `yay`):
```shell
yay -S cloudip
```

### Binary Download
Download the latest binary from the [Releases](https://github.com/jongwoo328/cloudip/releases) page.

**Supported Platforms**:
- Linux (x86)
- Linux (x86_64)
- Linux (ARM64)
- macOS (x86_64)
- macOS (ARM64)


## Usage

### Basic Usage

IP lookups require at least one IP argument: `cloudip IP [IP...]`. Use `--help` or `version` without an IP.

- Version Check
  ```shell
  cloudip version
  ```
  Output:
  ```text
  0.12.1
  ```

- Single IP Check
  ```shell
  cloudip 54.230.176.25
  ```
  Output:
  ```text
  54.230.176.25 aws
  ```

- Multiple IP Check
  ```shell
  cloudip 54.230.176.25 54.230.176.30 54.230.176.45
  ```
  Output:
  ```text
  54.230.176.25 aws
  54.230.176.30 aws
  54.230.176.45 aws
  ```

### Output Options
- #### Custom Delimiters
  You can specify a custom delimiter for the output. The default delimiter is a space.
  - Comma (,) Delimited
    ```shell
    cloudip 54.230.176.25 --delimiter=','
    ```
    Output:
    ```text
    54.230.176.25,aws
    ```

  - Tab (\t) Delimited
    ```shell
    cloudip 54.230.176.25 --delimiter=$'\t'
    ```
    Output:
    ```text
    54.230.176.25   aws
    ```
  and any other custom delimiters can be used.

- #### Output Formats
  Use the `--format` option to specify the output format. Supported formats include:

  - `text` (default): Displays results as simple text.
    ```shell
    cloudip 54.230.176.25 --format=text
    ```
    Output:
    ```text
    54.230.176.25 aws
    ```
    Use the `--header` option to include a header row.
    ```shell
    cloudip 54.230.176.25 --format=text --header
    ```
    Output:
    ```text
    IP Provider
    54.230.176.25 aws
    ```

  - `table`: Displays results in a table format. Columns are padded with spaces for alignment, making it easy to read. The header is always displayed.
    ```shell
    cloudip 54.230.176.25 --format=table
    ```
    Output:
    ```text
    IP            Provider
    54.230.176.25 aws
    ```
    The `--delimiter` option can also be used with the `table` format.
    ```shell
    cloudip 54.230.176.25 --format=table --delimiter=' | '
    ```
    Output:
    ```text
    IP            | Provider
    54.230.176.25 | aws
    ```

  - `json`: Outputs results in JSON format, suitable for parsing with tools like `jq`.
    ```shell
    cloudip 54.230.176.25 --format=json
    ```
    Output:
    ```json
    [{"ip":"54.230.176.25","provider":"aws","error":""}]
    ```
    JSON output uses lowercase keys: `ip`, `provider`, and `error`. If an IP check fails, `provider` is set to `error` and the `error` field contains the reason.

  - `csv`: This tool does not have a direct `--format=csv` option. 
    However, you can produce CSV-like output by combining `--format=text` with `--delimiter=','`.
    To include a header row, also add the `--header` option.
    ```shell
    cloudip 54.230.176.25 --format=text --delimiter=',' --header
    ```
    Output:
    ```csv
    IP,Provider
    54.230.176.25,aws
    ```

### Other Options
- Verbose Output
  The `--verbose`, `-v` option writes diagnostic logs to stderr and lookup results to stdout. With `--format=json --verbose`, stdout remains valid JSON.
  ```shell
  cloudip --verbose 54.230.176.25
  ```
  Example stderr (varies with cache state):
  ```text
  AWS IP ranges file does not exist.
  Downloading AWS IP ranges...
  AWS IP ranges updated [2024-12-27 04:12:30]
  ```
  stdout:
  ```text
  54.230.176.25 aws
  ```

- Skip Provider Data Updates
  Use `--no-update` to look up IPs using only local IP range files, without making network requests.
  ```shell
  cloudip --no-update 54.230.176.25
  ```
  With this option, `cloudip` skips reading or creating the update metadata file (`.metadata.json`). Lookups still work if that file is missing or corrupt. If a provider’s IP range file is missing or invalid, that provider fails to initialize.

### Downloads and Cache Behavior
After a successful update check, `cloudip` skips further checks for that provider for 24 hours. If a local IP range file fails validation, `cloudip` tries to download a replacement immediately, even within those 24 hours or when the upstream version is unchanged.

Each data download request has a 30-second timeout, including reading the response body. This is not a timeout for the entire command; multiple providers or requests can take longer overall.

If an update download or data validation fails, a valid existing cache can still be used, with diagnostics written to stderr. Failed downloads and invalid data do not overwrite the existing cache. If no usable cache is available, initialization of that provider fails.

JSON downloads and caches use case-sensitive field matching. Duplicate object names, invalid UTF-8, and trailing JSON data are rejected. Existing valid caches remain readable.

When checking multiple IPs in one batch, a provider that fails initialization is not initialized again in that batch. Other healthy providers are still checked, and a subsequent invocation retries the failed provider.

### Error Handling
Missing IP arguments or an unsupported `--format` value (including an empty value) cause an error before provider initialization or lookup, without printing result rows. Missing IP arguments also produce a usage hint.

Cache permission errors, invalid paths, and directories where files are expected are reported as file access errors. If the application storage directory cannot be created, the command writes diagnostics to stderr and exits with a non-zero status code.

After argument validation succeeds, if one or more IP checks fail, `cloudip` still prints all result rows and exits with a non-zero status code. In `text` and `table` formats, failed rows show `ERROR` in the provider column and detailed error messages are written to stderr. In `json` format, each row includes an `error` field.


---

## Build from Source
1. Ensure that Go is installed (Go v1.27.3 or later is needed).
2. Clone and build the project:
   ```shell
   git clone https://github.com/jongwoo328/cloudip.git
   cd cloudip
   go mod tidy
   go build -trimpath -o build/cloudip --ldflags '-X cloudip/cmd.Version=0.12.1'
   ```
3. The binary `cloudip` will be generated in the `build/` directory.

**Note for Maintainers**: For release builds, use `make build` which uses GoReleaser for cross-platform compilation and distribution.

## Development and Testing

### Testing
Run the test suite using the following commands:

```bash
# Run all tests
make test

# Run tests with verbose output
make test-verbose

# Run tests with coverage report
make test-coverage

# Run benchmark tests
make test-bench
```

---

## License
This project is licensed under the [Apache License 2.0](./LICENSE).

You may use this project in compliance with the terms and conditions of the Apache 2.0 License. For more details, see the LICENSE file or visit the [official Apache License website](http://www.apache.org/licenses/LICENSE-2.0).
