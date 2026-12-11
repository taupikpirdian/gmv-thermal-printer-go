package desktop

import "testing"

func TestStatusLabelsDoNotInventPrinterReadiness(t *testing.T) {
	for _, tc := range []struct{ status, want string }{
		{"ready", "Online"}, {"printing", "Online"}, {"offline", "Offline"}, {"paper_out", "Offline"}, {"not_installed", "Offline"}, {"unknown", "Unknown"}, {"not_configured", "Unknown"}, {"access_denied", "Unknown"}, {"future-status", "Unknown"},
	} {
		if got := (Status{Printer: tc.status}).PrinterLabel(); got != tc.want {
			t.Fatalf("%s: %s", tc.status, got)
		}
	}
	for _, s := range []string{"disconnected", "connecting", "reconnecting", ""} {
		if (Status{MQTT: s}).Connection() != "Disconnected" {
			t.Fatal("unconnected status shown as connected")
		}
	}
	if (Status{MQTT: "connected"}).Connection() != "Connected" {
		t.Fatal("connected status lost")
	}
}

func TestFramePreservesLayoutColorsAndUnicodeWidths(t *testing.T) {
	spans := layoutFrame("\x1b[1;32mA\x1b[0m雪\n\x1b[38;2;10;20;30;48;5;8;7mB\x1b[0mC")
	if len(spans) != 4 {
		t.Fatalf("unexpected spans: %+v", spans)
	}
	if spans[0].x != 0 || spans[0].style.fg != palette[2] || !spans[0].style.bold {
		t.Fatal("ANSI style lost")
	}
	if spans[1].x != 1 || spans[1].cells != 2 || spans[1].style.bold {
		t.Fatal("Unicode width or style reset lost")
	}
	if spans[2].x != 0 || spans[2].y != 1 || spans[2].style.fg != rgb(10, 20, 30) || spans[2].style.bg != palette[8] || !spans[2].style.reverse {
		t.Fatalf("extended colors lost: %+v", spans[2])
	}
	if spans[3].style.reverse || spans[3].style.fg != palette[7] {
		t.Fatal("style leaked to subsequent content")
	}
}

func TestFrameIgnoresTerminalCommandsAndHandlesMalformedInput(t *testing.T) {
	for _, text := range []string{"\x1b[2Jx", "\x1b]0;title\ax", "\x1b[", "\x1b[38;5;999mX", "\x1b[38;2mX"} {
		_ = layoutFrame(text)
	}
}
