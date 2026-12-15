// Package camera keeps the IP cameras' own settings in gonf. A camera has no
// shell, so a laptop on wg2 (the only hosts the router lets reach the
// camera's HTTPS API) runs a small tool that compares the camera with the
// declared state and changes only what drifted.
package camera

import (
	"encoding/json"
	"strings"

	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// Incam0 is the indoor camera incam0: Reolink FE-P on triggerfish igc3,
// 10.40.0.15 (triggerfish.indoorCamera, etchosts incam0).
type Incam0 struct {
	RequiresRoot
}

const (
	confDir = "/etc/incam0"
	// /usr/local/bin: on Fedora /usr/local/sbin is a symlink to it, and gonf
	// validates only below real directories.
	tool = "/usr/local/bin/incam0-config"
)

// setting is one Get/Set pair of the Reolink API: Value maps the objects
// Get returns (Ntp, or Time and Dst) to the keys gonf declares. Param goes
// into the request (and into each object on Set: the channel). Partial sends
// only the declared keys on Set.
type setting struct {
	Get     string         `json:"get"`
	Set     string         `json:"set"`
	Param   map[string]any `json:"param,omitempty"`
	Partial bool           `json:"partial,omitempty"`
	Value   map[string]any `json:"value"`
}

type user struct {
	Level string `json:"level"`
}

type desiredState struct {
	Address  string          `json:"address"`
	Settings []setting       `json:"settings"`
	Users    map[string]user `json:"users"`
}

// allWeek is a Reolink schedule row: one character per hour of the week.
func allWeek(on bool) string {
	if on {
		return strings.Repeat("1", 168)
	}
	return strings.Repeat("0", 168)
}

// incam0State is what was set up on 2026-12-15:
//   - only HTTPS (web UI, this tool) and RTSP (motionEye on pi2) listen,
//     besides the Baichuan port 9000 that cannot be turned off;
//   - the clock follows the router's NTP, Europe/Sofia with EU summer time
//     (Reolink's timeZone is seconds west of UTC);
//   - the device name is incam0;
//   - the camera records to its SD card on motion, person and vehicle
//     events all week, 1 s before and 15 s after, overwriting the oldest,
//     keeping at most 7 days;
//   - a guest user motioneye reads the RTSP stream for motionEye.
func incam0State() desiredState {
	return desiredState{
		Address: "10.40.0.15",
		Settings: []setting{
			{Get: "GetNetPort", Set: "SetNetPort", Value: map[string]any{"NetPort": map[string]any{
				"httpsEnable": 1, "rtspEnable": 1, "httpEnable": 0, "onvifEnable": 0, "rtmpEnable": 0}}},
			{Get: "GetNtp", Set: "SetNtp", Value: map[string]any{"Ntp": map[string]any{
				"enable": 1, "server": "10.40.0.1", "port": 123, "interval": 60}}},
			{Get: "GetTime", Set: "SetTime", Partial: true, Value: map[string]any{
				"Time": map[string]any{"timeZone": -7200},
				"Dst": map[string]any{"enable": 1, "offset": 1,
					"startMon": 3, "startWeek": 5, "startWeekday": 0, "startHour": 3, "startMin": 0, "startSec": 0,
					"endMon": 10, "endWeek": 5, "endWeekday": 0, "endHour": 4, "endMin": 0, "endSec": 0}}},
			{Get: "GetDevName", Set: "SetDevName", Value: map[string]any{"DevName": map[string]any{"name": "incam0"}}},
			{Get: "GetRecV20", Set: "SetRecV20", Param: map[string]any{"channel": 0}, Value: map[string]any{"Rec": map[string]any{
				"enable": 1, "overwrite": 1, "preRec": 1, "postRec": "15 Seconds", "saveDay": 7,
				"schedule": map[string]any{"table": map[string]any{
					"MD": allWeek(true), "AI_PEOPLE": allWeek(true), "AI_VEHICLE": allWeek(true), "TIMING": allWeek(false)}}}}},
		},
		Users: map[string]user{"motioneye": {Level: "guest"}},
	}
}

// credentials holds the admin password the tool logs in with (foostore
// Infra/incam0-admin) and the declared users' passwords
// (Infra/incam0-motioneye, also motionEye's RTSP login on pi2).
type credentials struct {
	Admin string            `json:"admin"`
	Users map[string]string `json:"users"`
}

func mustJSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	return string(b) + "\n"
}

// OptsConfig runs on the wg2 laptops only: the router admits nothing else
// to the camera's HTTPS port.
func (Incam0) OptsConfig() TaskOptions {
	return TaskOptions{WhenLinux(), WhenHostnameIn("earth", "zen")}
}

// Config keeps incam0's ports, clock, NTP, name, SD card recording and its motioneye user as declared, changing only what drifted.
//
// It installs incam0-config, the declared state (/etc/incam0/desired.json)
// and the root-only credentials, then runs "incam0-config apply" unless
// "incam0-config check" finds the camera in sync. The admin password is
// not managed here: it is the tool's login. After a factory reset the
// camera answers only on port 9000; see ROLLBACK.md's indoor-camera section.
func (Incam0) Config() {
	creds := credentials{
		Admin: MustSecret(paths.CameraSecret("incam0/admin")),
		Users: map[string]string{"motioneye": MustSecret(paths.CameraSecret("incam0/motioneye"))},
	}
	EnsureDir(confDir, RootPrivate)
	desired := File(confDir+"/desired.json", WithContent(mustJSON(incam0State())), RootPrivate)
	secret := File(confDir+"/credentials.json", WithContent(mustJSON(creds)), RootPrivate)
	script := InstallFile(tool, paths.GonfAsset("camera", "incam0-config"), RootExec,
		WithValidation("/usr/bin/python3", List("-I", "-c", "import ast, sys; ast.parse(open(sys.argv[1]).read())", CandidatePath)))
	Command(tool, List("apply"), WithName("incam0-config apply"),
		Unless(tool, List("check")), DependsOn(desired, secret, script))
}
