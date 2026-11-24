package httpapi

import "testing"

func TestSplitShellCommand(t *testing.T) {
	cases := []struct {
		in   string
		bin  string
		args []string
	}{
		{"codex --full-auto", "codex", []string{"--full-auto"}},
		{"claude", "claude", nil},
		{`gemini -p "hello world" -m flash`, "gemini", []string{"-p", "hello world", "-m", "flash"}},
		{"aider --msg 'fix it'", "aider", []string{"--msg", "fix it"}},
	}
	for _, tc := range cases {
		bin, args := splitShellCommand(tc.in)
		if bin != tc.bin {
			t.Errorf("splitShellCommand(%q) bin = %q, want %q", tc.in, bin, tc.bin)
		}
		if len(args) != len(tc.args) {
			t.Errorf("splitShellCommand(%q) args = %v, want %v", tc.in, args, tc.args)
			continue
		}
		for i := range args {
			if args[i] != tc.args[i] {
				t.Errorf("splitShellCommand(%q) args[%d] = %q, want %q", tc.in, i, args[i], tc.args[i])
			}
		}
	}
}
