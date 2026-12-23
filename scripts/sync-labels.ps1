[CmdletBinding(SupportsShouldProcess)]
param([string]$Repository = 'CasttiFlorenz/software-engineering-course-design')
$ErrorActionPreference = 'Stop'
$labels = Get-Content -LiteralPath (Join-Path $PSScriptRoot '../.github/labels.json') -Raw -Encoding utf8 | ConvertFrom-Json
foreach ($label in $labels) {
    if ($PSCmdlet.ShouldProcess($Repository, "同步 $($label.name)")) {
        gh label create $label.name --repo $Repository --color $label.color --description $label.description --force
        if ($LASTEXITCODE -ne 0) { throw "同步失败 $($label.name)" }
    }
}
