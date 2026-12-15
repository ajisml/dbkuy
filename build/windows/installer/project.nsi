Unicode true

####
## Installer DBKuy 0.2.2 — per-user, tanpa admin.
##
## Lokasi dan pola proses mengikuti installer POS Kaskuy
## (perbaikan 13 Des 2026), dengan penyesuaian DBKuy:
##
## - Per-user di %LocalAppData%\Programs\DBKuy (RequestExecutionLevel
##   user): tidak ada prompt admin/UAC, tidak menulis Program Files,
##   dan uninstaller terdaftar di HKCU. Ini paling sedikit gesekan
##   untuk aplikasi desktop satu pengguna seperti DBKuy. Karena itu
##   makro wails.writeUninstaller / wails.deleteUninstaller TIDAK
##   dipakai: keduanya menulis HKLM (butuh admin).
## - Makro wails.webview2runtime juga TIDAK dipakai apa adanya: ia
##   menjalankan bootstrapper tanpa memeriksa kode keluar atau
##   registry sesudahnya, jadi kegagalan bisa diam-diam. Di bawah,
##   registry diperiksa lagi sesudah bootstrapper dan instalasi
##   berhenti dengan pesan jelas bila WebView2 tetap belum ada.
## - Data pengguna %AppData%\DBKuy (koneksi, riwayat/script,
##   pengaturan, log) tidak disentuh saat pasang/update. Uninstaller
##   menanyakannya dulu, bawaan simpan (No, termasuk mode senyap).
## - Uninstaller hanya menghapus file yang dipasang installer ini
##   (dbkuy.exe, uninstall.exe, shortcut, kunci registry) lalu
##   mencoba menghapus foldernya hanya bila sudah kosong. Tidak ada
##   RMDir /r pada $INSTDIR, jadi folder pilihan pengguna yang
##   berisi file lain tidak ikut terhapus.
## - AllowSkipFiles off: dialog file terkunci NSIS tidak menawarkan
##   Ignore, jadi exe lama tidak bisa tertinggal setengah jadi.
##
## Build (lihat build-installer.sh di folder ini):
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\dbkuy.exe project.nsi
## Define di bawah sengaja dipasang SEBELUM wails_tools.nsh supaya
## versi/level eksekusi tidak bergantung isi file hasil generate
## Wails itu.
####

!define INFO_PROJECTNAME    "DBKuy"
!define INFO_COMPANYNAME    "Ajis Maulana"
!define INFO_PRODUCTNAME    "DBKuy"
!define INFO_PRODUCTVERSION "0.2.2"
!define INFO_COPYRIGHT      "Ajis Maulana"
!define PRODUCT_EXECUTABLE  "dbkuy.exe"
!define UNINST_KEY_NAME     "DBKuy"
!define REQUEST_EXECUTION_LEVEL "user"

!define WAILS_WIN10_REQUIRED "DBKuy hanya didukung di Windows 10 (Server 2016) atau yang lebih baru."
!define WAILS_ARCHITECTURE_NOT_SUPPORTED "DBKuy tidak bisa dipasang di arsitektur Windows ini. Yang didukung: amd64"

!include "wails_tools.nsh"

!ifndef DBKUY_OUTFILE
    !define DBKUY_OUTFILE "..\..\bin\DBKuy-${INFO_PRODUCTVERSION}-${ARCH}-installer.exe"
!endif

# The version information for this two must consist of 4 parts
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Installer"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

# Jangan pernah tawarkan Ignore untuk file terkunci.
AllowSkipFiles off

!include "MUI.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_FINISHPAGE_NOAUTOCLOSE
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${PRODUCT_EXECUTABLE}"
!define MUI_FINISHPAGE_RUN_TEXT "Jalankan DBKuy sekarang"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_UNPAGE_FINISH

!insertmacro MUI_LANGUAGE "Indonesian"

Name "${INFO_PRODUCTNAME}"
OutFile "${DBKUY_OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\DBKuy"
ShowInstDetails show
ShowUninstDetails show

Var DBKuyHapusData

Function .onInit
   !insertmacro wails.checkArchitecture
   SetShellVarContext current
FunctionEnd

