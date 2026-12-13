Set sh = CreateObject("WScript.Shell")
sh.Run "cmd /c node C:\Users\hyper\workspace\HyperNexus\scripts\soak-trpc.cjs --minutes 15 --interval 6 > ""C:\Users\hyper\workspace\HyperNexus\.hypernexus\logs\soak-trpc.log"" 2>&1", 0, False
