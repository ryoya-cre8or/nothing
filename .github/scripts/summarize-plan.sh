#!/usr/bin/env bash
set -euo pipefail

strip_colors() {
  sed $'s/\x1b\\[[0-9;]*m//g'
}

keep_resource_actions_and_totals() {
  grep -E '^(  # |Plan: )' || true
}

mask_aws_account_ids() {
  sed -E 's/[0-9]{12}/***/g'
}

strip_colors | keep_resource_actions_and_totals | mask_aws_account_ids
