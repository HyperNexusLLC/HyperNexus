Set WshShell = CreateObject("WScript.Shell")
Set FileSystem = CreateObject("Scripting.FileSystemObject")
WshShell.CurrentDirectory = FileSystem.GetParentFolderName(WScript.ScriptFullName)
WshShell.Environment("Process").Item("PORT") = "7779"
WshShell.Run "cmd /c node .next-build\standalone\apps\web\server.js", 0, False
