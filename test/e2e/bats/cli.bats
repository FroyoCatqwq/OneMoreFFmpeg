#!/usr/bin/env bats

setup() {
  : "${OMF_BINARY:?set OMF_BINARY to the built CLI}"
  export ONE_MORE_FFMPEG_HOME="$BATS_TEST_TMPDIR/data-root"
}

@test "version --output-format json returns v2 envelope" {
  run "$OMF_BINARY" version --output-format json --detail full
  [ "$status" -eq 0 ]
  [[ "$output" == *'"schema":"omf.version/v2"'* ]]
}

@test "provider list works offline" {
  run "$OMF_BINARY" provider list --output-format json --detail full
  [ "$status" -eq 0 ]
  [[ "$output" == *'"schema":"omf.provider/v2"'* ]]
}

@test "doctor always returns a report" {
  run "$OMF_BINARY" doctor --output-format json --detail full
  [ "$status" -eq 0 ]
  [[ "$output" == *'"schema":"omf.doctor/v2"'* ]]
}

@test "doctor --strict exits nonzero when unhealthy" {
  run "$OMF_BINARY" doctor --strict --output-format json --detail full
  [ "$status" -eq 1 ]
  [[ "$output" == *'OMF-E6006'* ]]
}

@test "env system scope with consent is a dry-run by default" {
  run "$OMF_BINARY" env set --system --authorize-system --output-format json --detail full
  [ "$status" -eq 0 ]
  [[ "$output" == *'"dry_run":true'* ]]
}
