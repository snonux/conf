// Package motioneye declares the motionEye Docker deployment on pi2: motion
// detection on the indoor camera incam0's RTSP sub-stream, one picture per
// event, served to the frontends' relayd over wg0 as eye.f3s.buetow.org.
//
// The camera records video to its own SD card; motionEye keeps only pictures,
// and motioneye-prune bounds them on pi2's SD card. The router permits pi2 to
// the camera's RTSP port (triggerfish.cameraRecorder), firewalld admits the
// frontends to port 8765 on wg0 (rocky.Mesh.Zone).
//
// Register with OnCluster(cluster.NameRockyPis); every task narrows to pi2.
package motioneye

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// Deployment owns ~paul/motioneye on pi2: the compose file, motionEye's
// configuration and the picture pruner.
type Deployment struct {
	RequiresRoot
}

const (
	// host is the one Pi that runs motionEye (pi3 runs the canary).
	host = "pi2"
	dir  = "/home/paul/motioneye"
)

// configData fills motion.conf.tmpl and camera-1.conf.tmpl. Every value is a
// secret: motionEye's generated relay and client secrets, the Argon2 hashes
// of the admin and viewer passwords (motionEye's own format, so a login does
// not rewrite them), and the password of the camera's guest user motioneye.
type configData struct {
	RelaySecret, ClientSecret, AdminHash, ViewerHash, CameraPassword string
}

// secret reads one value from the vault (cmd/gonf maps pis/motioneye/*).
func secret(name string) string {
	return MustSecret(paths.PiSecret("motioneye/" + name))
}

// WhenCompose narrows the task to pi2.
func (Deployment) WhenCompose() TaskOption { return WhenHostnameIn(host) }

// Compose installs motionEye's compose file and configuration and recreates the container when any of them changes.
//
// The configuration is the files motionEye 0.44.0 wrote itself when the
// camera and the passwords were set through its API (2026-12-15), with the
// secrets templated, so motionEye reads them without rewriting. Changes made
// in the UI or the Android app last until the next push. etc/ is root-only:
// the container runs motion as root and the files hold secrets.
func (Deployment) Compose() {
	data := configData{
		RelaySecret:    secret("relay_secret"),
		ClientSecret:   secret("client_secret"),
		AdminHash:      secret("admin.argon2"),
		ViewerHash:     secret("viewer.argon2"),
		CameraPassword: secret("incam0.password"),
	}
	EnsureDir(dir, Perm(0o755, "paul:paul"))
	EnsureDir(dir+"/etc", RootPrivate)
	EnsureDir(dir+"/media", RootOwned)
	compose := InstallFile(dir+"/docker-compose.yml", paths.GonfAsset("motioneye", "docker-compose.yml"),
		Perm(0o644, "paul:paul"))
	meye := InstallFile(dir+"/etc/motioneye.conf", paths.GonfAsset("motioneye", "motioneye.conf"), RootPrivate)
	motion := InstallFile(dir+"/etc/motion.conf", paths.GonfAsset("motioneye", "motion.conf.tmpl"),
		RootPrivate, WithTemplateData(data))
	camera := InstallFile(dir+"/etc/camera-1.conf", paths.GonfAsset("motioneye", "camera-1.conf.tmpl"),
		RootPrivate, WithTemplateData(data))
	Command("docker", List("compose", "up", "-d", "--force-recreate", "--wait", "--wait-timeout", "120"), WithDir(dir),
		WithName("sh -c cd "+dir+" && docker compose up -d"),
		OnChange(compose, meye, motion, camera))
}

// WhenPrune narrows the task to pi2.
func (Deployment) WhenPrune() TaskOption { return WhenHostnameIn(host) }

// Prune installs motioneye-prune and its timer, which delete the oldest pictures when the media directory or the SD card gets too full.
func (Deployment) Prune() {
	EnsureDir("/usr/local/sbin", RootOwned)
	script := InstallFile("/usr/local/sbin/motioneye-prune", paths.GonfAsset("motioneye", "motioneye-prune"), RootExec,
		WithValidation("/usr/bin/bash", List("-n", CandidatePath)))
	service := InstallFile("/etc/systemd/system/motioneye-prune.service",
		paths.GonfAsset("motioneye", "motioneye-prune.service"), RootOwned)
	timer := InstallFile("/etc/systemd/system/motioneye-prune.timer",
		paths.GonfAsset("motioneye", "motioneye-prune.timer"), RootOwned)
	Sh("restorecon -F /usr/local/sbin/motioneye-prune /etc/systemd/system/motioneye-prune.service /etc/systemd/system/motioneye-prune.timer",
		OnChange(script, service, timer))
	reload := Sh("systemctl daemon-reload", OnChange(service, timer))
	Sh("systemctl enable --now motioneye-prune.timer",
		Unless("systemctl", List("is-enabled", "--quiet", "motioneye-prune.timer")), DependsOn(reload))
}