Function un.onInit
   SetShellVarContext current
FunctionEnd

####
## DBKuy yang masih berjalan mengunci exe-nya sendiri. Installer dan
## uninstaller karena itu mengecek proses SEBELUM menulis/menghapus
## file program (pola POS Kaskuy 13 Des 2026):
##
##   1. Tidak berjalan -> lanjut seperti biasa, tanpa prompt.
##   2. Berjalan -> minta persetujuan pengguna dulu, dengan peringatan
##      perubahan yang belum disimpan bisa hilang. Tidak pernah
##      diam-diam membunuh aplikasi; ditolak = batal bersih.
##   3. Disetujui -> tutup wajar dulu (taskkill tanpa /F mengirim
##      WM_CLOSE ke jendela), lalu tunggu proses benar-benar hilang
##      (cek tiap 500 ms, maks. sekitar 10 detik).
##   4. Masih membandel -> minta persetujuan KEDUA untuk paksa tutup
##      (taskkill /F /T; /T hanya mencakup pohon proses dbkuy.exe
##      sendiri termasuk anak WebView2-nya, bukan proses lain).
##   5. Tetap tidak bisa -> berhenti dengan pesan jelas. Exe tidak
##      pernah di-skip (Ignore akan meninggalkan versi lama).
##
## Deteksi memakai tasklist + find dari Windows sendiri; nsExec
## menyembunyikan jendela konsol. Pada mode senyap (/S) prompt
## dijawab No, jadi proses berhenti daripada menutup DBKuy tanpa izin.
####
!macro DBKUY_TUTUP_FUNGSI PREFIX
   # Keluar: 1 bila "${PRODUCT_EXECUTABLE}" masih berjalan, 0 bila tidak.
   Function ${PREFIX}DBKuyMasihBerjalan
      nsExec::Exec `"$SYSDIR\cmd.exe" /C tasklist /FI "IMAGENAME eq ${PRODUCT_EXECUTABLE}" /NH | find /I "${PRODUCT_EXECUTABLE}" >NUL 2>NUL`
      Pop $0
      # StrCmp, bukan perbandingan angka: kegagalan nsExec mengembalikan
      # teks, dan teks yang diubah jadi angka oleh NSIS bernilai 0.
      StrCmp $0 "0" 0 tidak_berjalan
         Push 1
         Return
      tidak_berjalan:
      Push 0
   FunctionEnd

   # Masuk: jumlah cek (tiap 500 ms). Keluar: 1 bila proses hilang.
   Function ${PREFIX}DBKuyTungguHilang
      Pop $R0
      tunggu_lagi:
         Call ${PREFIX}DBKuyMasihBerjalan
         Pop $R1
         StrCmp $R1 "0" sudah_hilang
         IntCmp $R0 0 masih_ada masih_ada
         Sleep 500
         IntOp $R0 $R0 - 1
         Goto tunggu_lagi
      sudah_hilang:
         Push 1
         Return
      masih_ada:
      Push 0
   FunctionEnd

   # Masuk: frasa aksi, mis. "instalasi DBKuy bisa dilanjutkan".
   # Keluar: 1 bila aman melanjutkan, 0 bila dibatalkan/gagal.
   Function ${PREFIX}PastikanDBKuyTertutup
      Pop $R9
      Call ${PREFIX}DBKuyMasihBerjalan
      Pop $R2
      StrCmp $R2 "0" aman
      MessageBox MB_YESNO|MB_ICONEXCLAMATION "DBKuy masih berjalan.$\r$\n$\r$\nAplikasi harus ditutup dulu sebelum $R9, karena Windows mengunci file dbkuy.exe yang sedang dipakai.$\r$\n$\r$\nPerhatian: perubahan yang belum disimpan (edit data atau query yang belum dijalankan/disimpan) bisa hilang. Bila masih ada pekerjaan, pilih No, simpan dulu di DBKuy, tutup aplikasinya, lalu jalankan lagi.$\r$\n$\r$\nPilih Yes untuk menutup DBKuy sekarang lalu melanjutkan, atau No untuk membatalkan." /SD IDNO IDYES tutup_wajar
         Push 0
         Return
      tutup_wajar:
      DetailPrint "Menutup DBKuy yang masih berjalan..."
      nsExec::Exec `"$SYSDIR\taskkill.exe" /IM "${PRODUCT_EXECUTABLE}"`
      Pop $0
      Push 20
      Call ${PREFIX}DBKuyTungguHilang
      Pop $R2
      StrCmp $R2 "1" tertutup
      MessageBox MB_YESNO|MB_ICONEXCLAMATION "DBKuy belum mau tertutup dengan cara biasa.$\r$\n$\r$\nPilih Yes untuk memaksa tutup DBKuy beserta proses anaknya (WebView2) lalu melanjutkan. Perubahan yang belum disimpan akan hilang.$\r$\n$\r$\nPilih No untuk membatalkan." /SD IDNO IDYES tutup_paksa
         Push 0
         Return
      tutup_paksa:
      DetailPrint "Memaksa tutup DBKuy..."
      nsExec::Exec `"$SYSDIR\taskkill.exe" /F /T /IM "${PRODUCT_EXECUTABLE}"`
      Pop $0
      Push 20
      Call ${PREFIX}DBKuyTungguHilang
      Pop $R2
      StrCmp $R2 "1" tertutup
      MessageBox MB_OK|MB_ICONSTOP "DBKuy tidak bisa ditutup, jadi proses ini dihentikan agar file lama tidak tertinggal setengah jadi.$\r$\n$\r$\nTutup DBKuy manual (jendela aplikasinya, atau Task Manager), lalu jalankan lagi." /SD IDOK
      Push 0
      Return
      tertutup:
      DetailPrint "DBKuy sudah tertutup."
      aman:
      Push 1
   FunctionEnd
