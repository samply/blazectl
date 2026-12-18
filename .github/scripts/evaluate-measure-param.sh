#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(dirname "$(readlink -f "$0")")"
. "$SCRIPT_DIR/util.sh"

BASE="http://localhost:8080/fhir"
NAME="$1"
PARAM_NAME="$2"
PARAM_VALUE="$3"
EXPECTED_COUNT="$4"

evaluate_measure_file ".github/scripts/cql/$NAME.yml" "$EXPECTED_COUNT" --parameter "$PARAM_NAME=$PARAM_VALUE"

evaluate_existing_measure "$FORCE_CREATE_REPORT" "$EXPECTED_COUNT" --parameter "$PARAM_NAME=$PARAM_VALUE"
