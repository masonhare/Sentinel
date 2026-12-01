!ifndef SENTINEL_INSTALL_DIRECTORY
!define SENTINEL_INSTALL_DIRECTORY
!include LogicLib.nsh

Var SentinelDirectoryProbe
Var SentinelDirectoryWritable

; Expand after electron-builder declares its installMode variable.
!macro SentinelDirectoryFunctions
Function SentinelNormalizeInstallDirectory
  Push $0
  ; A per-user install must not reuse a protected destination from another mode.
  ${If} $installMode == "CurrentUser"
    System::Call 'shlwapi::PathIsPrefixW(w "$PROGRAMFILES64", w "$INSTDIR") i.r0'
    ${If} $0 == 0
      System::Call 'shlwapi::PathIsPrefixW(w "$PROGRAMFILES32", w "$INSTDIR") i.r0'
    ${EndIf}
    ${If} $0 != 0
      StrCpy $INSTDIR "$LOCALAPPDATA\Programs\${APP_FILENAME}"
    ${EndIf}
  ${EndIf}
  Pop $0
FunctionEnd

Function SentinelCheckInstallDirectory
  StrCpy $SentinelDirectoryWritable "no"
  ClearErrors
  CreateDirectory "$INSTDIR"
  ${If} ${Errors}
    Return
  ${EndIf}
  ; Create a unique probe rather than touching an existing app/uninstaller file.
  GetTempFileName $SentinelDirectoryProbe "$INSTDIR"
  ${IfNot} ${Errors}
    Delete "$SentinelDirectoryProbe"
    StrCpy $SentinelDirectoryWritable "yes"
  ${EndIf}
FunctionEnd
!macroend
!endif
