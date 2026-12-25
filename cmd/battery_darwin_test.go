package cmd

import "testing"

func TestParseMacBattery(t *testing.T) {
	for text, want := range map[string]string{
		"Now drawing from 'AC Power'\n -InternalBattery-0 (id=1)\t89%; charging; 0:39 remaining present: true":         "89%, charging, about 39 minutes until full",
		"Now drawing from 'Battery Power'\n -InternalBattery-0 (id=1)\t72%; discharging; 5:00 remaining present: true": "72%, on battery, about 5 hours left",
		"Now drawing from 'Battery Power'\n -InternalBattery-0 (id=1)\t72%; discharging; (no estimate) present: true":  "72%, on battery",
		"Now drawing from 'AC Power'\n -InternalBattery-0 (id=1)\t80%; AC attached; not charging present: true":        "80%, plugged in but not charging",
	} {
		if got, err := parseCharge(text); err != nil || got[0].Value != want {
			t.Errorf("got %+v, %v, want %s", got, err, want)
		}
	}
	running := parseEnergy("PID POWER\n1 0.0\nPID    POWER\n1 7.5 \n22 2.5\n99 4", " 1 Slack Helper (GPU)\n22 node")
	if len(running) != 2 || running[0].name != "Slack" || running[0].cpu != 7.5 {
		t.Errorf("got %+v", running)
	}
	awake := parseAwake("Listed by owning process:\n   pid 6(bluetoothd): [0x1] 00:00:12 PreventUserIdleSystemSleep named: \"a\"\n" +
		"   pid 9(caffeinate): [0x2] 156:30:14 PreventUserIdleSystemSleep named: \"b\"\n   pid 6(hidd): [0x3] 00:31:11 UserIsActive named: \"c\"\n")
	if len(awake) != 1 || awake[0] != "caffeinate" {
		t.Errorf("got %v", awake)
	}
}
