#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(dirname "$(readlink -f "$0")")"
. "$SCRIPT_DIR/util.sh"

BASE="http://localhost:8080/fhir"
NAME="$1"
EXPECTED_COUNT="$2"

EXPECTED_STRATIFIER_DATA=$(cat ".github/scripts/cql/$NAME.csv")

# Checks that the stratifier data of the given MeasureReport matches the
# expected stratifier data.
check_stratifier_data() {
  local desc="$1"
  local report="$2"
  local stratifier_data
  stratifier_data=$(echo "$report" | jq -r '.group[0].stratifier[0].stratum[] | [.value.text, .population[0].count] | @csv' | sort)
  if [ "$stratifier_data" = "$EXPECTED_STRATIFIER_DATA" ]; then
    echo "✅ $desc: stratifier data equals the expected stratifier data"
  else
    echo "🆘 $desc: stratifier data differs"
    echo "$stratifier_data"
    exit 1
  fi
}

evaluate_measure_file ".github/scripts/cql/$NAME.yml" "$EXPECTED_COUNT"
check_stratifier_data "measure file" "$REPORT"
check_stratifier_data "measure file with --force-create" "$FORCE_CREATE_REPORT"

evaluate_existing_measure "$FORCE_CREATE_REPORT" "$EXPECTED_COUNT"