!macroend

!insertmacro DBKUY_TUTUP_FUNGSI ""
!insertmacro DBKUY_TUTUP_FUNGSI "un."

####
## WebView2 Runtime. Kunci registry sama dengan pola Wails/POS
## (EdgeUpdate client GUID {F3017226-FE2A-4295-8BDF-00C3A9A7E4C5},
## nilai "pv"), diperiksa di HKLM WOW6432Node, HKLM native, dan HKCU
## (instalasi per-user). "pv" kosong atau 0.0.0.0 berarti belum ada.
## Bila belum ada, bootstrapper Microsoft yang tertanam
## (tmp\MicrosoftEdgeWebview2Setup.exe, bootstrapper online — perlu
## internet) dijalankan /silent /install seperti Wails, lalu registry
## diperiksa LAGI: tetap belum ada = instalasi berhenti dengan pesan
## jelas dan tautan resmi, sebelum file aplikasi ditulis.
####
Function WebView2Terpasang
   SetRegView 64
   ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
   StrCmp $0 "" cek_hklm_native
   StrCmp $0 "0.0.0.0" cek_hklm_native ada
   cek_hklm_native:
   ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
   StrCmp $0 "" cek_hkcu
   StrCmp $0 "0.0.0.0" cek_hkcu ada
   cek_hkcu:
   ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
   StrCmp $0 "" tidak_ada
   StrCmp $0 "0.0.0.0" tidak_ada ada
   tidak_ada:
      Push 0
      Return
   ada:
   Push 1
FunctionEnd

# Keluar: 1 bila WebView2 tersedia, 0 bila tidak berhasil dipasang.
Function PastikanWebView2
   Call WebView2Terpasang
   Pop $0
   StrCmp $0 "1" sudah_ada
   DetailPrint "Microsoft Edge WebView2 Runtime belum terdeteksi; memasangnya lewat bootstrapper Microsoft (perlu internet)..."
   InitPluginsDir
   CreateDirectory "$PLUGINSDIR\webview2bootstrapper"
   SetOutPath "$PLUGINSDIR\webview2bootstrapper"
   File "tmp\MicrosoftEdgeWebview2Setup.exe"
   ExecWait '"$PLUGINSDIR\webview2bootstrapper\MicrosoftEdgeWebview2Setup.exe" /silent /install' $1
   Call WebView2Terpasang
   Pop $0
   StrCmp $0 "1" baru_terpasang
   MessageBox MB_OK|MB_ICONSTOP "Microsoft Edge WebView2 Runtime belum berhasil dipasang (kode keluar bootstrapper: $1).$\r$\n$\r$\nDBKuy membutuhkan WebView2, jadi instalasi dihentikan dan file aplikasi belum ditulis. Periksa koneksi internet, atau pasang WebView2 Runtime manual dari Microsoft:$\r$\nhttps://developer.microsoft.com/microsoft-edge/webview2/$\r$\n$\r$\nSesudah itu jalankan installer DBKuy lagi." /SD IDOK
   Push 0
   Return
   baru_terpasang:
   DetailPrint "WebView2 Runtime sudah terpasang."
   sudah_ada:
   Push 1
