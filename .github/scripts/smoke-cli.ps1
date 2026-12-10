param(
    [Parameter(Mandatory = $true)]
    [string]$Binary
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$binaryPath = (Resolve-Path $Binary).Path
$repository = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$legacyLog = Join-Path $repository 'testdata\legacy-v0.1.0-log.md'
$root = Join-Path $env:RUNNER_TEMP "papercuts-cli-smoke-$([guid]::NewGuid())"
New-Item -ItemType Directory -Path $root | Out-Null

function Assert-ExitCode {
    param([int]$Want, [string]$Operation)
    if ($LASTEXITCODE -ne $Want) {
        throw "$Operation exit code was $LASTEXITCODE; want $Want"
    }
}

function Assert-FileContains {
    param([string]$Path, [string]$Text)
    if (-not (Select-String -Path $Path -SimpleMatch $Text -Quiet)) {
        throw "$Path does not contain: $Text"
    }
}

$savedProfile = $env:USERPROFILE
$savedStore = $env:PAPERCUTS_DIR
try {
    # The first command of a new user: no setup, any directory, default store.
    $userHome = Join-Path $root 'home'
    $work = Join-Path $root 'any\directory'
    New-Item -ItemType Directory -Path $userHome, $work | Out-Null
    Push-Location $work
    try {
        $env:USERPROFILE = $userHome
        Remove-Item Env:PAPERCUTS_DIR -ErrorAction SilentlyContinue
        & $binaryPath 'smoke: the first command ran without setup. Check: the default store.'
        Assert-ExitCode 0 'first capture without setup'
        Assert-FileContains (Join-Path $userHome '.papercuts\captures.jsonl') 'the first command ran without setup'
        if (Get-ChildItem -Force $work) {
            throw 'capture wrote into the working directory'
        }
    }
    finally {
        $env:USERPROFILE = $savedProfile
        Pop-Location
    }

    $store = Join-Path $root 'store'
    $env:PAPERCUTS_DIR = $store
    $captures = Join-Path $store 'captures.jsonl'

    # Commands written for v0.1.0 still record the friction.
    & $binaryPath init --no-agents
    Assert-ExitCode 0 'init from old habit'
    & $binaryPath capture --global --severity low 'old form smoke'
    Assert-ExitCode 0 'capture in the v0.1.0 form'
    "stdin line one`nstdin line two" | & $binaryPath capture --severity medium --stdin
    Assert-ExitCode 0 'stdin capture'
    Assert-FileContains $captures 'old form smoke'
    Assert-FileContains $captures 'stdin line one\nstdin line two'

    # A mistyped command fails, says how to capture, and writes nothing.
    $unknown = & $binaryPath status 2>&1
    Assert-ExitCode 2 'unknown command'
    if (-not (($unknown -join "`n").Contains('to record friction run'))) {
        throw "unknown command did not say how to capture: $unknown"
    }
    if (@(Get-Content $captures).Count -ne 2) {
        throw 'a failed command changed the store'
    }

    # Triage puts a capture into the ranked queue.
    $id = (@(& $binaryPath list)[0] -split '\s+')[0]
    Assert-ExitCode 0 'list'
    & $binaryPath triage $id fix --priority 1 --note 'smoke note'
    Assert-ExitCode 0 'triage'
    $queue = (& $binaryPath queue) -join "`n"
    Assert-ExitCode 0 'queue'
    if (-not ($queue.Contains($id) -and $queue.Contains('smoke note'))) {
        throw "queue does not show the triaged capture: $queue"
    }

    # A v0.1.0 log imports once.
    $first = (& $binaryPath import $legacyLog) -join "`n"
    Assert-ExitCode 0 'import'
    if ($first -notmatch '^Imported [1-9]') {
        throw "import did not add captures: $first"
    }
    $second = (& $binaryPath import $legacyLog) -join "`n"
    Assert-ExitCode 0 'repeated import'
    if (-not $second.Contains('Imported 0 captures')) {
        throw "repeated import added captures: $second"
    }
}
finally {
    $env:USERPROFILE = $savedProfile
    $env:PAPERCUTS_DIR = $savedStore
    Remove-Item -Recurse -Force $root -ErrorAction SilentlyContinue
}
