package handlers

import (
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	appstorage "github.com/Intteger157/singularity-mdm/server-windows/internal/storage"
)

const (
	bootstrapServiceName  = "SingularityMDMAgent"
	bootstrapInstallDir   = `C:\Program Files\Singularity MDM Agent`
	bootstrapStateDir     = `C:\ProgramData\Singularity MDM Agent`
	bootstrapRegistryPath = `HKLM:\SOFTWARE\Singularity MDM\Agent`
)

// GetEnrollBootstrapScript returns a PowerShell bootstrap script for zero-touch agent install.
func (h *WindowsHandler) GetEnrollBootstrapScript(c *gin.Context) {
	if db.DB == nil {
		c.String(http.StatusServiceUnavailable, "Enrollment security is not configured.")
		return
	}
	security, err := loadEnrollmentSecurityForBootstrap()
	if err != nil {
		log.Printf("[enroll-bootstrap] security settings failed: %v", err)
		c.String(http.StatusServiceUnavailable, "Enrollment security is not configured.")
		return
	}

	embeddedSecret := ""
	if security.EnrollmentMode == models.EnrollmentModeToken {
		urlToken := strings.TrimSpace(c.Query("token"))
		if urlToken == "" || enrollmentSecretsMismatch(urlToken, security.EnrollmentSecret) {
			c.String(http.StatusForbidden, "Invalid or missing enrollment token.")
			return
		}
		embeddedSecret = urlToken
	}

	provisioning, err := loadActiveEnrollmentProvisioning()
	if err != nil {
		log.Printf("[enroll-bootstrap] provisioning settings failed: %v", err)
		c.String(http.StatusInternalServerError, "Failed to prepare enrollment bootstrap script.")
		return
	}

	serverURL := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")), "/")
	base, err := url.Parse(serverURL)
	if err != nil || base.Scheme != "https" || base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		c.String(http.StatusServiceUnavailable, "A trusted HTTPS enrollment URL is not configured.")
		return
	}
	agentSHA256 := strings.TrimSpace(os.Getenv("WINDOWS_AGENT_EXE_SHA256"))
	digest, err := hex.DecodeString(agentSHA256)
	if err != nil || len(digest) != 32 {
		c.String(http.StatusServiceUnavailable, "A Windows agent release SHA-256 is not configured.")
		return
	}
	agentURL := serverURL + appstorage.AgentPublicPath()
	script := buildBootstrapScript(serverURL, agentURL, agentSHA256, security.EnrollmentMode, embeddedSecret, provisioning)

	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.String(http.StatusOK, script)
}

// DownloadAgentBinary serves the Windows agent executable for bootstrap installs.
func (h *WindowsHandler) DownloadAgentBinary(c *gin.Context) {
	binaryPath := appstorage.AgentBinaryPath()
	info, err := os.Stat(binaryPath)
	if err != nil || info.IsDir() || info.Size() == 0 {
		c.String(http.StatusNotFound, "Agent binary is not published on the server.")
		return
	}

	c.Header("Content-Type", "application/octet-stream")
	c.FileAttachment(binaryPath, appstorage.AgentBinaryName)
}