FunctionEnd

Section "DBKuy (aplikasi)" SecApp
    SectionIn RO
    SetShellVarContext current

    # Sebelum menulis file apa pun: DBKuy lama yang masih berjalan
    # mengunci exe-nya. Data %AppData%\DBKuy tidak disentuh.
    Push "instalasi DBKuy bisa dilanjutkan"
    Call PastikanDBKuyTertutup
    Pop $0
    StrCmp $0 "1" dbkuy_aman_dipasang
       Abort "Instalasi dibatalkan karena DBKuy masih berjalan."
    dbkuy_aman_dipasang:

    Call PastikanWebView2
    Pop $0
    StrCmp $0 "1" webview2_aman
       Abort "Instalasi dibatalkan karena WebView2 Runtime belum terpasang."
    webview2_aman:

    SetOverwrite on
    SetOutPath $INSTDIR

    !insertmacro wails.files

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortcut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    !insertmacro wails.associateFiles
    !insertmacro wails.associateCustomProtocols

    # Uninstaller per-user: HKCU, bukan HKLM seperti makro Wails.
    WriteUninstaller "$INSTDIR\uninstall.exe"

    SetRegView 64
    WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${INFO_COMPANYNAME}"
    WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "${INFO_PRODUCTNAME}"
    WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${INFO_PRODUCTVERSION}"
    WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${PRODUCT_EXECUTABLE},0"
    WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
    WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" "$\"$INSTDIR\uninstall.exe$\""
    WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" "$\"$INSTDIR\uninstall.exe$\" /S"
    WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
    WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1

    ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
    IntFmt $0 "0x%08X" $0
    WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" "$0"
SectionEnd

Section "uninstall"
    SetShellVarContext current

    # Perlindungan yang sama sebelum menghapus file apa pun.
    Push "DBKuy bisa dihapus"
    Call un.PastikanDBKuyTertutup
    Pop $0
    StrCmp $0 "1" dbkuy_aman_dihapus
       Abort "Uninstall dibatalkan karena DBKuy masih berjalan."
    dbkuy_aman_dihapus:

    # Data pengguna hanya dihapus bila pengguna menjawab Yes di sini;
    # bawaan (termasuk mode senyap) adalah simpan.
    StrCpy $DBKuyHapusData "0"
    MessageBox MB_YESNO|MB_ICONQUESTION "Hapus juga data DBKuy di $APPDATA\DBKuy?$\r$\n$\r$\nData itu berisi daftar koneksi, riwayat dan script, pengaturan, dan log. Pilih No untuk menyimpannya (pilihan bawaan), atau Yes untuk menghapusnya permanen.$\r$\n$\r$\nCatatan: password yang tersimpan di Windows Credential Manager tidak ikut dihapus oleh uninstaller ini." /SD IDNO IDYES data_dihapus
    Goto data_diputuskan
    data_dihapus:
    StrCpy $DBKuyHapusData "1"
    data_diputuskan:

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    # Hanya file yang dipasang installer ini; foldernya hanya hilang
    # bila sudah kosong (RMDir tanpa /r).
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}"
    Delete "$INSTDIR\uninstall.exe"
    RMDir $INSTDIR

    !insertmacro wails.unassociateFiles
    !insertmacro wails.unassociateCustomProtocols

    SetRegView 64
    DeleteRegKey HKCU "${UNINST_KEY}"

    StrCmp $DBKuyHapusData "1" 0 selesai
    RMDir /r "$APPDATA\DBKuy"
    selesai:
SectionEnd
