package receive

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsNames(t *testing.T) {
	for _, name := range []string{"CON", "nul.txt", "COM1.backup.txt", "PRN .log", "LPT1.bin", "COM1", "a:stream", "name.", "name ", "a?", "<x>", "a|b", "a*"} {
		if validName(name) {
			t.Errorf("accepted %q", name)
		}
	}
	if !validName(".env") {
		t.Fatal("rejected .env")
	}
}

func checkPrivate(t *testing.T, path string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	// Windows can render the same SID as an alias (e.g. LA) or a number.
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount != 2 {
		t.Fatalf("unexpected ACL %s: %v", sd.String(), err)
	}
	var hasUser, hasSystem bool
	for i := uint32(0); i < 2; i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			t.Fatalf("unexpected ACL %s", sd.String())
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		hasUser = hasUser || sid.Equals(user.User.Sid)
		hasSystem = hasSystem || sid.IsWellKnown(windows.WinLocalSystemSid)
	}
	if !hasUser || !hasSystem {
		t.Fatalf("unexpected ACL %s", sd.String())
	}
}
