# Query the Windows Restart Manager for what locks a path (file OR dir).
param([Parameter(Mandatory=$true)][string]$Path)
$src = @'
using System;
using System.Runtime.InteropServices;
public static class RmQuery {
    [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)]
    public struct RM_UNIQUE_PROCESS { public int dwProcessId; public System.Runtime.InteropServices.ComTypes.FILETIME ProcessStartTime; }
    const int RmRebootReasonNone = 0;
    const int CCH_RM_MAX_APP_NAME = 255;
    const int CCH_RM_MAX_SVC_NAME = 63;
    [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)]
    public struct RM_PROCESS_INFO {
        public RM_UNIQUE_PROCESS Process;
        [MarshalAs(UnmanagedType.ByValTStr, SizeConst = CCH_RM_MAX_APP_NAME + 1)] public string strAppName;
        [MarshalAs(UnmanagedType.ByValTStr, SizeConst = CCH_RM_MAX_SVC_NAME + 1)] public string strServiceShortName;
        public int ApplicationType; public uint AppStatus; public uint TSSessionId;
        [MarshalAs(UnmanagedType.Bool)] public bool bRestartable;
    }
    [DllImport("rstrtmgr.dll", CharSet=CharSet.Unicode)]
    static extern int RmRegisterResources(uint pSessionHandle, uint nFiles, string[] rgsFilenames, uint nApplications, RM_UNIQUE_PROCESS[] rgApplications, uint nServices, string[] rgsServiceNames);
    [DllImport("rstrtmgr.dll", CharSet=CharSet.Unicode)]
    static extern int RmStartSession(out uint pSessionHandle, int dwSessionFlags, string strSessionKey);
    [DllImport("rstrtmgr.dll")]
    static extern int RmEndSession(uint pSessionHandle);
    [DllImport("rstrtmgr.dll")]
    static extern int RmGetList(uint dwSessionHandle, out uint pnProcInfoNeeded, ref uint pnProcInfo, [In,Out] RM_PROCESS_INFO[] rgAffectedApps, ref uint lpdwRebootReasons);
    public static string Who(string path) {
        uint handle; string key = Guid.NewGuid().ToString();
        if (RmStartSession(out handle, 0, key) != 0) return "RmStartSession failed";
        try {
            string[] resources = new string[] { path };
            if (RmRegisterResources(handle, 1, resources, 0, null, 0, null) != 0) return "RmRegisterResources failed";
            uint pnProcInfoNeeded = 0, pnProcInfo = 0, reasons = 0;
            int res = RmGetList(handle, out pnProcInfoNeeded, ref pnProcInfo, null, ref reasons);
            if (res == 234) {
                RM_PROCESS_INFO[] info = new RM_PROCESS_INFO[pnProcInfoNeeded];
                pnProcInfo = pnProcInfoNeeded;
                if (RmGetList(handle, out pnProcInfoNeeded, ref pnProcInfo, info, ref reasons) != 0) return "RmGetList failed";
                string outp = "";
                foreach (var p in info) outp += p.Process.dwProcessId + " | " + p.strAppName + "\n";
                return outp.Trim();
            }
            return res == 0 ? "no lockers found" : "RmGetList res=" + res;
        } finally { RmEndSession(handle); }
    }
}
'@
Add-Type -TypeDefinition $src -Language CSharp
[RmQuery]::Who($Path)
