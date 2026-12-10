"""Gera rsrc_windows_amd64.syso e rsrc_windows_arm64.syso (ícone, versão e manifesto do .exe).
O Go embute sozinho os .syso da raiz no build do Windows. Rode de novo a cada versão nova:
    python tools/gen_winres.py 1.1.0
Precisa do windres (MSYS2: pacman -S mingw-w64-ucrt-x86_64-binutils). O windres só gera x86-64; para ARM64
o arquivo é o mesmo com a máquina e o tipo das realocações trocados (o conteúdo de recurso não muda)."""
import shutil, struct, subprocess, sys, tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
WINDRES = shutil.which("windres") or r"C:\msys64\ucrt64\bin\windres.exe"

MANIFEST = """<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="SkyScan.Agent" version="{v4}"/>
  <description>SkyScan Agent</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application><supportedOS Id="{{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}}"/></application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
    </windowsSettings>
  </application>
  <dependency><dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0"
      processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly></dependency>
</assembly>
"""

RC = """#pragma code_page(65001)
1 ICON "{ico}"
1 24 "{manifest}"
1 VERSIONINFO
FILEVERSION {c}
PRODUCTVERSION {c}
FILEOS 0x40004
FILETYPE 0x1
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "041604B0"
    BEGIN
      VALUE "CompanyName", "SkyScan"
      VALUE "FileDescription", "SkyScan Agent"
      VALUE "FileVersion", "{v}"
      VALUE "InternalName", "skyscan-agent"
      VALUE "OriginalFilename", "skyscan-agent.exe"
      VALUE "ProductName", "SkyScan Agent"
      VALUE "ProductVersion", "{v}"
      VALUE "LegalCopyright", "github.com/dante-ernande/agent-skyscan"
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x0416, 1200
  END
END
"""


def to_arm64(coff: bytes) -> bytes:
    """COFF x86-64 → ARM64: Machine 0x8664 → 0xAA64; IMAGE_REL_AMD64_ADDR32NB (3) → IMAGE_REL_ARM64_ADDR32NB (2)."""
    b = bytearray(coff)
    machine, nsec = struct.unpack_from("<HH", b, 0)
    assert machine == 0x8664, hex(machine)
    struct.pack_into("<H", b, 0, 0xAA64)
    opt = struct.unpack_from("<H", b, 16)[0]
    for i in range(nsec):
        sh = 20 + opt + i * 40
        ptr = struct.unpack_from("<I", b, sh + 24)[0]
        n = struct.unpack_from("<H", b, sh + 32)[0]
        for r in range(n):
            t = ptr + r * 10 + 8
            typ = struct.unpack_from("<H", b, t)[0]
            assert typ == 3, f"realocação inesperada {typ}"
            struct.pack_into("<H", b, t, 2)
    return bytes(b)


def main(version: str):
    parts = (version.split("-")[0].split(".") + ["0"] * 4)[:4]
    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path(tmp)
        (tmp / "app.manifest").write_text(MANIFEST.format(v4=".".join(parts)), encoding="utf-8")
        shutil.copy(ROOT / "internal" / "assets" / "icon.ico", tmp / "icon.ico")
        (tmp / "app.rc").write_text(RC.format(ico="icon.ico", manifest="app.manifest", v=version, c=",".join(parts)), encoding="utf-8")
        out = tmp / "rsrc.o"
        subprocess.run([WINDRES, "-c", "65001", "-i", "app.rc", "-O", "coff", "-F", "pe-x86-64", "-o", str(out)], cwd=tmp, check=True)
        amd64 = out.read_bytes()
    (ROOT / "rsrc_windows_amd64.syso").write_bytes(amd64)
    (ROOT / "rsrc_windows_arm64.syso").write_bytes(to_arm64(amd64))
    print("ok", version, len(amd64), "bytes")


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else "0.0.0")
