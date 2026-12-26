!include "MUI2.nsh"

!ifndef VERSION
  !define VERSION "6.2.1"
!endif

Name "ediary ${VERSION}"
OutFile "..\..\dist\ediary-v${VERSION}-windows-amd64-setup.exe"
InstallDir "$LOCALAPPDATA\ediary"
RequestExecutionLevel user

!define MUI_ICON "..\appicon.ico"
!define MUI_UNICON "..\appicon.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "sidebar.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "sidebar.bmp"
!define MUI_ABORTWARNING

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "Russian"
!insertmacro MUI_LANGUAGE "English"

Section "Install"
  SetOutPath "$INSTDIR"
  File "..\..\dist\ediary-v${VERSION}-windows-amd64-desktop.exe"
  Rename "$INSTDIR\ediary-v${VERSION}-windows-amd64-desktop.exe" "$INSTDIR\ediary.exe"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\ediary.lnk" "$INSTDIR\ediary.exe" "" "$INSTDIR\ediary.exe" 0
  CreateShortcut "$DESKTOP\ediary.lnk" "$INSTDIR\ediary.exe" "" "$INSTDIR\ediary.exe" 0
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\ediary.lnk"
  Delete "$DESKTOP\ediary.lnk"
  Delete "$INSTDIR\ediary.exe"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
SectionEnd
