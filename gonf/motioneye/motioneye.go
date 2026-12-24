// Package motioneye declares the motionEye Docker deployment on pi2: motion
// detection on the indoor camera incam0's RTSP sub-stream, one picture per
// event, served to the frontends' relayd over wg0 as eye.f3s.buetow.org.
//
// The camera records video to its own SD card; motionEye keeps only pictures,
// motioneye-prune bounds them on pi2's SD card and motioneye-upload copies
// them off the Pi to the S3 bucket org-buetow-motioneye (terraform module
// s3-org-buetow-motioneye), which expires them after 30 days. The router
// permits pi2 to the camera's RTSP port (triggerfish.cameraRecorder), firewalld admits the
// frontends to port 8765 on wg0 (rocky.Mesh.Zone).
//
// Register with OnCluster(cluster.NameRockyPis); Opts narrows it to pi2.
package motioneye

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// Deployment owns ~paul/motioneye on pi2: the compose file, motionEye's
// configuration, the picture pruner and the picture uploader.
type Deployment struct {
	RequiresRoot
}

const (
	// host is the one Pi that runs motionEye (pi3 runs the canary).
	host = "pi2"
	dir  = "/home/paul/motioneye"
	// uploadEnv holds the S3 key motioneye-upload.service reads.
	uploadEnv = "/etc/sysconfig/motioneye-upload"
)

// configData fills motion.conf.tmpl and camera-1.conf.tmpl. Every value is a
// secret: motionEye's generated relay and client secrets, the Argon2 hashes
// of the admin and viewer passwords (motionEye's own format, so a login does
// not rewrite them), and the password of the camera's guest user motioneye.
type configData struct {
	RelaySecret, ClientSecret, AdminHash, ViewerHash, CameraPassword string
}

// uploadData fills motioneye-upload.env.tmpl: the access key of the IAM user
// org-buetow-motioneye-user, which may put and get objects in the bucket but
// not delete them.
type uploadData struct {
	AccessKeyID, SecretAccessKey string
}

// Opts narrows every task to pi2.
func (Deployment) Opts() TaskOptions { return TaskOptions{WhenHostnameIn(host)} }

// secret reads one value from the vault (cmd/gonf maps pis/motioneye/*).
func secret(name string) string {
	return MustSecret(paths.PiSecret("motioneye/" + name))
}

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

// Prune installs motioneye-prune and its timer, which delete the oldest pictures when the media directory or the SD card gets too full.
func (Deployment) Prune() {
	timedScript("motioneye-prune")
}

// Upload installs motioneye-upload and its timer, which copy new pictures to the S3 bucket org-buetow-motioneye every 15 minutes.
//
// rclone comes from EPEL. The package and the key file are declared before
// the timer: enabling it on a Pi up longer than OnBootSec starts the service
// at once, and that run must find both. The key file needs no restart of
// anything, each run reads it afresh.
func (Deployment) Upload() {
	Packages("rclone")
	InstallFile(uploadEnv, paths.GonfAsset("motioneye", "motioneye-upload.env.tmpl"), RootPrivate,
		WithTemplateData(uploadData{
			AccessKeyID:     secret("s3.access_key_id"),
			SecretAccessKey: secret("s3.secret_access_key"),
		}))
	timedScript("motioneye-upload")
}

// timedScript installs /usr/local/sbin/<name> with <name>.service and
// <name>.timer from the motioneye assets and enables the timer.
func timedScript(name string) {
	src := paths.GonfAsset("motioneye", name)
	script := Script("/usr/local/sbin/"+name, src)
	SystemdUnits(UnitFile(src+".service"), UnitFile(src+".timer"), ActivateTimer(name, DependsOn(script)))
}
