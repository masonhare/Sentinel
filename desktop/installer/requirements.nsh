!include MUI2.nsh
!ifndef BUILD_UNINSTALLER
!include nsDialogs.nsh
!include LogicLib.nsh
!include x64.nsh
!include WinVer.nsh

Var SentinelRequirementsDialog
Var SentinelRequirementsStatus
Var SentinelRequirementsSkip
Var SentinelCaptureReady
Var SentinelPowerShell
Var SentinelInstallerFile

!include "${PROJECT_DIR}\installer\install-directory.nsh"

!macro customHeader
  !insertmacro SentinelDirectoryFunctions
!macroend

!macro customInit
  Call SentinelNormalizeInstallDirectory
  ${If} ${Silent}
  ${AndIf} $installMode == "CurrentUser"
    Call SentinelCheckInstallDirectory
    ${If} $SentinelDirectoryWritable != "yes"
      SetErrorLevel 2
      Quit
    ${EndIf}
  ${EndIf}
!macroend

!macro customInstallMode
  ; This callback runs after the selected mode has set its destination.
  !define MUI_PAGE_CUSTOMFUNCTION_LEAVE SentinelNormalizeInstallDirectory
!macroend

!macro customPageAfterChangeDir
  ; Keep electron-builder's destination normalization, then check access before
  ; its install section removes an old version or writes any application files.
  !define /redef MUI_PAGE_CUSTOMFUNCTION_PRE SentinelInstallFilesPre
  Page custom SentinelRequirementsPage SentinelRequirementsLeave
!macroend

Function SentinelInstallFilesPre
  Call SentinelNormalizeInstallDirectory
  Call instFilesPre
  Call SentinelCheckInstallDirectory
  ${If} $SentinelDirectoryWritable != "yes"
    MessageBox MB_OK|MB_ICONEXCLAMATION "Sentinel cannot write to the selected installation folder:$\r$\n$INSTDIR$\r$\n$\r$\nGo back and select a folder you can write to. For Program Files, choose Install for all users and approve the Windows permission prompt."
    Abort
  ${EndIf}
FunctionEnd

Function SentinelCheckRequirements
  StrCpy $SentinelCaptureReady "no"
  ${IfNot} ${AtLeastWin10}
    ${NSD_SetText} $SentinelRequirementsStatus "Windows 10 or later is required."
    Return
  ${EndIf}
  ${IfNot} ${RunningX64}
    ${NSD_SetText} $SentinelRequirementsStatus "64-bit Windows is required."
    Return
  ${EndIf}
  StrCpy $SentinelPowerShell "$WINDIR\Sysnative\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists "$SentinelPowerShell" +2 0
    StrCpy $SentinelPowerShell "$SYSDIR\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists "$SentinelPowerShell" sentinel_check_capture 0
    ${NSD_SetText} $SentinelRequirementsStatus "Windows PowerShell is missing. Enable Windows PowerShell to use live capture."
    Return
  sentinel_check_capture:
  ${NSD_SetText} $SentinelRequirementsStatus "Checking Wireshark capture tool, Npcap driver and adapter access..."
  nsExec::ExecToStack /TIMEOUT=15000 '"$SentinelPowerShell" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$PLUGINSDIR\check-capture.ps1"'
  Pop $0
  Pop $1
  ${If} $0 == "0"
    StrCpy $SentinelCaptureReady "yes"
    ${NSD_SetText} $SentinelRequirementsStatus "Ready for live capture: Wireshark capture tool and Npcap are available."
  ${ElseIf} $0 == "1"
    ${NSD_SetText} $SentinelRequirementsStatus "Missing Wireshark capture tool. Install Wireshark with Npcap using the buttons below."
  ${ElseIf} $0 == "2"
    ${NSD_SetText} $SentinelRequirementsStatus "Missing Npcap driver. Install Npcap, then check again."
  ${Else}
    ${NSD_SetText} $SentinelRequirementsStatus "Capture tools need attention. Check Npcap permissions or restart Windows, then check again."
  ${EndIf}
FunctionEnd

Function SentinelDownloadWireshark
  ExecShell "open" "https://www.wireshark.org/download.html"
FunctionEnd

Function SentinelDownloadNpcap
  ExecShell "open" "https://npcap.com/#download"
FunctionEnd

