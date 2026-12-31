# Save a picture of the Unity Hub window as it is now. It does not start, move
# or focus Hub.
param([Parameter(Mandatory)][string]$Out)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
Add-Type @'
using System; using System.Runtime.InteropServices;
public static class HubWin {
  public struct R { public int L, T, Rt, B; }
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out R r);
  [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr h);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint flags);
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
}
'@
[void][HubWin]::SetProcessDPIAware()
$hub = Get-Process 'Unity Hub' -ErrorAction SilentlyContinue | Where-Object MainWindowHandle -NE 0 | Select-Object -First 1
if (-not $hub) { [Console]::Error.WriteLine('Unity Hub has no open window'); exit 1 }
$h = $hub.MainWindowHandle
if ([HubWin]::IsIconic($h)) { [Console]::Error.WriteLine('Unity Hub is minimized'); exit 1 }
$r = New-Object HubWin+R
[void][HubWin]::GetWindowRect($h, [ref]$r)
$bmp = New-Object System.Drawing.Bitmap ($r.Rt - $r.L), ($r.B - $r.T)
$g = [System.Drawing.Graphics]::FromImage($bmp)
$dc = $g.GetHdc()
$ok = [HubWin]::PrintWindow($h, $dc, 2) # 2: include content drawn by the GPU
$g.ReleaseHdc($dc)
if (-not $ok) { [Console]::Error.WriteLine('Windows could not copy the Hub window'); exit 1 }
[void](New-Item -ItemType Directory -Force (Split-Path $Out))
$bmp.Save($Out, [System.Drawing.Imaging.ImageFormat]::Png)
$Out
exit 0
