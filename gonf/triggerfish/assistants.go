package triggerfish

import (
	"git.buetow.org/conf/gonf/paths"
	. "git.buetow.org/gonf/api"
)

// Run from the controller. No task here applies a router profile.
func guestAction(script string) {
	Command("bash", List(paths.GonfAsset("triggerfish", "assistants/"+script)))
}

func (VMImage) OptsGuestDeploy() TaskOptions { return TaskOptions{Unprivileged(), Operational()} }

// GuestDeploy installs the stopped fallback stack without copying chat data.
func (VMImage) GuestDeploy() { guestAction("deploy") }

func (VMImage) OptsGuestTLS() TaskOptions { return TaskOptions{Unprivileged(), Operational()} }

// GuestTLS issues or refreshes the guest leaf certificate and reloads nginx.
func (VMImage) GuestTLS() { guestAction("tls") }

func (VMImage) OptsGuestSecrets() TaskOptions { return TaskOptions{Unprivileged(), Operational()} }

// GuestSecrets provisions missing Podman secrets on the guest.
func (VMImage) GuestSecrets() { guestAction("secrets") }

func (VMImage) OptsGuestSnapshot() TaskOptions { return TaskOptions{Unprivileged(), Operational()} }

// GuestSnapshot copies home and config into an offline restore on the guest.
func (VMImage) GuestSnapshot() { guestAction("snapshot") }
