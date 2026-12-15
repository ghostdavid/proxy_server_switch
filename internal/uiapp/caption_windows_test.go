package uiapp

import "testing"

func TestCaptionActionOnlyDuringButtonRelease(t *testing.T) {
	var click captionClick
	for _, test := range []struct{ msg, hit, want uintptr }{
		{0x0112, 0xF020, 0}, // WM_SYSCOMMAND / SC_MINIMIZE from the taskbar
		{0x0005, 1, 0},      // WM_SIZE / SIZE_MINIMIZED
		{0x00A1, htMinButton, 0},
		{wmNCLButtonUp, htMinButton, htMinButton},
		{wmNCLButtonUp, htClose, htClose},
		{wmNCLButtonUp, 9, 0},
	} {
		result := click.dispatch(test.msg, test.hit, func() uintptr {
			if click.button != test.want {
				t.Errorf("message %#x hit %d: button = %d, want %d", test.msg, test.hit, click.button, test.want)
			}
			return 42
		})
		if result != 42 || click.button != 0 {
			t.Fatal("caption click leaked into a later taskbar operation")
		}
	}
}
