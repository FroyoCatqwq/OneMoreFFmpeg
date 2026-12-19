*** Settings ***
Library    Process
Library    OperatingSystem
Library    Collections
Suite Setup    Set Environment Variable    ONE_MORE_FFMPEG_HOME    ${TEMPDIR}${/}omf-robot-modules

*** Variables ***
${CLI}    %{OMF_BINARY}

*** Test Cases ***
Top Level Help Succeeds
    ${result}=    Run Process    ${CLI}    --help
    Should Be Equal As Integers    ${result.rc}    0
    Should Contain    ${result.stdout}    capabilities
    Should Contain    ${result.stdout}    preflight
    Should Contain    ${result.stdout}    hardware

Preflight Input Usage Flag Not Swallowed
    ${result}=    Run Process    ${CLI}    preflight    --scope    hardware    --input    --usage
    Should Be Equal As Integers    ${result.rc}    0
    Should Contain    ${result.stdout}    preflight
    Should Not Contain    ${result.stderr}    OMF-E7005

Json Help Is Refused With Error Envelope
    ${result}=    Run Process    ${CLI}    --output-format    json    help
    Should Be Equal As Integers    ${result.rc}    1
    Should Contain    ${result.stdout}    "omf.error/v2"
    Should Contain    ${result.stdout}    OMF-E1001

Hardware Profile Returns JSON Contract
    ${result}=    Run Process    ${CLI}    hardware    --output-format    json    --detail    full
    Should Be Equal As Integers    ${result.rc}    0
    Should Contain    ${result.stdout}    "omf.hardware/v2"
    Should Contain    ${result.stdout}    "logical_cores"

Preflight Without Installed FFmpeg Fails With Error Envelope
    ${result}=    Run Process    ${CLI}    preflight    --no-path    --no-env    --no-common    --output-format    json    --detail    full
    Should Not Be Equal As Integers    ${result.rc}    0
    Should Contain    ${result.stdout}    "omf.error/v2"
    Should Contain    ${result.stdout}    OMF-E

Provider Add Dry Run Validates Contract
    ${sha}=    Evaluate    "a" * 64
    ${result}=    Run Process    ${CLI}    provider    add    --id    robot-demo    --url    https://example.invalid/ffmpeg.zip    --sha256    ${sha}    --output-format    json    --detail    full
    Should Be Equal As Integers    ${result.rc}    0
    Should Contain    ${result.stdout}    "omf.provider/v2"
    Should Contain    ${result.stdout}    "status":"dry-run"

Journal List Offline Returns JSON
    ${result}=    Run Process    ${CLI}    journal    list    --output-format    json    --detail    full
    Should Be Equal As Integers    ${result.rc}    0
    Should Contain    ${result.stdout}    "omf.journal/v2"

Shell Completions Generate Scripts For Supported Shells
    FOR    ${shell}    IN    bash    zsh    fish    powershell
        ${result}=    Run Process    ${CLI}    completion    ${shell}
        Should Be Equal As Integers    ${result.rc}    0
        Should Contain    ${result.stdout}    one-more-ffmpeg
    END

Unsupported Cmd Shell Completion Fails Cleanly
    ${result}=    Run Process    ${CLI}    completion    cmd
    Should Be Equal As Integers    ${result.rc}    2
    Should Contain    ${result.stderr}    OMF-E7005
