package accounts

import "testing"

func TestValidatePassword(t *testing.T) {
	if ValidatePassword("short", 10) == nil || ValidatePassword("long enough", 10) != nil {
		t.Fatal("password policy")
	}
	// The minimum counts characters, as Service.Register does, not bytes.
	if ValidatePassword("ééééé", 10) == nil || ValidatePassword("éééééééééé", 10) != nil {
		t.Fatal("password policy counts bytes")
	}
}
