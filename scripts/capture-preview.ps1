$ErrorActionPreference='Stop'
Set-Location (Join-Path $PSScriptRoot '..')
New-Item -ItemType Directory -Force 'assets/screenshots' | Out-Null
Add-Type -AssemblyName System.Drawing
Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class NDPreview {
 [StructLayout(LayoutKind.Sequential)] public struct Rect {public int L,T,R,B;}
 [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out Rect r);
 [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint f);
 [DllImport("user32.dll")] public static extern uint GetDpiForWindow(IntPtr h);
 [DllImport("user32.dll")] public static extern bool SetProcessDpiAwarenessContext(IntPtr ctx);
}
'@
[void][NDPreview]::SetProcessDpiAwarenessContext([IntPtr](-4))
foreach($kind in @('welcome','pairing')){
 $arg=if($kind -eq 'welcome'){'--welcome-preview'}else{'--preview'}
 $p=Start-Process (Resolve-Path dist/NativeDrop.exe) -ArgumentList $arg -PassThru
 try{
  $h=[IntPtr]::Zero
  for($i=0;$i -lt 25;$i++){Start-Sleep -Milliseconds 120;$p.Refresh();$h=$p.MainWindowHandle;if($h -ne [IntPtr]::Zero){break}}
  if($h -eq [IntPtr]::Zero){throw "$kind window not found"}
  $r=New-Object NDPreview+Rect
  [void][NDPreview]::GetWindowRect($h,[ref]$r)
  $bmp=New-Object System.Drawing.Bitmap(($r.R-$r.L),($r.B-$r.T))
  $g=[System.Drawing.Graphics]::FromImage($bmp)
  $dc=$g.GetHdc()
  try{$ok=[NDPreview]::PrintWindow($h,$dc,2)}finally{$g.ReleaseHdc($dc)}
  if(!$ok){throw "PrintWindow failed"}
  $dest=Join-Path (Get-Location) ("assets\screenshots\"+$kind+".png")
  $bmp.Save($dest,[System.Drawing.Imaging.ImageFormat]::Png)
  Write-Output "$kind : $($bmp.Width)x$($bmp.Height) DPI=$([NDPreview]::GetDpiForWindow($h))"
  $g.Dispose();$bmp.Dispose()
 }finally{Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue}
}
