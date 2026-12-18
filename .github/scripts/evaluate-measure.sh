#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(dirname "$(readlink -f "$0")")"
. "$SCRIPT_DIR/util.sh"

BASE="http://localhost:8080/fhir"
NAME="$1"
EXPECTED_COUNT="$2"

evaluate_measure_file ".github/scripts/cql/$NAME.yml" "$EXPECTED_COUNT"

evaluate_existing_measure "$FORCE_CREATE_REPORT" "$EXPECTED_COUNT"