Function SentinelRunCaptureInstaller
  nsDialogs::SelectFileDialog open "$PROFILE\Downloads\" "Windows installers (*.exe)|*.exe"
  Pop $SentinelInstallerFile
  ${If} $SentinelInstallerFile == ""
    Return
  ${EndIf}
  ; Pass the file through the environment, never interpolate a selected path as PowerShell code.
  System::Call 'kernel32::SetEnvironmentVariable(t "SENTINEL_CAPTURE_INSTALLER", t "$SentinelInstallerFile") i.r0'
  nsExec::ExecToStack /TIMEOUT=15000 '"$SentinelPowerShell" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$PLUGINSDIR\check-capture-installer.ps1"'
  Pop $0
  Pop $1
  System::Call 'kernel32::SetEnvironmentVariable(t "SENTINEL_CAPTURE_INSTALLER", p 0) i.r2'
  ${If} $0 != "0"
    MessageBox MB_OK|MB_ICONEXCLAMATION "Choose an official Wireshark or Npcap installer with a valid publisher signature. Download it using the links on this page."
    Return
  ${EndIf}
  ClearErrors
  ExecShellWait "open" "$SentinelInstallerFile"
  ${If} ${Errors}
    MessageBox MB_OK|MB_ICONEXCLAMATION "The capture installer did not finish. You can run it from Downloads, then choose Check again here."
  ${EndIf}
  Call SentinelCheckRequirements
FunctionEnd

Function SentinelRequirementsPage
  !insertmacro MUI_HEADER_TEXT "Check requirements" "Prepare this computer for network monitoring."
  InitPluginsDir
  File /oname=$PLUGINSDIR\check-capture.ps1 "${PROJECT_DIR}\installer\check-capture.ps1"
  File /oname=$PLUGINSDIR\check-capture-installer.ps1 "${PROJECT_DIR}\installer\check-capture-installer.ps1"
  nsDialogs::Create 1018
  Pop $SentinelRequirementsDialog
  ${If} $SentinelRequirementsDialog == error
    Abort
  ${EndIf}
  ${NSD_CreateLabel} 0 0 100% 22u "Included: Sentinel app, local collector and app runtime. No Go, Node.js, Git or build commands are needed."
  Pop $0
  ${NSD_CreateLabel} 0 26u 100% 25u "Checking capture requirements..."
  Pop $SentinelRequirementsStatus
  ${NSD_CreateButton} 0 55u 48% 15u "Get Wireshark + Npcap"
  Pop $0
  ${NSD_OnClick} $0 SentinelDownloadWireshark
  ${NSD_CreateButton} 52% 55u 48% 15u "Get Npcap driver only"
  Pop $0
  ${NSD_OnClick} $0 SentinelDownloadNpcap
  ${NSD_CreateButton} 0 74u 48% 15u "Run downloaded installer..."
  Pop $0
  ${NSD_OnClick} $0 SentinelRunCaptureInstaller
  ${NSD_CreateButton} 52% 74u 48% 15u "Check again"
  Pop $0
  ${NSD_OnClick} $0 SentinelCheckRequirements
  ${NSD_CreateLabel} 0 94u 100% 24u "Use the official installers and default location, keep the capture tool selected, and include Npcap. Windows may ask for administrator approval. Return here when finished."
  Pop $0
  ${NSD_CreateCheckbox} 0 122u 100% 12u "Set up live capture later (saved data and simulation only)"
  Pop $SentinelRequirementsSkip
  Call SentinelCheckRequirements
  nsDialogs::Show
FunctionEnd

Function SentinelRequirementsLeave
  ${IfNot} ${AtLeastWin10}
    MessageBox MB_OK|MB_ICONEXCLAMATION "Sentinel requires Windows 10 or later."
    Abort
  ${EndIf}
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONEXCLAMATION "Sentinel requires 64-bit Windows."
    Abort
  ${EndIf}
  Call SentinelCheckRequirements
  ${NSD_GetState} $SentinelRequirementsSkip $0
  ${If} $SentinelCaptureReady != "yes"
  ${AndIf} $0 != ${BST_CHECKED}
    MessageBox MB_OK|MB_ICONINFORMATION "Install the missing capture tools and check again, or select Set up live capture later to continue without live packet capture."
    Abort
  ${EndIf}
FunctionEnd

!endif
