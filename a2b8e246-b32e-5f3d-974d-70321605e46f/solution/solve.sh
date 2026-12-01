#!/bin/bash
# FORGE-CANARY-BEGIN
# FORGE-CANARY-SLOT-1: d6e770f6dbd6e1f029576bec43a2c3004dad4e7cc78f336bc08eb8d972a3656c
# FORGE-CANARY-SLOT-2: da1d4a7c92c6683d4062412de36802d6b12f27b0abade11cd7fe171252ebecfd
# FORGE-CANARY-SLOT-3: 817fb6de219614f225e28676754105847f1fd8dc72131d6dc8388ae8691b0b07
# FORGE-CANARY-SLOT-4: 39a35dff8f94f6f3bfa8bc9c95301aaffc12baf728184b7288e1cc7fcd89f917
# FORGE-CANARY-END
# The oracle: install the reference suite into the editable surface and change nothing else.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
install -m 0644 "$here/reference/replaced_identity_test.go" "/app/opentelemetry-collector-contrib/processor/k8sattributesprocessor/internal/kube/replaced_identity_test.go"
install -m 0644 "$here/reference/replaced_identity_derived_test.go" "/app/opentelemetry-collector-contrib/processor/k8sattributesprocessor/internal/kube/replaced_identity_derived_test.go"