func buildBootstrapScript(
	serverURL, agentDownloadURL, agentSHA256, enrollmentMode, embeddedSecret string,
	provisioning *models.WindowsEnrollmentProvisioningSettings,
) string {
	installDir := bootstrapInstallDir
	stateDir := bootstrapStateDir
	stateFile := stateDir + `\state.json`
	agentExe := installDir + `\singularity-agent.exe`

	securityBlock := buildEnrollmentSecurityBlock(enrollmentMode, embeddedSecret)
	provisioningBlock := buildProvisioningBlock(provisioning)

	return fmt.Sprintf(`# Singularity MDM — Windows agent bootstrap
#Requires -RunAsAdministrator
$ErrorActionPreference = 'Stop'

$InstallDir = '%s'
$AgentExe = '%s'
$ServiceName = '%s'
$ServerUrl = '%s'
$AgentDownloadUrl = '%s'
$AgentSHA256 = '%s'
$StateDir = '%s'
$StateFile = '%s'
$RegisterUrl = ($ServerUrl.TrimEnd('/') + '/api/windows/register')

%s
Write-Host 'Singularity MDM: validating enrollment credentials...'
$RegisterResponse = Invoke-RestMethod -Uri $RegisterUrl -Method Post -Body (@{ enrollment_secret = $EnrollmentSecret } | ConvertTo-Json) -ContentType 'application/json; charset=utf-8' -MaximumRedirection 0
$EnrollmentToken = $RegisterResponse.enrollment_token
if ([string]::IsNullOrWhiteSpace($EnrollmentToken)) {
    throw 'Enrollment registration failed: missing enrollment token.'
}

Write-Host 'Singularity MDM: preparing install directory...'
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null

$Candidate = Join-Path $InstallDir ([IO.Path]::GetRandomFileName() + '.exe')
try {
    Write-Host 'Singularity MDM: downloading and verifying the agent...'
    Invoke-WebRequest -Uri $AgentDownloadUrl -OutFile $Candidate -UseBasicParsing -MaximumRedirection 0
    if ((Get-FileHash -LiteralPath $Candidate -Algorithm SHA256).Hash -ne $AgentSHA256) {
        throw 'Windows agent SHA-256 mismatch.'
    }

    Write-Host 'Singularity MDM: stopping existing processes to release file locks...'
if (Get-Service -Name $ServiceName -ErrorAction SilentlyContinue | Where-Object {$_.Status -ne 'Stopped'}) { Stop-Service -Name $ServiceName -Force -ErrorAction SilentlyContinue }
Stop-Process -Name "singularity-agent" -Force -ErrorAction SilentlyContinue

    if (Test-Path -LiteralPath $AgentExe) {
        [IO.File]::Replace($Candidate, $AgentExe, ($AgentExe + '.previous'))
    } else {
        Move-Item -LiteralPath $Candidate -Destination $AgentExe
    }
} finally {
    Remove-Item -LiteralPath $Candidate -Force -ErrorAction SilentlyContinue
}

Write-Host 'Singularity MDM: writing agent state...'
New-Item -ItemType Directory -Force -Path $StateDir | Out-Null
@{
    server_url = $ServerUrl
} | ConvertTo-Json | Set-Content -Path $StateFile -Encoding UTF8

Write-Host 'Singularity MDM: configuring registry...'
New-Item -Path '%s' -Force | Out-Null
Set-ItemProperty -Path '%s' -Name 'ServerURL' -Value $ServerUrl
Set-ItemProperty -Path '%s' -Name 'EnrollmentToken' -Value $EnrollmentToken

$existing = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
if ($null -ne $existing) {
    Write-Host 'Singularity MDM: replacing existing service...'
    if ($existing.Status -ne 'Stopped') {
        Stop-Service -Name $ServiceName -Force -ErrorAction SilentlyContinue
    }
    sc.exe delete $ServiceName | Out-Null
    Start-Sleep -Seconds 2
}

Write-Host 'Singularity MDM: registering Windows service...'
New-Service -Name $ServiceName -BinaryPathName ('"' + $AgentExe + '"') -DisplayName 'Singularity MDM Agent' -StartupType Automatic | Out-Null

Write-Host 'Singularity MDM: starting agent service...'
try {
    Start-Service -Name $ServiceName
} catch {
    $Previous = $AgentExe + '.previous'
    if (Test-Path -LiteralPath $Previous) {
        [IO.File]::Replace($Previous, $AgentExe, $null)
        Start-Service -Name $ServiceName
    }
    throw
}

Write-Host 'Singularity MDM Agent installed and started successfully.'
%s`, installDir, agentExe, bootstrapServiceName, escapePowerShellSingleQuoted(serverURL), escapePowerShellSingleQuoted(agentDownloadURL), escapePowerShellSingleQuoted(agentSHA256), stateDir, stateFile, securityBlock, bootstrapRegistryPath, bootstrapRegistryPath, bootstrapRegistryPath, provisioningBlock)
}

func buildEnrollmentSecurityBlock(enrollmentMode, embeddedSecret string) string {
	if enrollmentMode == models.EnrollmentModePassword {
		return `$EnrollmentSecret = Read-Host "Enter MDM Enrollment Password"`
	}

	return fmt.Sprintf(`$EnrollmentSecret = '%s'`, escapePowerShellSingleQuoted(embeddedSecret))
}

func buildProvisioningBlock(provisioning *models.WindowsEnrollmentProvisioningSettings) string {
	if provisioning == nil {
		return ""
	}

	adminUser := escapePowerShellDoubleQuoted(provisioning.AdminUsername)

	return fmt.Sprintf(`
Write-Host 'Singularity MDM: creating local administrator account...'
$AdminUsername = "%s"
$AdminPassword = $RegisterResponse.admin_password
if ([string]::IsNullOrWhiteSpace($AdminPassword)) {
    throw 'Registration failed: missing admin password.'
}
$SecurePassword = ConvertTo-SecureString $AdminPassword -AsPlainText -Force
New-LocalUser -Name $AdminUsername -Password $SecurePassword -Description "Singularity MDM Administrator" -ErrorAction SilentlyContinue
Add-LocalGroupMember -Group "Administrators" -Member $AdminUsername -ErrorAction SilentlyContinue
Set-LocalUser -Name $AdminUsername -PasswordNeverExpires $true

Write-Host 'Singularity MDM: skipping Windows OOBE setup screens...'
reg add "HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\OOBE" /v SkipMachineOOBE /t REG_DWORD /d 1 /f
reg add "HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\OOBE" /v SkipUserOOBE /t REG_DWORD /d 1 /f

Write-Host 'Singularity MDM: rebooting in 5 seconds to complete provisioning...'
shutdown /r /t 5
`, adminUser)
}

func escapePowerShellDoubleQuoted(value string) string {
	value = strings.ReplaceAll(value, "`", "``")
	value = strings.ReplaceAll(value, "$", "`$")
	value = strings.ReplaceAll(value, "\"", "`\"")
	return value
}

func escapePowerShellSingleQuoted(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}
