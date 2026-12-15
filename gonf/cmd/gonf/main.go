package main

import (
	"fmt"
	"os"

	"git.buetow.org/conf/gonf/cluster"
	"git.buetow.org/conf/gonf/freebsd"
	"git.buetow.org/conf/gonf/garage"
	"git.buetow.org/conf/gonf/paths"
	"git.buetow.org/conf/gonf/tasks"
	"git.buetow.org/conf/gonf/triggerfish"
	"git.buetow.org/gonf/api"
	"git.buetow.org/gonf/cli"
	"git.buetow.org/gonf/secret"
	"git.buetow.org/gonf/secret/foostore"
)

func main() {
	trial, err := triggerfish.TrialFromEnvironment()
	if err != nil {
		fmt.Fprintln(os.Stderr, "gonf: router trial:", err)
		os.Exit(1)
	}
	if err := setSecretProvider(); err != nil {
		fmt.Fprintln(os.Stderr, "gonf: secret provider:", err)
		os.Exit(1)
	}
	cluster.RegisterWithRouterTrial(trial)
	tasks.Register()
	cli.Main()
}

// setSecretProvider wires the staged foostore/KeePass cutover (task ze2).
// References listed in the table resolve from the foostore vault (unlocked
// through foostore's own kdbx_pass_file; no passphrase passes through gonf).
// Every other reference is foostore's ErrNotFound, so secret.NewFallback
// reads it from gonf/secrets/ through secret.FileProvider exactly as before.
// A mapped reference whose vault read fails for any other reason (locked,
// corrupt, foostore missing) fails the plan loudly and never falls back to a
// possibly stale file copy. The vault is only read when a task resolves a
// secret, so tasks without secrets and -list never run foostore.
//
// The per-host goprecords upload tokens (etc/goprecords/<host>.token) are
// mapped too: they were imported from the Rex-era copies, whose content
// matches the tokens Rex installed on the hosts. With them resolvable,
// Maintenance.Goprecords manages /etc/goprecords-upload.token and the
// uploader on each frontend instead of keeping the Rex-installed files
// as-is. A frontend host added later has no entry, so its token falls back
// to gonf/secrets/ (absent: nothing is declared for it, as before).
//
// The f-hosts' tokens (freebsd-hosts/goprecords/<host>.token, read by
// freebsd.Goprecords) were imported on 2026-09-25 (task lk2) from each
// host's /etc/goprecords-upload.token, so the first apply rewrites nothing.
// Likewise the CARP vhid 1 password of f0/f1 (freebsd-hosts/carp/vhid1.pass,
// read by freebsd.Carp.RcConf) was imported from their rc.conf on 2026-09-25
// (task gk2) and rotated the same day (task 1l2); it has no file fallback.
func setSecretProvider() error {
	items, err := foostore.Items(map[secret.Ref]foostore.Item{
		secret.Ref(paths.GarageSecret("rpc_secret")):                    foostore.Field("Infra/garage-rpc", "Password"),
		secret.Ref(garage.MetricsTokenSecret()):                         foostore.Field("Infra/garage-metrics", "Password"),
		secret.Ref(goprecordsToken("blowfish")):                         foostore.Field("Infra/goprecords-token-blowfish", "Password"),
		secret.Ref(goprecordsToken("fishfinger")):                       foostore.Field("Infra/goprecords-token-fishfinger", "Password"),
		secret.Ref(freebsd.GoprecordsToken("f0")):                       foostore.Field("Infra/goprecords-token-f0", "Password"),
		secret.Ref(freebsd.GoprecordsToken("f1")):                       foostore.Field("Infra/goprecords-token-f1", "Password"),
		secret.Ref(freebsd.GoprecordsToken("f2")):                       foostore.Field("Infra/goprecords-token-f2", "Password"),
		secret.Ref(freebsd.GoprecordsToken("f3")):                       foostore.Field("Infra/goprecords-token-f3", "Password"),
		secret.Ref(freebsd.CarpPassSecret()):                            foostore.Field("Infra/carp-vhid1-pass", "Password"),
		secret.Ref(paths.FrontendSecret("etc/rsync/shuriken.password")): foostore.Field("Infra/rsync-shuriken", "Password"),
		secret.Ref(paths.FrontendSecret("etc/foostats/ip-hmac.key")):    foostore.Field("Infra/foostats-ip-hmac", "Password"),
		secret.Ref(paths.FrontendSecret("etc/check_syncthing/api.key")): foostore.Field("Infra/syncthing-api-key", "Password"),
		// motionEye on pi2 (gonf motioneye): generated config values and the
		// camera's guest-user password.
		secret.Ref(paths.PiSecret("motioneye/relay_secret")):    foostore.Field("Infra/motioneye-pi2-relay-secret", "Password"),
		secret.Ref(paths.PiSecret("motioneye/client_secret")):   foostore.Field("Infra/motioneye-pi2-client-secret", "Password"),
		secret.Ref(paths.PiSecret("motioneye/admin.argon2")):    foostore.Field("Infra/motioneye-pi2-admin-argon2", "Password"),
		secret.Ref(paths.PiSecret("motioneye/viewer.argon2")):   foostore.Field("Infra/motioneye-pi2-viewer-argon2", "Password"),
		secret.Ref(paths.PiSecret("motioneye/incam0.password")): foostore.Field("Infra/incam0-motioneye", "Password"),
		// The S3 key motioneye_upload copies pictures with: terraform output
		// access_key_id / secret_access_key of s3-org-buetow-motioneye.
		secret.Ref(paths.PiSecret("motioneye/s3.access_key_id")):     foostore.Field("Infra/motioneye-pi2-s3", "UserName"),
		secret.Ref(paths.PiSecret("motioneye/s3.secret_access_key")): foostore.Field("Infra/motioneye-pi2-s3", "Password"),
		// The indoor camera's own logins (gonf camera, camera_incam0_config).
		secret.Ref(paths.CameraSecret("incam0/admin")):     foostore.Field("Infra/incam0-admin", "Password"),
		secret.Ref(paths.CameraSecret("incam0/motioneye")): foostore.Field("Infra/incam0-motioneye", "Password"),
	})
	if err != nil {
		return err
	}
	vault, err := foostore.New(foostore.Config{Lookup: items})
	if err != nil {
		return err
	}
	// SetSecretProvider reports misuse as a declaration error, which the
	// CLI refuses to run with, so it needs no error check here.
	api.SetSecretProvider(secret.NewSnapshot(secret.NewFallback(vault, secret.FileProvider{})))
	return nil
}

// goprecordsToken is the logical secret reference Maintenance.Goprecords
// resolves for one frontend host's upload token.
func goprecordsToken(host string) string {
	return paths.FrontendSecret("etc/goprecords/" + host + ".token")
}
