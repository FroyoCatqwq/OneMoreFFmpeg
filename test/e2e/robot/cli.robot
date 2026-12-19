*** Settings ***
Library    Process
Library    OperatingSystem
Suite Setup    Set Environment Variable    ONE_MORE_FFMPEG_HOME    ${TEMPDIR}${/}omf-robot

*** Variables ***
${CLI}    %{OMF_BINARY}

*** Test Cases ***
Version Returns JSON
    ${result}=    Run Process    ${CLI}    version    --output-format    json    --detail    full
    Should Be Equal As Integers    ${result.rc}    0
    Should Contain    ${result.stdout}    "omf.version/v2"

Provider List Is Offline
    ${result}=    Run Process    ${CLI}    provider    list    --output-format    json    --detail    full
    Should Be Equal As Integers    ${result.rc}    0
    Should Contain    ${result.stdout}    "omf.provider/v2"

Doctor Returns Report
    ${result}=    Run Process    ${CLI}    doctor    --output-format    json    --detail    full
    Should Be Equal As Integers    ${result.rc}    0
    Should Contain    ${result.stdout}    "omf.doctor/v2"

Doctor Strict Unhealthy Exits Nonzero
    ${result}=    Run Process    ${CLI}    doctor    --strict    --output-format    json    --detail    full
    Should Be Equal As Integers    ${result.rc}    1
    Should Contain    ${result.stdout}    OMF-E6006

Env System Consent Dry Run
    ${result}=    Run Process    ${CLI}    env    set    --system    --authorize-system    --output-format    json    --detail    full
    Should Be Equal As Integers    ${result.rc}    0
    Should Contain    ${result.stdout}    "dry_run":true
